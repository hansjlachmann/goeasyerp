package migrations

import (
	"fmt"

	fmigrations "github.com/hansjlachmann/goeasyerp/backend/foundation/migrations"
)

func init() {
	Register(&Migration062RecurringJobsDaily{})
}

// Migration062RecurringJobsDaily gives the jobs marked Recurring Job whose Recurrence is still
// Once the recurrence Daily: the scheduler only reads Recurrence, so such a job went On Hold
// after its first successful run. From now on Recurring Job follows Recurrence (Job Queue
// OnValidate), so the two cannot disagree again.
type Migration062RecurringJobsDaily struct{}

func (m *Migration062RecurringJobsDaily) Version() int {
	return 62
}

func (m *Migration062RecurringJobsDaily) Name() string {
	return "recurring_jobs_daily"
}

func (m *Migration062RecurringJobsDaily) Description() string {
	return "Job_Queue: Recurring Job with Recurrence Once becomes Recurrence Daily"
}

// recurrenceOnce and recurrenceDaily are the Job_Queue Recurrence options by number
const (
	recurrenceOnce  = 0
	recurrenceDaily = 3
)

func (m *Migration062RecurringJobsDaily) Up(ctx *fmigrations.Context) error {
	return ctx.ForEachCompanyTable("Job_Queue", func(table string) error {
		// A company entered for the first time gets its tables from the sync after this
		exists, err := ctx.TableExists(table)
		if err != nil || !exists {
			return err
		}
		return ctx.UpdateData(table, fmt.Sprintf("recurrence = %d", recurrenceDaily), fmt.Sprintf("recurring_job = TRUE AND recurrence = %d", recurrenceOnce))
	})
}
