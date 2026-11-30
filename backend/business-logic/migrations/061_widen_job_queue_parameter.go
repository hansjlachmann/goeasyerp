package migrations

import (
	"fmt"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	fmigrations "github.com/hansjlachmann/goeasyerp/backend/foundation/migrations"
)

func init() {
	Register(&Migration061WidenJobQueueParameter{})
}

// Migration061WidenJobQueueParameter widens Job_Queue.parameter from 250 to 2000 characters:
// the definition was widened for the dialog fields of a JSON parameter, but table sync only
// adds columns, so databases made before kept VARCHAR(250) and refused a longer parameter.
// Altered here on Postgres (SQLite does not enforce the length); the parameters are kept.
type Migration061WidenJobQueueParameter struct{}

func (m *Migration061WidenJobQueueParameter) Version() int {
	return 61
}

func (m *Migration061WidenJobQueueParameter) Name() string {
	return "widen_job_queue_parameter"
}

func (m *Migration061WidenJobQueueParameter) Description() string {
	return "Job_Queue.parameter: 2000 characters (JSON parameters with dialog fields)"
}

func (m *Migration061WidenJobQueueParameter) Up(ctx *fmigrations.Context) error {
	if ctx.DBType != database.DBTypePostgres {
		return nil
	}
	return ctx.ForEachCompanyTable("Job_Queue", func(table string) error {
		// A company entered for the first time gets its tables from the sync after this
		exists, err := ctx.TableExists(table)
		if err != nil || !exists {
			return err
		}
		err = ctx.ChangeColumnType(table, "parameter", "VARCHAR(2000)")
		if err != nil {
			return fmt.Errorf("widen parameter: %w", err)
		}
		return nil
	})
}
