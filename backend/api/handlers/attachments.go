package handlers

import (
	"database/sql"
	"fmt"
	"io"
	"strconv"

	"github.com/gofiber/fiber/v2"

	apitypes "github.com/hansjlachmann/goeasyerp/backend/api/types"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/navigate"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/blobfile"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/i18n"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/securitylog"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Document attachments (table 1173): files attached to a record of any table by its RecordID.
//
//	POST   /api/attachments                    multipart record_id, description, file → the entry;
//	                                           document_no and posting_date instead of record_id:
//	                                           on that document's Posted Document, made for its
//	                                           first file (Navigate's Add Attachment)
//	GET    /api/attachments/posted-document?document_no=<no>&posting_date=<date>
//	                                           whether such a file can be attached (400: why not)
//	GET    /api/attachments?record_id=<id>     the record's attachments (no content)
//	GET    /api/attachments?table=<t>&key=<k>  the same by the table's registry name and the
//	                                           record's key as the table API writes it (a card)
//	GET    /api/attachments/:entry_no/download the file (attachment, nosniff, safe type)
//	GET    /api/attachments/:entry_no/preview  a PDF or picture inline in a sandbox
//	DELETE /api/attachments/:entry_no          (of a posted document: SUPER only, a security event)
//	POST   /api/attachments/:entry_no/link     record_id → the same file on another record
//
// Besides the permissions on Document Attachment itself, the record's table decides: listing
// and downloading need read on it, attaching and deleting modify (a user who may not see
// purchase invoices sees none of their files). Refusals are 403 (a security event). The API
// tokens work here as on every /api route.
type AttachmentsHandler struct {
	db     *sql.DB
	dbType database.DBType
}

// NewAttachmentsHandler serves the attachment endpoints
func NewAttachmentsHandler(db *sql.DB, dbType database.DBType) *AttachmentsHandler {
	return &AttachmentsHandler{db: db, dbType: dbType}
}

// Register adds the endpoints to the /api group
func (h *AttachmentsHandler) Register(api fiber.Router) {
	g := api.Group("/attachments")
	g.Post("/", h.Attach)
	g.Get("/", h.List)
	g.Get("/posted-document", h.CheckPostedDocument)
	g.Get("/:entry_no/download", h.Download)
	g.Get("/:entry_no/preview", h.Preview)
	g.Delete("/:entry_no", h.Delete)
	g.Post("/:entry_no/link", h.Link)
}

type attachmentRequest struct {
	c        *fiber.Ctx
	sess     *session.Session
	language string
}

func (h *AttachmentsHandler) begin(c *fiber.Ctx) (*attachmentRequest, error) {
	sess := getSession(c)
	if sess == nil {
		return nil, c.Status(fiber.StatusUnauthorized).JSON(apitypes.NewErrorResponse(apperrors.NoActiveSession().Message("en-US")))
	}
	return &attachmentRequest{c: c, sess: sess, language: sess.GetLanguage()}, nil
}

func (r *attachmentRequest) fail(status int, err *apperrors.AppError) error {
	return r.c.Status(status).JSON(apitypes.NewErrorResponse(err.Message(r.language)))
}

// allowed checks the user's permission on Document Attachment and the one on the table of the
// record the file belongs to; false: the 403 was sent
func (r *attachmentRequest) allowed(own session.PermissionOperation, id recordid.RecordID, owner session.PermissionOperation) (bool, error) {
	if !r.sess.HasPermission(gtables.DocumentAttachmentTableName, own) {
		return false, r.fail(403, apperrors.PermissionDenied(string(own), gtables.DocumentAttachmentTableName))
	}
	table, ok := gtables.RegistryNameByID(id.TableID())
	if !ok {
		return false, r.fail(400, apperrors.AttachmentRecordIDInvalid(id.String()))
	}
	if !r.sess.HasPermission(table, owner) {
		return false, r.fail(403, apperrors.AttachmentNoPermission(i18n.GetInstance().TableCaption(table, r.language)))
	}
	return true, nil
}

// recordID reads a RecordID parameter; ok false: the 400 was sent
func (r *attachmentRequest) recordID(text string) (recordid.RecordID, bool, error) {
	id, err := recordid.Parse(text)
	if err != nil || id.IsZero() {
		return recordid.RecordID{}, false, r.fail(400, apperrors.AttachmentRecordIDInvalid(text))
	}
	if _, ok := gtables.RegistryNameByID(id.TableID()); !ok {
		return recordid.RecordID{}, false, r.fail(400, apperrors.AttachmentRecordIDInvalid(text))
	}
	return id, true, nil
}

// entry reads the attachment of the URL; nil: the error was sent
func (h *AttachmentsHandler) entry(r *attachmentRequest) (*gtables.DocumentAttachment, recordid.RecordID, error) {
	text := r.c.Params("entry_no")
	no, err := strconv.Atoi(text)
	attachment := gtables.NewDocumentAttachment(ftables.DBSource(h.db, r.sess.GetCompany(), h.dbType))
	if err != nil || no <= 0 || !attachment.Get(no) {
		return nil, recordid.RecordID{}, r.fail(404, apperrors.AttachmentNotFound(text))
	}
	id, err := recordid.Parse(string(attachment.Record_id))
	if err != nil {
		return nil, recordid.RecordID{}, r.fail(404, apperrors.AttachmentNotFound(text))
	}
	return attachment, id, nil
}

// attachmentJSON is an attachment as the API sends it (never its content)
func attachmentJSON(a *gtables.DocumentAttachment, language string) fiber.Map {
	record := string(a.Record_id)
	id, err := recordid.Parse(record)
	display := record
	if err == nil {
		display = id.Display(language)
	}
	return fiber.Map{
		"entry_no":       a.Entry_no,
		"record_id":      record,
		"record":         display,
		"table_id":       a.Table_id,
		"file_name":      string(a.File_name),
		"file_extension": string(a.File_extension),
		"content_type":   string(a.Content_type),
		"file_size":      a.File_size,
		"file_hash":      string(a.File_hash),
		"description":    string(a.Description),
		"attached_by":    string(a.Attached_by),
		"attached_at":    a.Attached_at,
		"previewable":    blobfile.Previewable(string(a.Content_type)),
	}
}

// insert writes a new attachment in a transaction of its own; fill sets its fields, and may write
// the record it belongs to (kept only with the attachment)
func (h *AttachmentsHandler) insert(r *attachmentRequest, fill func(a *gtables.DocumentAttachment) error) (*gtables.DocumentAttachment, error) {
	tx, err := ftables.BeginTransaction(h.db)
	if err != nil {
		return nil, err
	}
	attachment := gtables.NewDocumentAttachment(ftables.DBSource(tx, r.sess.GetCompany(), h.dbType))
	attachment.Init()
	err = fill(attachment)
	if err == nil {
		err = attachment.InsertOrError(true)
	}
	if err != nil {
		_ = ftables.Rollback(tx)
		return nil, err
	}
	err = ftables.Commit(tx)
	if err != nil {
		return nil, err
	}
	return attachment, nil
}

// postedDocumentKey checks the document no. and posting date a file is attached by: the user's
// permissions, and that they name one posted document; ok false: the refusal was sent
func (h *AttachmentsHandler) postedDocumentKey(r *attachmentRequest, documentNo, postingDate string) (types.Code, types.Date, bool, error) {
	if ok, err := r.allowed(session.PermInsert, recordid.New(gtables.PostedDocumentTableID), session.PermModify); !ok {
		return "", types.Date{}, false, err
	}
	no, date, err := navigate.PostedDocumentKey(ftables.DBSource(h.db, r.sess.GetCompany(), h.dbType), documentNo, postingDate)
	if err != nil {
		return "", types.Date{}, false, r.c.Status(400).JSON(apitypes.NewErrorResponse(errorMessage(err, r.language)))
	}
	return no, date, true, nil
}

// CheckPostedDocument tells whether files can be attached to the document with a number and
// posting date, before the user picks them; it writes nothing
func (h *AttachmentsHandler) CheckPostedDocument(c *fiber.Ctx) error {
	r, err := h.begin(c)
	if r == nil {
		return err
	}
	if _, _, ok, err := h.postedDocumentKey(r, c.Query("document_no"), c.Query("posting_date")); !ok {
		return err
	}
	return c.JSON(apitypes.NewSuccessResponse(nil))
}

// Attach stores an uploaded file on a record (multipart: record_id, description, file), or on the
// Posted Document of document_no and posting_date
func (h *AttachmentsHandler) Attach(c *fiber.Ctx) error {
	r, err := h.begin(c)
	if r == nil {
		return err
	}
	// owner gives the record the file belongs to, in the transaction that stores the file
	var owner func(a *gtables.DocumentAttachment) (recordid.RecordID, error)
	if c.FormValue("record_id") == "" && (c.FormValue("document_no") != "" || c.FormValue("posting_date") != "") {
		no, date, ok, err := h.postedDocumentKey(r, c.FormValue("document_no"), c.FormValue("posting_date"))
		if !ok {
			return err
		}
		owner = func(a *gtables.DocumentAttachment) (recordid.RecordID, error) {
			return navigate.FindPostedDocument(a, no, date)
		}
	} else {
		id, ok, err := r.recordID(c.FormValue("record_id"))
		if !ok {
			return err
		}
		if ok, err := r.allowed(session.PermInsert, id, session.PermModify); !ok {
			return err
		}
		owner = func(*gtables.DocumentAttachment) (recordid.RecordID, error) { return id, nil }
	}
	header, err := c.FormFile("file")
	if err != nil {
		return r.fail(400, apperrors.AttachmentNoFile())
	}
	if max := gtablesMaxSize(); max > 0 && header.Size > int64(max) {
		return r.fail(400, apperrors.FileTooLarge(max))
	}
	file, err := header.Open()
	if err != nil {
		return r.fail(400, apperrors.AttachmentNoFile())
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(file)
	if err != nil {
		return r.fail(400, apperrors.AttachmentNoFile())
	}
	attachment, err := h.insert(r, func(a *gtables.DocumentAttachment) error {
		id, err := owner(a)
		if err != nil {
			return err
		}
		a.Record_id = types.Text(id.String())
		a.File_name = types.Text(header.Filename)
		a.Description = types.Text(c.FormValue("description"))
		a.Content = data
		return nil
	})
	if err != nil {
		return c.Status(400).JSON(apitypes.NewErrorResponse(errorMessage(err, r.language)))
	}
	return c.Status(201).JSON(apitypes.NewSuccessResponse(attachmentJSON(attachment, r.language)))
}

// List gives a record's attachments, newest last (no content)
func (h *AttachmentsHandler) List(c *fiber.Ctx) error {
	r, err := h.begin(c)
	if r == nil {
		return err
	}
	text := c.Query("record_id")
	if text == "" && c.Query("table") != "" {
		// the table's permission first: a refused user does not learn whether the record exists
		if !r.sess.HasPermission(c.Query("table"), session.PermRead) {
			return r.fail(403, apperrors.AttachmentNoPermission(i18n.GetInstance().TableCaption(c.Query("table"), r.language)))
		}
		text = h.recordIDOf(r, c.Query("table"), c.Query("key"))
		if text == "" {
			return r.fail(404, apperrors.RecordNotFound(i18n.GetInstance().TableCaption(c.Query("table"), r.language), c.Query("key")))
		}
	}
	id, ok, err := r.recordID(text)
	if !ok {
		return err
	}
	if ok, err := r.allowed(session.PermRead, id, session.PermRead); !ok {
		return err
	}
	attachment := gtables.NewDocumentAttachment(ftables.DBSource(h.db, r.sess.GetCompany(), h.dbType))
	attachment.SetRange("record_id", types.Text(id.String()))
	list := []fiber.Map{}
	for found := attachment.FindSet(); found; found = attachment.Next() {
		list = append(list, attachmentJSON(attachment, r.language))
	}
	return c.JSON(apitypes.NewSuccessResponse(fiber.Map{"record_id": id.String(), "record": id.Display(r.language), "attachments": list}))
}

// Download sends the file as it was uploaded, as a download
func (h *AttachmentsHandler) Download(c *fiber.Ctx) error {
	return h.send(c, false)
}

// Preview shows a PDF or picture in the browser (inline, sandboxed); other files have none
func (h *AttachmentsHandler) Preview(c *fiber.Ctx) error {
	return h.send(c, true)
}

func (h *AttachmentsHandler) send(c *fiber.Ctx, preview bool) error {
	r, err := h.begin(c)
	if r == nil {
		return err
	}
	attachment, id, err := h.entry(r)
	if attachment == nil {
		return err
	}
	if ok, err := r.allowed(session.PermRead, id, session.PermRead); !ok {
		return err
	}
	if !preview {
		return SendFile(c, blobfile.DownloadHeaders(string(attachment.File_name), string(attachment.Content_type)), attachment.Content)
	}
	headers, ok := blobfile.PreviewHeaders(string(attachment.File_name), string(attachment.Content_type))
	if !ok {
		return r.fail(415, apperrors.AttachmentNoPreview())
	}
	return SendFile(c, headers, attachment.Content)
}

// Delete removes an attachment; one of a posted document only for SUPER, as a security event
func (h *AttachmentsHandler) Delete(c *fiber.Ctx) error {
	r, err := h.begin(c)
	if r == nil {
		return err
	}
	attachment, id, err := h.entry(r)
	if attachment == nil {
		return err
	}
	if ok, err := r.allowed(session.PermDelete, id, session.PermModify); !ok {
		return err
	}
	tx, err := ftables.BeginTransaction(h.db)
	if err != nil {
		return c.Status(500).JSON(apitypes.NewErrorResponse(err.Error()))
	}
	attachment.SetDB(tx)
	err = attachment.DeleteOrError(true)
	if err != nil {
		_ = ftables.Rollback(tx)
		return c.Status(400).JSON(apitypes.NewErrorResponse(errorMessage(err, r.language)))
	}
	err = ftables.Commit(tx)
	if err != nil {
		return c.Status(500).JSON(apitypes.NewErrorResponse(err.Error()))
	}
	if tables.IsPostedAttachmentOwner(id.TableID()) {
		recordSecurity(c, securitylog.PostedFileDeleted, r.sess.UserID, r.sess.GetCompany(),
			fmt.Sprintf("%s, attachment %d of %s", attachment.File_name, attachment.Entry_no, id))
	}
	return c.JSON(apitypes.NewSuccessResponse(nil))
}

// Link attaches an attachment's file to another record too (record_id): a new entry with the
// same content, name and description — read permission on the first record's table, modify on
// the other's
func (h *AttachmentsHandler) Link(c *fiber.Ctx) error {
	r, err := h.begin(c)
	if r == nil {
		return err
	}
	source, sourceID, err := h.entry(r)
	if source == nil {
		return err
	}
	if ok, err := r.allowed(session.PermRead, sourceID, session.PermRead); !ok {
		return err
	}
	var body struct {
		RecordID string `json:"record_id"`
	}
	_ = c.BodyParser(&body)
	if body.RecordID == "" {
		body.RecordID = c.FormValue("record_id")
	}
	target, ok, err := r.recordID(body.RecordID)
	if !ok {
		return err
	}
	if ok, err := r.allowed(session.PermInsert, target, session.PermModify); !ok {
		return err
	}
	attachment, err := h.insert(r, func(a *gtables.DocumentAttachment) error {
		a.Record_id = types.Text(target.String())
		a.File_name = source.File_name
		a.Description = source.Description
		a.Content = source.Content
		return nil
	})
	if err != nil {
		return c.Status(400).JSON(apitypes.NewErrorResponse(errorMessage(err, r.language)))
	}
	return c.Status(201).JSON(apitypes.NewSuccessResponse(attachmentJSON(attachment, r.language)))
}

// recordIDOf is the RecordID of a table's record by its key ("" when the table or record is
// not there)
func (h *AttachmentsHandler) recordIDOf(r *attachmentRequest, tableName, key string) string {
	factory, ok := gtables.GetTableFactory(tableName)
	if !ok {
		return ""
	}
	table := factory()
	table.InitWithDBType(h.db, r.sess.GetCompany(), h.dbType)
	described, ok := table.(recordid.Described)
	if !ok || !table.Get(parseRecordKey(key, table)) {
		return ""
	}
	id, err := recordid.Format(described)
	if err != nil {
		return ""
	}
	return id.String()
}

// gtablesMaxSize is the Content field's max_size (the largest attachment)
func gtablesMaxSize() int {
	for _, f := range (&gtables.DocumentAttachment{}).GetFields() {
		if f.No == gtables.DocumentAttachment_FieldNo.Content {
			return f.MaxSize
		}
	}
	return 0
}
