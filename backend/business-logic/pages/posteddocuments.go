package pages

import (
	"math"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/pages"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Page 933 Posted Documents: the entry numbers of the record's attachments, which the
// Attachments action filters Document Attachments with ("0", no entry, when it has none)
func init() {
	pages.OnAfterGetRecord(933, func(rec *gtables.PostedDocument, page *pages.Control) {
		filter := "0"
		entryNos, err := tables.AttachmentEntryNos(rec, gtables.PostedDocumentTableID, rec.Record_id.String())
		if err == nil && len(entryNos) > 0 {
			filter = tables.EntryNoFilters(entryNos[rec.Record_id.String()], math.MaxInt)[0].Filter
		}
		page.SetValue("attachment_filter", types.Text(filter))
	})
}
