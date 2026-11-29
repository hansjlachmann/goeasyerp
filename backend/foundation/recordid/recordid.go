// Package recordid is the RecordID: a value that identifies one record — its table's number
// and the values of its primary key in key order — as a canonical text, so a field of type
// RecordID (table YAML `type: RecordID`) can store a reference to one exact record, and a
// rename of that record can find and update every reference by comparing the text.
//
// The text is "<table id>:<v1>|<v2>|…" — Purchase Header (38) invoice 1023 is "38:2|1023".
// Each value has one form: a code trimmed and in upper case, a text as it is, a whole number
// without leading zeros, an option its number, a date YYYY-MM-DD (a closing date
// CYYYY-MM-DD, as filters write it), a decimal its shortest exact form (1.5), a boolean 0/1,
// a date-time RFC 3339 in UTC to the second. "%", "|" and ":" in a value are percent-encoded
// (%25, %7C, %3A). The same record always gives the same text, byte for byte.
package recordid

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
)

// MaxLength is the length of a RecordID field (its column); a RecordID that does not fit is
// refused
const MaxLength = 500

// RecordID identifies one record: its table's number and its key values as canonical texts
type RecordID struct {
	table  int
	values []string
}

// Described is a record whose fields are described (every generated record: TableFields())
type Described interface {
	GetTableID() int
	TableFields() *tables.TableFields
	FieldValue(no int) (any, bool)
}

// ErrTooLong: the RecordID's text is longer than a RecordID field holds
var ErrTooLong = errors.New("the record's RecordID is longer than " + strconv.Itoa(MaxLength) + " characters")

// New makes a RecordID of a table's key values given as canonical texts (Parse, KeyValues)
func New(tableID int, values ...string) RecordID {
	return RecordID{table: tableID, values: append([]string(nil), values...)}
}

// Format is the RecordID of the record's current key values
func Format(rec Described) (RecordID, error) {
	fields := rec.TableFields()
	id := RecordID{table: rec.GetTableID()}
	for _, no := range KeyFieldNos(fields) {
		value, ok := rec.FieldValue(no)
		if !ok {
			return RecordID{}, fmt.Errorf("RecordID of table %d: key field %d has no value", id.table, no)
		}
		text, err := Canonical(fields.Fields[fields.IndexOfNo(no)].Kind, value)
		if err != nil {
			return RecordID{}, fmt.Errorf("RecordID of table %d, field %s: %w", id.table, fields.FieldName(no), err)
		}
		id.values = append(id.values, text)
	}
	if len(id.String()) > MaxLength {
		return RecordID{}, ErrTooLong
	}
	return id, nil
}

// FromValues is the RecordID of a table's key from field values by name (a record's old
// values, before a rename: OldValues)
func FromValues(tableID int, fields *tables.TableFields, values map[string]any) (RecordID, error) {
	id := RecordID{table: tableID}
	for _, no := range KeyFieldNos(fields) {
		meta := fields.Fields[fields.IndexOfNo(no)]
		value, ok := values[meta.Info.Name]
		if !ok {
			return RecordID{}, fmt.Errorf("RecordID of table %d: no value for key field %s", tableID, meta.Info.Name)
		}
		text, err := Canonical(meta.Kind, value)
		if err != nil {
			return RecordID{}, fmt.Errorf("RecordID of table %d, field %s: %w", tableID, meta.Info.Name, err)
		}
		id.values = append(id.values, text)
	}
	return id, nil
}

// KeyFieldNos are the numbers of the table's primary key fields in key order
func KeyFieldNos(fields *tables.TableFields) []int {
	var nos []int
	for _, f := range fields.Fields {
		if f.Info.PrimaryKey {
			nos = append(nos, f.Info.No)
		}
	}
	return nos
}

// Canonical is the one text form of a key value of the field's kind
func Canonical(kind tables.Kind, value any) (string, error) {
	switch kind {
	case tables.KindCode:
		switch v := value.(type) {
		case types.Code:
			return strings.ToUpper(strings.TrimSpace(string(v))), nil
		case string:
			return strings.ToUpper(strings.TrimSpace(v)), nil
		}
	case tables.KindText:
		switch v := value.(type) {
		case types.Text:
			return string(v), nil
		case string:
			return v, nil
		}
	case tables.KindInt, tables.KindOption:
		rv := reflect.ValueOf(value)
		switch rv.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return strconv.FormatInt(rv.Int(), 10), nil
		}
	case tables.KindDecimal:
		switch v := value.(type) {
		case types.Decimal:
			return v.String(), nil
		}
	case tables.KindDate:
		switch v := value.(type) {
		case types.Date:
			if v.IsClosing() {
				return "C" + v.Time.Format("2006-01-02"), nil
			}
			return v.StorageString(), nil
		}
	case tables.KindDateTime:
		switch v := value.(type) {
		case types.DateTime:
			if v.IsZero() {
				return "", nil
			}
			return v.UTC().Truncate(time.Second).Format(time.RFC3339), nil
		}
	case tables.KindBool:
		switch v := value.(type) {
		case bool:
			if v {
				return "1", nil
			}
			return "0", nil
		}
	default:
		return "", fmt.Errorf("a field of this type cannot be part of a RecordID")
	}
	return "", fmt.Errorf("value %v (%T) does not have the field's type", value, value)
}

// Parse reads a RecordID's text (String); a blank text is the blank RecordID
func Parse(text string) (RecordID, error) {
	if text == "" {
		return RecordID{}, nil
	}
	head, rest, found := strings.Cut(text, ":")
	if !found {
		return RecordID{}, fmt.Errorf("RecordID %q: no table number", text)
	}
	table, err := strconv.Atoi(head)
	if err != nil || table <= 0 || strconv.Itoa(table) != head {
		return RecordID{}, fmt.Errorf("RecordID %q: table number %q", text, head)
	}
	id := RecordID{table: table}
	for _, part := range strings.Split(rest, "|") {
		value, err := unescape(part)
		if err != nil {
			return RecordID{}, fmt.Errorf("RecordID %q: %w", text, err)
		}
		id.values = append(id.values, value)
	}
	return id, nil
}

// TableID is the table's number (0 for the blank RecordID)
func (id RecordID) TableID() int { return id.table }

// KeyValues are the key values in key order, as canonical texts
func (id RecordID) KeyValues() []string { return append([]string(nil), id.values...) }

// IsZero reports whether the RecordID is blank
func (id RecordID) IsZero() bool { return id.table == 0 }

// String is the canonical text ("" for the blank RecordID)
func (id RecordID) String() string {
	if id.IsZero() {
		return ""
	}
	var b strings.Builder
	b.WriteString(strconv.Itoa(id.table))
	b.WriteByte(':')
	for i, v := range id.values {
		if i > 0 {
			b.WriteByte('|')
		}
		b.WriteString(escape(v))
	}
	return b.String()
}

// Equal reports whether two RecordIDs name the same record
func (id RecordID) Equal(other RecordID) bool { return id.String() == other.String() }

func escape(value string) string {
	if !strings.ContainsAny(value, "%|:") {
		return value
	}
	r := strings.NewReplacer("%", "%25", "|", "%7C", ":", "%3A")
	return r.Replace(value)
}

func unescape(value string) (string, error) {
	if !strings.ContainsAny(value, "%:") {
		return value, nil
	}
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] != '%' {
			b.WriteByte(value[i])
			continue
		}
		if i+2 >= len(value) {
			return "", fmt.Errorf("an incomplete escape in %q", value)
		}
		switch strings.ToUpper(value[i+1 : i+3]) {
		case "25":
			b.WriteByte('%')
		case "7C":
			b.WriteByte('|')
		case "3A":
			b.WriteByte(':')
		default:
			return "", fmt.Errorf("an unknown escape %q in %q", value[i:i+3], value)
		}
		i += 2
	}
	// only the canonical escapes: "%7c" reads, but is not the text of any record
	if escape(b.String()) != value {
		return "", fmt.Errorf("%q is not in canonical form", value)
	}
	return b.String(), nil
}
