package tables

import (
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// valueEntryLogic is the business logic of table 910 Value_Entry.
// Add a trigger when it is needed: the available triggers are listed at the
// top of generated/tables/internal/valueentry/valueentry_gen.go. The field rules of the definition
// (required, length, range) are checked after OnInsert and OnModify.
type valueEntryLogic struct{}

func init() { gtables.RegisterValueEntryLogic(valueEntryLogic{}) }

// OnInsert runs before a new record is inserted
func (valueEntryLogic) OnInsert(rec *gtables.ValueEntry) error {
	return nil
}

// OnModify runs before a record is modified
func (valueEntryLogic) OnModify(rec *gtables.ValueEntry) error {
	return nil
}

// OnDelete runs before a record is deleted
func (valueEntryLogic) OnDelete(rec *gtables.ValueEntry) error {
	return nil
}

// OnRename runs before a primary key field is changed (rec.OldValue has the old value)
func (valueEntryLogic) OnRename(rec *gtables.ValueEntry) error {
	return nil
}
