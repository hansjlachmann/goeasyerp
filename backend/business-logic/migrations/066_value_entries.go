package migrations

import (
	fmigrations "github.com/hansjlachmann/goeasyerp/backend/foundation/migrations"
)

func init() {
	Register(&Migration066ValueEntries{})
}

// Migration066ValueEntries goes with the value entries (table 910) and their links to the G/L
// entries (table 911). The READER role may read them, as all business tables; the tables come
// from the table sync.
type Migration066ValueEntries struct{}

func (m *Migration066ValueEntries) Version() int {
	return 66
}

func (m *Migration066ValueEntries) Name() string {
	return "value_entries"
}

func (m *Migration066ValueEntries) Description() string {
	return "READER reads the value entries and their links to the G/L entries"
}

func (m *Migration066ValueEntries) Up(ctx *fmigrations.Context) error {
	return grantReaderRead(ctx, []string{"VALUE_ENTRY", "VALUE_ENTRY_GL_LINK"})
}
