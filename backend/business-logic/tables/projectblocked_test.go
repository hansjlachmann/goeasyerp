package tables

import (
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// A blocked project is refused on sales and purchase documents and lines and on general journal
// lines; an unblocked one is taken.
func TestBlockedProjectRefusedOnLines(t *testing.T) {
	src := newProjectCompany(t)
	validateAll := func() []error {
		salesHeader := gtables.NewSalesHeader(src)
		purchHeader := gtables.NewPurchaseHeader(src)
		salesLine := gtables.NewSalesLine(src)
		purchLine := gtables.NewPurchaseLine(src)
		genJnlLine := gtables.NewGenJournalLine(src)
		return []error{
			salesHeader.Validate("project_no", types.Code("P00001")),
			purchHeader.Validate("project_no", types.Code("P00001")),
			salesLine.Validate("project_no", types.Code("P00001")),
			purchLine.Validate("project_no", types.Code("P00001")),
			genJnlLine.Validate("project_no", types.Code("P00001")),
		}
	}
	for i, err := range validateAll() {
		// the sales line (2) goes on to price itself from its header, which it has not here
		if err != nil && i != 2 {
			t.Errorf("project not blocked, record %d: %v", i, err)
		}
	}

	project := gtables.NewProject(src)
	mustNoErr(t, project.GetOrError(types.Code("P00001")))
	project.Blocked = true
	mustNoErr(t, project.ModifyOrError(false))
	want := TestProjectNotBlocked(src, "P00001")
	if want == nil {
		t.Fatal("blocked project not refused")
	}
	for i, err := range validateAll() {
		if err == nil || err.Error() != want.Error() {
			t.Errorf("blocked project on record %d: %v, want %v", i, err, want)
		}
	}
	if err := TestProjectNotBlocked(src, ""); err != nil {
		t.Errorf("blank project: %v", err)
	}
}
