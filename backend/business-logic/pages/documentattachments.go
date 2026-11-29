package pages

import (
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/pages"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Page 1173 Document Attachments: the record each file is attached to, as people read it
// ("Vendor: V10000")
func init() {
	pages.OnAfterGetRecord(1173, func(rec *gtables.DocumentAttachment, page *pages.Control) {
		record := string(rec.Record_id)
		id, err := recordid.Parse(record)
		if err == nil {
			record = id.Display(fcodeunits.CurrentLanguage())
		}
		page.SetValue("record", types.Text(record))
	})
}
