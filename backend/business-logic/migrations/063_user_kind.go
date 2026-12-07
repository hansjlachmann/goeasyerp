package migrations

import (
	"fmt"

	fmigrations "github.com/hansjlachmann/goeasyerp/backend/foundation/migrations"
)

func init() {
	Register(&Migration063UserKind{})
}

// Migration063UserKind goes with User 12 Kind (Person, API Only, AI Agent), which takes the
// place of 11 API Only on the pages: the users with API Only ticked become Kind API Only.
type Migration063UserKind struct{}

func (m *Migration063UserKind) Version() int {
	return 63
}

func (m *Migration063UserKind) Name() string {
	return "user_kind"
}

func (m *Migration063UserKind) Description() string {
	return "Users with API Only ticked get Kind API Only"
}

// userKindAPIOnly is the option value API Only of User 12 Kind
const userKindAPIOnly = 1

func (m *Migration063UserKind) Up(ctx *fmigrations.Context) error {
	exists, err := ctx.TableExists("User")
	if err != nil || !exists {
		return err
	}
	hasAPIOnly, err := ctx.ColumnExists("User", "api_only")
	if err != nil || !hasAPIOnly {
		return err
	}
	err = ctx.AddColumnIfNotExists("User", "kind", "INTEGER DEFAULT 0")
	if err != nil {
		return err
	}
	return ctx.ExecuteSQL(fmt.Sprintf(`UPDATE "User" SET kind = %d WHERE api_only = TRUE`, userKindAPIOnly))
}
