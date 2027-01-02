package navigate

import (
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

const docAttachmentsPage = 1173

// docRecord is what findAttachments needs of a posted document's record
type docRecord interface {
	recordid.Described
	SetFilter(fieldName, filterExpr string)
	FindSet() bool
	Next(steps ...int) bool
}

// findAttachments counts the attachments of the documents found — of the Posted Documents and
// of the posted invoice and credit memo headers the user may read — and adds their line
func findAttachments(docEntry *gtables.DocumentEntry, docNoFilter, postingDateFilter string) error {
	var entryNos []int
	find := func(docRec docRecord, docNoField string) error {
		attached, err := tables.AttachmentEntryNos(docEntry, docRec.GetTableID(), "")
		if err != nil || len(attached) == 0 {
			return err
		}
		if docNoFilter != "" {
			docRec.SetFilter(docNoField, docNoFilter)
		}
		if postingDateFilter != "" {
			docRec.SetFilter("posting_date", postingDateFilter)
		}
		for found := docRec.FindSet(); found; found = docRec.Next() {
			id, err := recordid.Format(docRec)
			if err != nil {
				return err
			}
			entryNos = append(entryNos, attached[id.String()]...)
		}
		return nil
	}
	err := find(gtables.NewPostedDocument(docEntry), "document_no")
	if err != nil {
		return err
	}
	for _, header := range []struct {
		table  string
		docRec docRecord
	}{
		{"Sales_Invoice_Header", gtables.NewSalesInvoiceHeader(docEntry)},
		{"Sales_Cr_Memo_Header", gtables.NewSalesCrMemoHeader(docEntry)},
		{"Purch_Inv_Header", gtables.NewPurchInvHeader(docEntry)},
		{"Purch_Cr_Memo_Hdr", gtables.NewPurchCrMemoHdr(docEntry)},
	} {
		if !fcodeunits.CanRead(header.table) {
			continue
		}
		err = find(header.docRec, "no")
		if err != nil {
			return err
		}
	}
	return insertAttachmentLines(docEntry, entryNos)
}

// insertAttachmentLines adds the Document Attachment line, with the entry numbers counted as its
// filter. Numbers that do not fit in one filter give another line, so each line opens exactly
// the attachments it counts.
func insertAttachmentLines(docEntry *gtables.DocumentEntry, entryNos []int) error {
	caption := gtables.NewDocumentAttachment(docEntry).TableCaption(fcodeunits.CurrentLanguage())
	for _, line := range tables.EntryNoFilters(entryNos, docEntry.MaxStrLen("attachment_filter")) {
		entryNo := docEntry.Entry_no
		docEntry.Init()
		docEntry.Entry_no = entryNo + 1
		docEntry.Table_id = gtables.DocumentAttachmentTableID
		docEntry.Table_name = types.Text(system.CopyStr(caption, 1, 100))
		docEntry.No_of_records = line.Count
		docEntry.Page_id = docAttachmentsPage
		docEntry.Attachment_filter = types.Text(line.Filter)
		err := docEntry.InsertOrError(false)
		if err != nil {
			return err
		}
	}
	return nil
}
