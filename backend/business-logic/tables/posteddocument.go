package tables

import (
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// postedDocumentLogic is the business logic of table 912 Posted_Document: a posted document
// with attachments (the general journal posting writes it; the table API only reads it: posted)
type postedDocumentLogic struct{}

func init() { gtables.RegisterPostedDocumentLogic(postedDocumentLogic{}) }

// OnInsert: who made the record and when, and its own RecordID (No. of Attachments counts by it)
func (postedDocumentLogic) OnInsert(rec *gtables.PostedDocument) error {
	id, err := recordid.Format(rec)
	if err != nil {
		return err
	}
	rec.Record_id = types.Text(id.String())
	rec.Created_by = types.Code(system.CopyStr(fcodeunits.CurrentUserID(), 1, 50))
	rec.Created_at = system.CurrentDateTime()
	return nil
}

// OnModify runs before a record is modified
func (postedDocumentLogic) OnModify(rec *gtables.PostedDocument) error {
	return nil
}

// OnDelete runs before a record is deleted
func (postedDocumentLogic) OnDelete(rec *gtables.PostedDocument) error {
	return nil
}

// OnRename runs before a primary key field changes; rec.XRec() holds the old values
func (postedDocumentLogic) OnRename(rec *gtables.PostedDocument) error {
	return nil
}
