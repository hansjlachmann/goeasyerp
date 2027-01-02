package genjnl

import (
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// postedLine is a journal line and the document it was posted in: the posted number, which a
// posting number series makes another than the line's
type postedLine struct {
	id          recordid.RecordID
	empty       bool // not posted, but deleted with the batch
	documentNo  types.Code
	postingDate types.Date
	description types.Text
	sourceCode  types.Code
}

// notePostedLine keeps what moveAttachments needs of a line: posted is genJnlLine as it was
// posted
func (b *GenJnlPostBatch) notePostedLine(genJnlLine, posted *gtables.GenJournalLine) error {
	id, err := recordid.Format(genJnlLine)
	if err != nil {
		return err
	}
	b.postedLines = append(b.postedLines, postedLine{
		id:          id,
		empty:       tables.GenJnlLineEmptyLine(posted),
		documentNo:  posted.Document_no,
		postingDate: posted.Posting_date,
		description: posted.Description,
		sourceCode:  posted.Source_code,
	})
	return nil
}

// moveAttachments moves the attachments of the posted lines, which are deleted next, to the
// Posted Document of each line's document
func (b *GenJnlPostBatch) moveAttachments() error {
	attached, err := tables.AttachmentEntryNos(b.src, gtables.GenJournalLineTableID, "")
	if err != nil {
		return err
	}
	for i, line := range b.postedLines {
		if len(attached[line.id.String()]) == 0 {
			continue
		}
		postedDocID, err := b.findPostedDocument(b.documentOf(i))
		if err != nil {
			return err
		}
		err = tables.MoveAttachments(b.src, line.id, postedDocID)
		if err != nil {
			return err
		}
	}
	return nil
}

// documentOf is the first line of a line's document. An empty line has none: it goes with the
// line before it, or the first one posted when it is above them all.
func (b *GenJnlPostBatch) documentOf(i int) postedLine {
	line := b.postedLines[i]
	if line.empty {
		for j, other := range b.postedLines {
			if !other.empty && (j < i || line.empty) {
				line = other
			}
		}
	}
	for _, other := range b.postedLines {
		if !other.empty && other.documentNo == line.documentNo && other.postingDate.Equal(line.postingDate) {
			return other
		}
	}
	return line
}

// findPostedDocument finds a document's Posted Document, or makes it
func (b *GenJnlPostBatch) findPostedDocument(document postedLine) (recordid.RecordID, error) {
	postedDoc := gtables.NewPostedDocument(b.src)
	if !postedDoc.Get(map[string]interface{}{"document_no": document.documentNo, "posting_date": document.postingDate}) {
		postedDoc.Init()
		postedDoc.Document_no = document.documentNo
		postedDoc.Posting_date = document.postingDate
		postedDoc.Description = types.Text(system.CopyStr(document.description.String(), 1, postedDoc.MaxStrLen("description")))
		postedDoc.Source_code = document.sourceCode
		err := postedDoc.InsertOrError(true)
		if err != nil {
			return recordid.RecordID{}, err
		}
	}
	return recordid.Format(postedDoc)
}
