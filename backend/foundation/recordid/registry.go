package recordid

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/i18n"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
)

// Field is a field of type RecordID: where references to records are stored (the generated
// table code registers every one — RegisterField)
type Field struct {
	Table  string // the table's name (its database table: "<company>$<Table>" or, global, "<Table>")
	Column string
	Global bool
	// DeleteWithOwner (YAML on_owner_delete: delete): the rows go when the record they refer
	// to is deleted with its triggers (DeleteOwned) — a record's attachments
	DeleteWithOwner bool
}

var (
	mu          sync.RWMutex
	fields      []Field
	tableLookup func(tableID int) (*tables.TableFields, bool)
)

// RegisterField registers a field of type RecordID (the generated code; tests)
func RegisterField(f Field) {
	mu.Lock()
	defer mu.Unlock()
	for _, existing := range fields {
		if existing == f {
			return
		}
	}
	fields = append(fields, f)
}

// UnregisterField removes a registered field (tests)
func UnregisterField(f Field) {
	mu.Lock()
	defer mu.Unlock()
	kept := fields[:0]
	for _, existing := range fields {
		if existing != f {
			kept = append(kept, existing)
		}
	}
	fields = kept
}

// Fields are the registered fields of type RecordID
func Fields() []Field {
	mu.RLock()
	defer mu.RUnlock()
	return append([]Field(nil), fields...)
}

// HasFields reports whether any field of type RecordID is registered (a rename only looks
// for references when there are places they can be)
func HasFields() bool {
	mu.RLock()
	defer mu.RUnlock()
	return len(fields) > 0
}

// HasOwnedFields reports whether a field of type RecordID takes its rows along when the record
// it refers to is deleted (the generated Delete looks for them only then)
func HasOwnedFields() bool {
	mu.RLock()
	defer mu.RUnlock()
	for _, f := range fields {
		if f.DeleteWithOwner {
			return true
		}
	}
	return false
}

// RegisterTables sets how a table's fields are found by its number (the generated code)
func RegisterTables(lookup func(tableID int) (*tables.TableFields, bool)) {
	mu.Lock()
	defer mu.Unlock()
	tableLookup = lookup
}

func lookupTable(tableID int) (*tables.TableFields, bool) {
	mu.RLock()
	lookup := tableLookup
	mu.RUnlock()
	if lookup == nil {
		return nil, false
	}
	return lookup(tableID)
}

// Display is the RecordID for people: "Purchase Header: Invoice, 1023" — the table's caption
// and the key values, options by their caption, in the language (the text itself when the
// table is not known)
func (id RecordID) Display(language string) string {
	if id.IsZero() {
		return ""
	}
	fields, ok := lookupTable(id.table)
	if !ok {
		return id.String()
	}
	ts := i18n.GetInstance()
	values := make([]string, len(id.values))
	keys := KeyFieldNos(fields)
	for i, v := range id.values {
		values[i] = v
		if i >= len(keys) {
			continue
		}
		meta := fields.Fields[fields.IndexOfNo(keys[i])]
		if meta.Kind != tables.KindOption {
			continue
		}
		n, err := strconv.Atoi(v)
		if err == nil && n >= 0 && n < len(meta.Options) {
			values[i] = ts.OptionCaption(fields.Table, meta.Info.Name, i18n.OptionKeys(meta.Options)[n], language)
		}
	}
	return ts.TableCaption(fields.Table, language) + ": " + strings.Join(values, ", ")
}

// RenameRecord gives the stored RecordIDs of a renamed record as it was (its old values by
// field name) the record's new RecordID — the generated Modify, in the rename's executor
func RenameRecord(db database.Executor, dbType database.DBType, company string, rec Described, oldValues map[string]any, global bool) error {
	oldID, err := FromValues(rec.GetTableID(), rec.TableFields(), oldValues)
	if err != nil {
		return err
	}
	newID, err := Format(rec)
	if err != nil {
		return err
	}
	return RenameReferences(db, dbType, company, oldID, newID, global)
}

// RenameReferences gives every stored reference to a renamed record its new RecordID: each
// registered RecordID field whose value is oldID exactly. A company table's record is referred
// to from the tables of its company (a global table's RecordID field does not say which
// company a record is in: it is not changed); a global table's record from every company's
// tables and the global tables. Run in the rename's transaction (db); the first error is
// returned, so the rename fails.
func RenameReferences(db database.Executor, dbType database.DBType, company string, oldID, newID RecordID, global bool) error {
	if oldID.Equal(newID) || !HasFields() {
		return nil
	}
	var companies []string
	if global {
		names, err := companyNames(db, dbType)
		if err != nil {
			return err
		}
		companies = names
	} else {
		companies = []string{company}
	}
	old, renamed := oldID.String(), newID.String()
	if len(renamed) > MaxLength {
		return ErrTooLong
	}
	for _, f := range Fields() {
		for _, table := range physicalTables(f, companies, global) {
			found, err := tableExists(db, dbType, table)
			if err != nil {
				return err
			}
			if !found {
				continue // no table, no references (a database the table sync has not reached)
			}
			query := fmt.Sprintf(`UPDATE %s SET %s = %s WHERE %s = %s`, quote(table), quote(f.Column), placeholder(dbType, 1),
				quote(f.Column), placeholder(dbType, 2))
			_, err = db.Exec(query, renamed, old)
			if err != nil {
				return fmt.Errorf("RecordID references in %s.%s: %w", table, f.Column, err)
			}
		}
	}
	return nil
}

// DeleteOwned deletes the rows that belong to a record being deleted: in every registered
// RecordID field with DeleteWithOwner, the rows whose value is the record's RecordID — the
// generated Delete (with triggers), in the delete's executor; the first error is returned, so
// the delete fails. Which tables are looked in follows RenameReferences: a company record's
// rows in its company, a global record's in every company and the global tables.
func DeleteOwned(db database.Executor, dbType database.DBType, company string, rec Described, global bool) error {
	id, err := Format(rec)
	if err != nil {
		return err
	}
	var companies []string
	if global {
		companies, err = companyNames(db, dbType)
		if err != nil {
			return err
		}
	} else {
		companies = []string{company}
	}
	for _, f := range Fields() {
		if !f.DeleteWithOwner {
			continue
		}
		for _, table := range physicalTables(f, companies, global) {
			found, err := tableExists(db, dbType, table)
			if err != nil {
				return err
			}
			if !found {
				continue
			}
			query := fmt.Sprintf(`DELETE FROM %s WHERE %s = %s`, quote(table), quote(f.Column), placeholder(dbType, 1))
			_, err = db.Exec(query, id.String())
			if err != nil {
				return fmt.Errorf("rows of %s.%s that belong to %s: %w", table, f.Column, id, err)
			}
		}
	}
	return nil
}

// physicalTables are the database tables of a RecordID field that can refer to a record of
// the companies (a global field only to a global record)
func physicalTables(f Field, companies []string, global bool) []string {
	switch {
	case f.Global && global:
		return []string{f.Table}
	case f.Global:
		return nil
	}
	physical := make([]string, 0, len(companies))
	for _, c := range companies {
		physical = append(physical, c+"$"+f.Table)
	}
	return physical
}

// companyNames are the companies (the global Company table), in name order
func companyNames(db database.Executor, dbType database.DBType) ([]string, error) {
	found, err := tableExists(db, dbType, "Company")
	if err != nil || !found {
		return nil, err
	}
	rows, err := db.Query(`SELECT name FROM "Company"`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var names []string
	for rows.Next() {
		var name string
		err = rows.Scan(&name)
		if err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, rows.Err()
}

func quote(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

func placeholder(dbType database.DBType, n int) string {
	if dbType == database.DBTypePostgres {
		return "$" + strconv.Itoa(n)
	}
	return "?"
}

// tableExists reports whether the database has the table (in the search path on PostgreSQL) —
// asked before a statement on it, since a failed statement ends a PostgreSQL transaction
func tableExists(db database.Executor, dbType database.DBType, name string) (bool, error) {
	var found bool
	var err error
	if dbType == database.DBTypePostgres {
		err = db.QueryRow(`SELECT to_regclass($1) IS NOT NULL`, quote(name)).Scan(&found)
	} else {
		var n int
		err = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&n)
		found = n > 0
	}
	return found, err
}
