package tables

import (
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// A blocked project takes no new costs or sales: it is refused when entered on a sales or
// purchase document, its lines or a general journal line, as in the project journal.

// TestProjectNotBlocked: the project exists and is not blocked (a blank project: nothing to
// check)
func TestProjectNotBlocked(src ftables.Source, projectNo types.Code) error {
	if projectNo == "" {
		return nil
	}
	project := gtables.NewProject(src)
	err := project.GetOrError(projectNo)
	if err != nil {
		return err
	}
	return project.TestField("blocked", false)
}

func (salesHeaderLogic) OnValidate_Project_no(rec *gtables.SalesHeader) error {
	return TestProjectNotBlocked(rec, rec.Project_no)
}

func (purchaseHeaderLogic) OnValidate_Project_no(rec *gtables.PurchaseHeader) error {
	return TestProjectNotBlocked(rec, rec.Project_no)
}

func (genJournalLineLogic) OnValidate_Project_no(rec *gtables.GenJournalLine) error {
	return TestProjectNotBlocked(rec, rec.Project_no)
}
