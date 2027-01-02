package tables

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// postedAttachmentOwners are the tables of the posted documents whose attachments stay: only
// SUPER deletes them (the trigger of Document Attachment)
var postedAttachmentOwners = []int{
	gtables.PostedDocumentTableID,
	gtables.SalesInvoiceHeaderTableID,
	gtables.SalesCrMemoHeaderTableID,
	gtables.PurchInvHeaderTableID,
	gtables.PurchCrMemoHdrTableID,
}

// IsPostedAttachmentOwner reports whether a table's records are posted documents that keep
// their attachments
func IsPostedAttachmentOwner(tableID int) bool {
	return slices.Contains(postedAttachmentOwners, tableID)
}

// MoveAttachments moves the files attached to a record to another one, in the caller's
// transaction: a posting moves them to the posted document before it deletes the record. A file
// the other record has already (the same hash) is deleted instead, so none is kept twice.
func MoveAttachments(src ftables.Source, from, to recordid.RecordID) error {
	docAttachment := gtables.NewDocumentAttachment(src)
	docAttachment.SetRange("record_id", types.Text(from.String()))
	var entryNos []int
	for found := docAttachment.FindSet(); found; found = docAttachment.Next() {
		entryNos = append(entryNos, docAttachment.Entry_no)
	}
	for _, entryNo := range entryNos {
		docAttachment2 := gtables.NewDocumentAttachment(src)
		err := docAttachment2.GetOrError(entryNo)
		if err != nil {
			return err
		}
		sameFile := gtables.NewDocumentAttachment(src)
		sameFile.SetRange("record_id", types.Text(to.String()))
		sameFile.SetRange("file_hash", docAttachment2.File_hash)
		if !sameFile.IsEmpty() {
			err = docAttachment2.DeleteOrError(false)
		} else {
			docAttachment2.Record_id = types.Text(to.String())
			docAttachment2.Table_id = to.TableID()
			err = docAttachment2.ModifyOrError(false)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// MoveDocAttachments moves the attachments of a document's header to its posted document
func MoveDocAttachments(src ftables.Source, from, to recordid.Described) error {
	fromID, err := recordid.Format(from)
	if err != nil {
		return err
	}
	toID, err := recordid.Format(to)
	if err != nil {
		return err
	}
	return MoveAttachments(src, fromID, toID)
}

// AttachmentEntryNos gives the entry numbers of the attachments of a table's records, by the
// record's RecordID — of one record when recordID is not "". It reads the numbers only, not the
// files (a record variable reads its Content too).
func AttachmentEntryNos(src ftables.Source, tableID int, recordID string) (map[string][]int, error) {
	query := fmt.Sprintf(`SELECT entry_no, record_id FROM "%s" WHERE table_id = %d`,
		ftables.CompanyTable(src.GetCompany(), gtables.DocumentAttachmentTableName), tableID)
	var args []any
	if recordID != "" {
		placeholder := "?"
		if src.GetDBType() == database.DBTypePostgres {
			placeholder = "$1"
		}
		query += " AND record_id = " + placeholder
		args = append(args, recordID)
	}
	rows, err := src.GetDB().Query(query+" ORDER BY entry_no", args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	entryNos := map[string][]int{}
	for rows.Next() {
		var entryNo int
		var owner string
		err = rows.Scan(&entryNo, &owner)
		if err != nil {
			return nil, err
		}
		entryNos[owner] = append(entryNos[owner], entryNo)
	}
	return entryNos, rows.Err()
}

// EntryNoFilter is a filter on entry numbers and how many it finds
type EntryNoFilter struct {
	Filter string
	Count  int
}

// EntryNoFilters gives the filters that find exactly these entry numbers, numbers in a row as a
// range ("12..14|18"): one, or more when one would be longer than maxLen (none for no numbers)
func EntryNoFilters(entryNos []int, maxLen int) []EntryNoFilter {
	sorted := slices.Sorted(slices.Values(entryNos))
	var filters []EntryNoFilter
	for i := 0; i < len(sorted); {
		last := i
		for last+1 < len(sorted) && sorted[last+1] == sorted[last]+1 {
			last++
		}
		part := strconv.Itoa(sorted[i])
		if last > i {
			part += ".." + strconv.Itoa(sorted[last])
		}
		count := last - i + 1
		n := len(filters) - 1
		if n >= 0 && len(filters[n].Filter)+1+len(part) <= maxLen {
			filters[n].Filter += "|" + part
			filters[n].Count += count
		} else {
			filters = append(filters, EntryNoFilter{Filter: part, Count: count})
		}
		i = last + 1
	}
	return filters
}
