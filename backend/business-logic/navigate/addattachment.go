package navigate

import (
	"strings"

	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/format"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// PostedDocumentKey reads the Document No. and Posting Date of Navigate's Add Attachment: one
// value each, of a document Navigate finds at least one line for (any table the user may read).
// The attachment belongs to exactly one document, so filters are refused.
func PostedDocumentKey(src ftables.Source, documentNo, postingDate string) (types.Code, types.Date, error) {
	language := fcodeunits.CurrentLanguage()
	if strings.TrimSpace(documentNo) == "" || strings.TrimSpace(postingDate) == "" {
		return "", types.Date{}, apperrors.AttachmentDocumentBlank()
	}
	postedDoc := gtables.NewPostedDocument(src)
	if isFilter(documentNo) {
		return "", types.Date{}, apperrors.AttachmentOneValue(postedDoc.FieldCaption("document_no", language))
	}
	date, err := types.NewDateFromString(strings.TrimSpace(postingDate))
	if err != nil {
		return "", types.Date{}, apperrors.AttachmentOneValue(postedDoc.FieldCaption("posting_date", language))
	}
	no := types.NewCode(documentNo)

	docEntry := gtables.NewDocumentEntry(src)
	err = docEntry.InitTemporary(src.GetDB(), src.GetCompany(), src.GetDBType())
	if err != nil {
		return "", types.Date{}, err
	}
	err = FindRecords(docEntry, no.String(), date.String())
	if err != nil {
		return "", types.Date{}, err
	}
	if docEntry.IsEmpty() {
		return "", types.Date{}, apperrors.AttachmentNothingPosted(no.String(), format.Date(date, language))
	}
	return no, date, nil
}

// isFilter: the text finds other values than itself as a filter — a range, a list, a wildcard, a
// comparison, or the blank value
func isFilter(text string) bool {
	text = strings.TrimSpace(text)
	return strings.ContainsAny(text, "|*") || strings.Contains(text, "..") || text == "''" ||
		strings.HasPrefix(text, "<>") || ftables.FilterComparison(text) != ""
}

// FindPostedDocument finds the Posted Document of a document no. and posting date, or makes it —
// with the description and source code of the document's first G/L entry, when it has one
func FindPostedDocument(src ftables.Source, documentNo types.Code, postingDate types.Date) (recordid.RecordID, error) {
	postedDoc := gtables.NewPostedDocument(src)
	if !postedDoc.Get(map[string]interface{}{"document_no": documentNo, "posting_date": postingDate}) {
		postedDoc.Init()
		postedDoc.Document_no = documentNo
		postedDoc.Posting_date = postingDate
		glEntry := gtables.NewGLEntry(src)
		glEntry.SetRange("document_no", documentNo)
		glEntry.SetRange("posting_date", postingDate)
		if fcodeunits.CanRead("G_L_Entry") && glEntry.FindFirst() {
			postedDoc.Description = types.Text(system.CopyStr(glEntry.Description.String(), 1, postedDoc.MaxStrLen("description")))
			postedDoc.Source_code = glEntry.Source_code
		}
		err := postedDoc.InsertOrError(true)
		if err != nil {
			return recordid.RecordID{}, err
		}
	}
	return recordid.Format(postedDoc)
}
