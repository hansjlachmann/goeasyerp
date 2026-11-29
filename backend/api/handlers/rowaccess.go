package handlers

import (
	"strconv"
	"strings"
	"sync"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Row restrictions: a table whose rows a user may see through the table API depends on more
// than the permissions on the table itself (Document Attachment: the rows of the tables the
// user may read). A restriction gives the field and the values the user may see; the list
// queries (list, ids, copy, delete-many) get it as a filter in a group of its own, and a
// single record (card, modify, delete) outside it is not found.

// RowRestriction gives the field and its allowed values for the user; restricted false: every
// row
type RowRestriction func(sess *session.Session) (field string, allowed []int, restricted bool)

// rowAccessFilterGroup is the filter group of a restriction (below the groups code uses and
// FindKeyFilterGroup)
const rowAccessFilterGroup = -2

var (
	rowMu           sync.RWMutex
	rowRestrictions = map[string]RowRestriction{}
)

// RestrictRows sets the restriction of a table (its registry name)
func RestrictRows(table string, fn RowRestriction) {
	rowMu.Lock()
	defer rowMu.Unlock()
	rowRestrictions[strings.ToUpper(table)] = fn
}

func rowRestriction(table string, sess *session.Session) (string, []int, bool) {
	rowMu.RLock()
	fn := rowRestrictions[strings.ToUpper(table)]
	rowMu.RUnlock()
	if fn == nil || sess == nil {
		return "", nil, false
	}
	return fn(sess)
}

// applyRowRestriction filters a list query to the rows the user may see
func applyRowRestriction(table ftables.Table, tableName string, sess *session.Session) {
	field, allowed, restricted := rowRestriction(tableName, sess)
	if !restricted {
		return
	}
	grouped, ok := table.(interface{ FilterGroup(group ...int) int })
	if !ok {
		return
	}
	parts := make([]string, 0, len(allowed))
	for _, v := range allowed {
		parts = append(parts, strconv.Itoa(v))
	}
	filter := strings.Join(parts, "|")
	if filter == "" {
		filter = "-2147483648" // no table: no row
	}
	previous := grouped.FilterGroup(rowAccessFilterGroup)
	table.SetFilter(field, filter)
	grouped.FilterGroup(previous)
}

// rowAllowed reports whether the user may see the record the table holds
func rowAllowed(table ftables.Table, tableName string, sess *session.Session) bool {
	field, allowed, restricted := rowRestriction(tableName, sess)
	if !restricted {
		return true
	}
	rec, ok := table.(interface{ FieldValue(no int) (any, bool) })
	if !ok {
		return false
	}
	for _, f := range table.GetFields() {
		if f.Name != field {
			continue
		}
		value, _ := rec.FieldValue(f.No)
		n, isInt := value.(int)
		if !isInt {
			return false
		}
		for _, a := range allowed {
			if a == n {
				return true
			}
		}
		return false
	}
	return false
}

func init() {
	// Document Attachment: the attachments of the tables the user may read
	RestrictRows(gtables.DocumentAttachmentTableName, func(sess *session.Session) (string, []int, bool) {
		if sess.IsSuper {
			return "", nil, false
		}
		var allowed []int
		for id := range gtables.NewRecords() {
			name, ok := gtables.RegistryNameByID(id)
			if ok && sess.HasPermission(name, session.PermRead) {
				allowed = append(allowed, id)
			}
		}
		return "table_id", allowed, true
	})
}
