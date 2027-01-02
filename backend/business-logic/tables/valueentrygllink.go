package tables

import (
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// valueEntryGLLinkLogic is the business logic of table 911 Value_Entry_GL_Link.
// Add a trigger when it is needed: the available triggers are listed at the
// top of generated/tables/internal/valueentrygllink/valueentrygllink_gen.go. The field rules of the definition
// (required, length, range) are checked after OnInsert and OnModify.
type valueEntryGLLinkLogic struct{}

func init() { gtables.RegisterValueEntryGLLinkLogic(valueEntryGLLinkLogic{}) }

// OnInsert runs before a new record is inserted
func (valueEntryGLLinkLogic) OnInsert(rec *gtables.ValueEntryGLLink) error {
	return nil
}

// OnModify runs before a record is modified
func (valueEntryGLLinkLogic) OnModify(rec *gtables.ValueEntryGLLink) error {
	return nil
}

// OnDelete runs before a record is deleted
func (valueEntryGLLinkLogic) OnDelete(rec *gtables.ValueEntryGLLink) error {
	return nil
}

// OnRename runs before a primary key field is changed (rec.OldValue has the old value)
func (valueEntryGLLinkLogic) OnRename(rec *gtables.ValueEntryGLLink) error {
	return nil
}
