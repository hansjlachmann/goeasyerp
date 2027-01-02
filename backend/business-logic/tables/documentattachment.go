package tables

import (
	"github.com/hansjlachmann/goeasyerp/backend/foundation/blobfile"
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recref"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// documentAttachmentLogic is the business logic of table 1173 Document_Attachment: a file
// attached to a record of any table by its RecordID (renamed and deleted with the record —
// the RecordID field's rename cascade and on_owner_delete). The attachment endpoints
// (/api/attachments) write it; the table API only changes the Description.
type documentAttachmentLogic struct{}

func init() { gtables.RegisterDocumentAttachmentLogic(documentAttachmentLogic{}) }

// OnInsert: the next entry number; the record attached to must exist; the file's type, size
// and hash come from its bytes, its extension from its name; the same file twice on one record
// is refused; who attached it and when
func (documentAttachmentLogic) OnInsert(rec *gtables.DocumentAttachment) error {
	id, err := recordid.Parse(string(rec.Record_id))
	if err != nil || id.IsZero() {
		return apperrors.AttachmentRecordIDInvalid(string(rec.Record_id))
	}
	rec.Record_id = types.Text(id.String())
	rec.Table_id = id.TableID()

	owner, err := recref.Open(rec.GetDB(), rec.GetDBType(), rec.GetCompany(), id.TableID())
	if err != nil {
		return apperrors.AttachmentRecordNotFound(id.String())
	}
	if !owner.Get(id) {
		return apperrors.AttachmentRecordNotFound(id.Display(fcodeunits.CurrentLanguage()))
	}

	file, err := blobfile.Check(rec.Content, documentAttachmentMaxSize())
	if err != nil {
		if err == blobfile.ErrTooLarge {
			return apperrors.FileTooLarge(documentAttachmentMaxSize())
		}
		return apperrors.FileEmpty()
	}
	name := blobfile.CleanName(string(rec.File_name))
	rec.File_name = types.Text(name)
	rec.File_extension = types.Text(blobfile.Extension(name))
	rec.Content_type = types.Text(system.CopyStr(file.ContentType, 1, 100))
	rec.File_size = file.Size
	rec.File_hash = types.Text(file.Hash)

	docAttachment := gtables.NewDocumentAttachment(rec)
	docAttachment.SetRange("record_id", rec.Record_id)
	docAttachment.SetRange("file_hash", rec.File_hash)
	if !docAttachment.IsEmpty() {
		return apperrors.AttachmentDuplicate(name, id.Display(fcodeunits.CurrentLanguage()))
	}

	if rec.Entry_no == 0 {
		lastAttachment := gtables.NewDocumentAttachment(rec)
		lastAttachment.LockTable()
		rec.Entry_no = 1
		if lastAttachment.FindLast() {
			rec.Entry_no = lastAttachment.Entry_no + 1
		}
	}
	rec.Attached_by = types.Code(system.CopyStr(system.UserId(), 1, 50))
	rec.Attached_at = system.CurrentDateTime()
	return nil
}

// OnModify runs before a record is modified
func (documentAttachmentLogic) OnModify(rec *gtables.DocumentAttachment) error {
	return nil
}

// OnDelete: only SUPER deletes an attachment of a posted document (the endpoint notes it as a
// security event)
func (documentAttachmentLogic) OnDelete(rec *gtables.DocumentAttachment) error {
	id, err := recordid.Parse(string(rec.Record_id))
	if err == nil && IsPostedAttachmentOwner(id.TableID()) && !fcodeunits.IsSuper() {
		return apperrors.AttachmentPosted(rec.File_name.String(), id.Display(fcodeunits.CurrentLanguage()))
	}
	return nil
}

// OnRename runs before a primary key field is changed (rec.OldValue has the old value)
func (documentAttachmentLogic) OnRename(rec *gtables.DocumentAttachment) error {
	return nil
}

// documentAttachmentMaxSize is the largest file an attachment holds (the Content field's
// max_size)
func documentAttachmentMaxSize() int {
	for _, f := range (&gtables.DocumentAttachment{}).GetFields() {
		if f.No == gtables.DocumentAttachment_FieldNo.Content {
			return f.MaxSize
		}
	}
	return 0
}
