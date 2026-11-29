// Package recref is RecordRef and FieldRef: code that works with any table and any field by
// number, without knowing them when it is compiled (a routine that copies, exports or checks
// the records of a table it is given). A RecordRef wraps a generated record (tables.Table),
// found by the table's number or name in the registry the generated code hands over at start
// (RegisterTables); its FieldRefs read and set the record's fields by number.
//
// The classic functions: OPEN (Open), NUMBER, NAME, GET, INIT, SETFILTER, SETRANGE, RESET,
// FINDSET, NEXT, FINDFIRST, ISEMPTY, COUNT, INSERT, MODIFY, DELETE, RENAME, RECORDID,
// FIELDCOUNT, FIELDINDEX, FIELD; on a field VALUE, VALIDATE, CALCFIELD, SETFILTER, SETRANGE.
package recref

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
)

// record is what every generated record has besides tables.Table (a test checks every table)
type record interface {
	tables.Table
	recordid.Described
	SetFieldValue(no int, value any) bool
	SetRange(fieldName string, values ...interface{})
	FindFirst() bool
	IsEmpty() bool
	Reset()
	Init()
	Rename(newKey ...interface{}) bool
	GetFilter(fieldName string) string
	FlowFilterExpressions() []tables.FieldFilter
	TableCaption(language ...string) string
	FieldCaption(fieldName string, language ...string) string
	SetDB(db database.Executor)
}

var (
	mu       sync.RWMutex
	newByID  func(tableID int) (tables.Table, bool)
	idByName func(name string) (int, bool)
)

// RegisterTables sets how a record is made by its table's number and how a name gives the
// number (the generated code)
func RegisterTables(byID func(tableID int) (tables.Table, bool), byName func(name string) (int, bool)) {
	mu.Lock()
	defer mu.Unlock()
	newByID, idByName = byID, byName
}

// ErrUnknownTable: no table has the number or name
var ErrUnknownTable = errors.New("no such table")

// RecordRef is a record of a table chosen at run time
type RecordRef struct {
	rec     record
	db      database.Executor
	dbType  database.DBType
	company string
	nos     []int // the fields' numbers in number order (FieldIndex)
}

// Open opens the table with the number in the company (OPEN)
func Open(db database.Executor, dbType database.DBType, company string, tableID int) (*RecordRef, error) {
	mu.RLock()
	byID := newByID
	mu.RUnlock()
	if byID == nil {
		return nil, ErrUnknownTable
	}
	t, ok := byID(tableID)
	if !ok {
		return nil, fmt.Errorf("table %d: %w", tableID, ErrUnknownTable)
	}
	rec, ok := t.(record)
	if !ok {
		return nil, fmt.Errorf("table %d cannot be opened as a RecordRef", tableID)
	}
	rec.InitWithDBType(db, company, dbType)
	r := &RecordRef{rec: rec, db: db, dbType: dbType, company: company}
	fields := rec.TableFields()
	for _, f := range fields.Fields {
		r.nos = append(r.nos, f.Info.No)
	}
	for _, f := range fields.FlowFilters {
		r.nos = append(r.nos, f.No)
	}
	sort.Ints(r.nos)
	return r, nil
}

// OpenByName opens the table by its name — the registry name or the YAML name (OPEN)
func OpenByName(db database.Executor, dbType database.DBType, company, name string) (*RecordRef, error) {
	mu.RLock()
	byName := idByName
	mu.RUnlock()
	if byName == nil {
		return nil, ErrUnknownTable
	}
	id, ok := byName(name)
	if !ok {
		return nil, fmt.Errorf("table %q: %w", name, ErrUnknownTable)
	}
	return Open(db, dbType, company, id)
}

// Close lets the RecordRef go (CLOSE): it may not be used afterwards
func (r *RecordRef) Close() { r.rec = nil }

// Number is the table's number (NUMBER)
func (r *RecordRef) Number() int { return r.rec.GetTableID() }

// Name is the table's name (NAME)
func (r *RecordRef) Name() string { return r.rec.GetTableName() }

// Caption is the table's caption in the language (default en-US)
func (r *RecordRef) Caption(language ...string) string { return r.rec.TableCaption(language...) }

// Table is the record itself, for code that needs more than the RecordRef offers
func (r *RecordRef) Table() tables.Table { return r.rec }

// KeyFields are the numbers of the primary key fields in key order
func (r *RecordRef) KeyFields() []int { return recordid.KeyFieldNos(r.rec.TableFields()) }

// Get reads the record the RecordID names (GET); false when it does not exist or the RecordID
// is of another table
func (r *RecordRef) Get(id recordid.RecordID) bool {
	if id.TableID() != r.Number() {
		return false
	}
	texts := id.KeyValues()
	keys := r.KeyFields()
	if len(texts) != len(keys) {
		return false
	}
	values := make([]any, len(keys))
	fields := r.rec.TableFields()
	for i, no := range keys {
		v, err := parseKeyValue(fields.Fields[fields.IndexOfNo(no)].Kind, texts[i])
		if err != nil {
			return false
		}
		values[i] = v
	}
	return r.GetByKey(values...)
}

// GetByKey reads the record with the key values in key order (GET with the key)
func (r *RecordRef) GetByKey(values ...any) bool {
	keys := r.KeyFields()
	if len(values) != len(keys) {
		return false
	}
	key := make(map[string]interface{}, len(keys))
	for i, no := range keys {
		f := r.Field(no)
		v, err := f.convert(values[i])
		if err != nil {
			return false
		}
		key[f.Name()] = v
	}
	return r.rec.Get(key)
}

// Init gives the fields their initial values; the key is kept (INIT)
func (r *RecordRef) Init() { r.rec.Init() }

// SetFilter filters a field (SETFILTER)
func (r *RecordRef) SetFilter(fieldNo int, expression string) error {
	f := r.Field(fieldNo)
	if f == nil {
		return r.unknownField(fieldNo)
	}
	return f.SetFilter(expression)
}

// SetRange filters a field on a value or a range; without values the filter is removed
// (SETRANGE)
func (r *RecordRef) SetRange(fieldNo int, values ...any) error {
	f := r.Field(fieldNo)
	if f == nil {
		return r.unknownField(fieldNo)
	}
	return f.SetRange(values...)
}

// Reset removes the filters and the key order (RESET)
func (r *RecordRef) Reset() { r.rec.Reset() }

// FindSet reads the first record in the filters (FINDSET)
func (r *RecordRef) FindSet() bool { return r.rec.FindSet() }

// Next moves to the next record (NEXT)
func (r *RecordRef) Next(steps ...int) bool { return r.rec.Next(steps...) }

// FindFirst reads the first record in the filters (FINDFIRST)
func (r *RecordRef) FindFirst() bool { return r.rec.FindFirst() }

// IsEmpty reports whether no record is in the filters (ISEMPTY)
func (r *RecordRef) IsEmpty() bool { return r.rec.IsEmpty() }

// Count is the number of records in the filters (COUNT)
func (r *RecordRef) Count() int { return r.rec.Count() }

// Insert inserts the record (INSERT); TriggerError tells why it was refused
func (r *RecordRef) Insert(runTrigger bool) bool { return r.rec.Insert(runTrigger) }

// Modify modifies the record (MODIFY)
func (r *RecordRef) Modify(runTrigger bool) bool { return r.rec.Modify(runTrigger) }

// Delete deletes the record (DELETE)
func (r *RecordRef) Delete(runTrigger bool) bool { return r.rec.Delete(runTrigger) }

// TriggerError is why the last Insert, Modify, Delete or Rename was refused
func (r *RecordRef) TriggerError() error { return r.rec.TriggerError() }

// Rename gives the record a new key, the values in key order (RENAME): the fields of other
// tables that refer to it follow, the stored RecordIDs too. Outside a transaction it runs in a
// transaction of its own, so a reference that cannot follow undoes the rename.
func (r *RecordRef) Rename(newKey ...any) bool {
	keys := r.KeyFields()
	if len(newKey) != len(keys) {
		return false
	}
	values := make([]interface{}, len(keys))
	for i, no := range keys {
		v, err := r.Field(no).convert(newKey[i])
		if err != nil {
			return false
		}
		values[i] = v
	}
	db, ok := r.db.(*sql.DB)
	if !ok {
		return r.rec.Rename(values...)
	}
	tx, err := tables.BeginTransaction(db)
	if err != nil {
		return false
	}
	r.rec.SetDB(tx)
	defer r.rec.SetDB(r.db)
	if !r.rec.Rename(values...) {
		_ = tables.Rollback(tx)
		return false
	}
	return tables.Commit(tx) == nil
}

// RecordID is the record's RecordID (RECORDID)
func (r *RecordRef) RecordID() (recordid.RecordID, error) { return recordid.Format(r.rec) }

// FieldCount is the number of the table's fields, FlowFields and FlowFilters included
// (FIELDCOUNT)
func (r *RecordRef) FieldCount() int { return len(r.nos) }

// FieldIndex is the i-th field (1-based) in field number order (FIELDINDEX); nil outside
func (r *RecordRef) FieldIndex(i int) *FieldRef {
	if i < 1 || i > len(r.nos) {
		return nil
	}
	return r.Field(r.nos[i-1])
}

// Field is the field with the number (FIELD); nil when the table has none
func (r *RecordRef) Field(no int) *FieldRef {
	fields := r.rec.TableFields()
	i := fields.IndexOfNo(no)
	if i >= 0 {
		return &FieldRef{ref: r, no: no, meta: &fields.Fields[i]}
	}
	for _, f := range fields.FlowFilters {
		if f.No == no {
			return &FieldRef{ref: r, no: no, flowFilter: f}
		}
	}
	return nil
}

// FieldByName is the field with the name (case-insensitive); nil when the table has none
func (r *RecordRef) FieldByName(name string) *FieldRef {
	no := r.rec.TableFields().FieldNo(name)
	if no == 0 {
		return nil
	}
	return r.Field(no)
}

// FieldExists reports whether the table has a field with the number
func (r *RecordRef) FieldExists(no int) bool { return r.Field(no) != nil }

func (r *RecordRef) unknownField(no int) error {
	return fmt.Errorf("table %s has no field %d", r.Name(), no)
}
