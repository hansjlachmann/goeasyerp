package errors

import "strconv"

// Files in BLOB fields of content any and Document Attachment (table 1173)
const (
	ErrFileEmpty                 ErrorCode = "ERR_FILE_EMPTY"
	ErrFileTooLarge              ErrorCode = "ERR_FILE_TOO_LARGE"
	ErrAttachmentRecordIDInvalid ErrorCode = "ERR_ATTACHMENT_RECORD_ID_INVALID"
	ErrAttachmentRecordNotFound  ErrorCode = "ERR_ATTACHMENT_RECORD_NOT_FOUND"
	ErrAttachmentDuplicate       ErrorCode = "ERR_ATTACHMENT_DUPLICATE"
	ErrAttachmentNotFound        ErrorCode = "ERR_ATTACHMENT_NOT_FOUND"
	ErrAttachmentNoPreview       ErrorCode = "ERR_ATTACHMENT_NO_PREVIEW"
	ErrAttachmentNoFile          ErrorCode = "ERR_ATTACHMENT_NO_FILE"
	ErrAttachmentNoPermission    ErrorCode = "ERR_ATTACHMENT_NO_PERMISSION"
	ErrAttachmentPosted          ErrorCode = "ERR_ATTACHMENT_POSTED"
	ErrAttachmentDocumentBlank   ErrorCode = "ERR_ATTACHMENT_DOCUMENT_BLANK"
	ErrAttachmentOneValue        ErrorCode = "ERR_ATTACHMENT_ONE_VALUE"
	ErrAttachmentNothingPosted   ErrorCode = "ERR_ATTACHMENT_NOTHING_POSTED"
)

// FileEmpty: an uploaded file has no bytes
func FileEmpty() *AppError { return raised(&AppError{Code: ErrFileEmpty}) }

// FileTooLarge: an uploaded file is above the limit (bytes; the message says MB)
func FileTooLarge(max int) *AppError {
	return raised(&AppError{Code: ErrFileTooLarge, Params: []string{strconv.FormatFloat(float64(max)/1_000_000, 'f', -1, 64)}})
}

// AttachmentRecordIDInvalid: the text is not a record's RecordID
func AttachmentRecordIDInvalid(text string) *AppError {
	return raised(&AppError{Code: ErrAttachmentRecordIDInvalid, Params: []string{text}})
}

// AttachmentRecordNotFound: a file is attached to a record that does not exist (the record as
// people read it)
func AttachmentRecordNotFound(record string) *AppError {
	return raised(&AppError{Code: ErrAttachmentRecordNotFound, Params: []string{record}})
}

// AttachmentDuplicate: the same file (by its hash) is attached to the record already
func AttachmentDuplicate(fileName, record string) *AppError {
	return raised(&AppError{Code: ErrAttachmentDuplicate, Params: []string{fileName, record}})
}

// AttachmentNotFound: no attachment with the entry number
func AttachmentNotFound(entryNo string) *AppError {
	return raised(&AppError{Code: ErrAttachmentNotFound, Params: []string{entryNo}})
}

// AttachmentNoPreview: only PDF files and PNG, JPEG and WebP pictures are shown in the browser
func AttachmentNoPreview() *AppError { return raised(&AppError{Code: ErrAttachmentNoPreview}) }

// AttachmentNoFile: an upload without a file
func AttachmentNoFile() *AppError { return raised(&AppError{Code: ErrAttachmentNoFile}) }

// AttachmentNoPermission: the user may not read (or change) the records of the table the file
// is attached to (its caption)
func AttachmentNoPermission(table string) *AppError {
	return raised(&AppError{Code: ErrAttachmentNoPermission, Params: []string{table}})
}

// AttachmentPosted: a file attached to a posted document (as people read it) is deleted only by
// SUPER
func AttachmentPosted(fileName, document string) *AppError {
	return raised(&AppError{Code: ErrAttachmentPosted, Params: []string{fileName, document}})
}

// AttachmentDocumentBlank: Navigate's Add Attachment without a Document No. or Posting Date
func AttachmentDocumentBlank() *AppError { return raised(&AppError{Code: ErrAttachmentDocumentBlank}) }

// AttachmentOneValue: the field (its caption) has a range, a list or a wildcard, where a file is
// attached to one document
func AttachmentOneValue(field string) *AppError {
	return raised(&AppError{Code: ErrAttachmentOneValue, Params: []string{field}})
}

// AttachmentNothingPosted: no entry or posted document has the number and posting date
func AttachmentNothingPosted(documentNo, postingDate string) *AppError {
	return raised(&AppError{Code: ErrAttachmentNothingPosted, Params: []string{documentNo, postingDate}})
}
