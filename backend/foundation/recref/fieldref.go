package recref

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
)

// FieldClass is a field's class: stored (Normal), calculated (FlowField) or a filter the
// FlowFields apply (FlowFilter)
type FieldClass int

const (
	Normal FieldClass = iota
	FlowField
	FlowFilter
)

func (c FieldClass) String() string {
	switch c {
	case FlowField:
		return "FlowField"
	case FlowFilter:
		return "FlowFilter"
	}
	return "Normal"
}

// FieldRef is a field of a RecordRef's record, by number
type FieldRef struct {
	ref        *RecordRef
	no         int
	meta       *tables.FieldMeta // nil for a FlowFilter field
	flowFilter tables.FieldInfo  // a FlowFilter field's number and name
}

// Number is the field's number
func (f *FieldRef) Number() int { return f.no }

// Name is the field's name
func (f *FieldRef) Name() string {
	if f.meta == nil {
		return f.flowFilter.Name
	}
	return f.meta.Info.Name
}

// Caption is the field's caption in the language (default en-US)
func (f *FieldRef) Caption(language ...string) string {
	return f.ref.rec.FieldCaption(f.Name(), language...)
}

// Type is the field's type (a FlowFilter field: the type of the values it filters is not
// kept — Text)
func (f *FieldRef) Type() tables.FieldType {
	if f.meta == nil {
		return tables.FieldTypeText
	}
	return f.meta.Info.Type
}

// Length is the most characters a Code or Text field holds (0 for other types)
func (f *FieldRef) Length() int {
	if f.meta == nil {
		return 0
	}
	return f.meta.Info.Length
}

// Class is Normal, FlowField or FlowFilter
func (f *FieldRef) Class() FieldClass {
	switch {
	case f.meta == nil:
		return FlowFilter
	case f.meta.Info.FlowField:
		return FlowField
	}
	return Normal
}

// IsKey reports whether the field is part of the primary key
func (f *FieldRef) IsKey() bool { return f.meta != nil && f.meta.Info.PrimaryKey }

// OptionMembers are an option field's values in order (nil for other fields)
func (f *FieldRef) OptionMembers() []string {
	if f.meta == nil || f.meta.Kind != tables.KindOption {
		return nil
	}
	return append([]string(nil), f.meta.Options...)
}

// Relation is the number of the table the field relates to (a conditional relation: the
// table of the record's current type), 0 without one
func (f *FieldRef) Relation() int {
	relations := f.ref.rec.GetTableRelationFields()
	info, ok := relations[f.Name()]
	if !ok {
		return 0
	}
	info, ok = info.For(f.ref.rec.ToMap())
	if !ok || info.Table == "" {
		return 0
	}
	mu.RLock()
	byName := idByName
	mu.RUnlock()
	if byName == nil {
		return 0
	}
	id, _ := byName(info.Table)
	return id
}

// Value is the field's value (VALUE): a stored field's of its type, a FlowField's as the last
// CalcField left it, a FlowFilter's expression
func (f *FieldRef) Value() any {
	switch f.Class() {
	case FlowFilter:
		for _, ff := range f.ref.rec.FlowFilterExpressions() {
			if ff.Field == f.Name() {
				return ff.Expression
			}
		}
		return ""
	case FlowField:
		// the record's map holds a decimal FlowField as text
		v := f.ref.rec.ToMap()[f.Name()]
		text, isText := v.(string)
		if isText && f.meta.Kind == tables.KindDecimal {
			d, err := types.NewDecimalFromString(text)
			if err == nil {
				return d
			}
		}
		return v
	}
	v, _ := f.ref.rec.FieldValue(f.no)
	return v
}

// SetValue sets the field without validating it (VALUE := …). The value has the field's type,
// or a plain Go value that is one: a string for a Code, Text or Date (ISO) field or a decimal
// ("12.50"), an int for an Integer or Option field. Anything else is an error, nothing is set.
// A FlowFilter field takes its filter expression; a FlowField cannot be set.
func (f *FieldRef) SetValue(value any) error {
	switch f.Class() {
	case FlowField:
		return fmt.Errorf("field %s is a FlowField: it cannot be set", f.Name())
	case FlowFilter:
		expr, ok := value.(string)
		if !ok {
			return fmt.Errorf("FlowFilter field %s takes a filter expression, not %T", f.Name(), value)
		}
		return f.ref.rec.SetFlowFilter(f.Name(), expr)
	}
	v, err := f.convert(value)
	if err != nil {
		return err
	}
	if !f.ref.rec.SetFieldValue(f.no, v) {
		return f.typeError(value)
	}
	return nil
}

// Validate sets the field and runs its checks and OnValidate trigger (VALIDATE)
func (f *FieldRef) Validate(value any) error {
	if f.Class() != Normal {
		return fmt.Errorf("field %s is a %s: it cannot be validated", f.Name(), f.Class())
	}
	v, err := f.convert(value)
	if err != nil {
		return err
	}
	return f.ref.rec.ValidateField(f.Name(), v)
}

// CalcField calculates a FlowField (CALCFIELD)
func (f *FieldRef) CalcField() error {
	if f.Class() != FlowField {
		return fmt.Errorf("field %s is not a FlowField", f.Name())
	}
	f.ref.rec.CalcFields(f.Name())
	return nil
}

// SetFilter filters the record on the field (SETFILTER); on a FlowFilter field it sets the
// filter the FlowFields apply
func (f *FieldRef) SetFilter(expression string) error {
	if f.Class() == FlowFilter {
		return f.ref.rec.SetFlowFilter(f.Name(), expression)
	}
	f.ref.rec.SetFilter(f.Name(), expression)
	return nil
}

// SetRange filters the record on a value (one argument) or a range (two); without values the
// field's filter is removed (SETRANGE)
func (f *FieldRef) SetRange(values ...any) error {
	if len(values) > 2 {
		return fmt.Errorf("SetRange on %s takes at most two values", f.Name())
	}
	if f.Class() == FlowFilter {
		return fmt.Errorf("FlowFilter field %s takes SetFilter", f.Name())
	}
	converted := make([]interface{}, len(values))
	for i, v := range values {
		c, err := f.convert(v)
		if err != nil {
			return err
		}
		converted[i] = c
	}
	f.ref.rec.SetRange(f.Name(), converted...)
	return nil
}

func (f *FieldRef) typeError(value any) error {
	return fmt.Errorf("field %s (%s) cannot take %v (%T)", f.Name(), f.Type(), value, value)
}

// convert turns a plain Go value into the field's type (a value of the type stays as it is)
func (f *FieldRef) convert(value any) (any, error) {
	if f.meta == nil {
		return value, nil
	}
	switch f.meta.Kind {
	case tables.KindCode:
		switch v := value.(type) {
		case types.Code:
			return v, nil
		case string:
			return types.NewCode(v), nil
		}
	case tables.KindText:
		switch v := value.(type) {
		case types.Text:
			return v, nil
		case string:
			return types.NewText(v), nil
		}
	case tables.KindDecimal:
		switch v := value.(type) {
		case types.Decimal:
			return v, nil
		case int:
			return types.NewDecimalFromInt(int64(v)), nil
		case string:
			d, err := types.NewDecimalFromString(v)
			if err != nil {
				return nil, f.typeError(value)
			}
			return d, nil
		}
	case tables.KindDate:
		switch v := value.(type) {
		case types.Date:
			return v, nil
		case string:
			d, err := types.NewDateFromString(v)
			if err != nil {
				return nil, f.typeError(value)
			}
			return d, nil
		}
	case tables.KindDateTime:
		switch v := value.(type) {
		case types.DateTime:
			return v, nil
		case time.Time:
			return types.NewDateTimeFromTime(v), nil
		}
	case tables.KindBool:
		if v, ok := value.(bool); ok {
			return v, nil
		}
	case tables.KindInt:
		if v, ok := value.(int); ok {
			return v, nil
		}
	case tables.KindOption:
		rv := reflect.ValueOf(value)
		switch rv.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			n := int(rv.Int())
			if n < 0 || n >= len(f.meta.Options) {
				return nil, fmt.Errorf("field %s has no option %d", f.Name(), n)
			}
			return value, nil
		case reflect.String:
			for i, o := range f.meta.Options {
				if strings.EqualFold(o, rv.String()) {
					return i, nil
				}
			}
			return nil, fmt.Errorf("field %s has no option %q", f.Name(), rv.String())
		}
	case tables.KindBlob:
		if v, ok := value.([]byte); ok {
			return v, nil
		}
	}
	return nil, f.typeError(value)
}

// parseKeyValue reads a key value's canonical text (a RecordID) as the field's type
func parseKeyValue(kind tables.Kind, text string) (any, error) {
	switch kind {
	case tables.KindCode:
		return types.NewCode(text), nil
	case tables.KindText:
		return types.NewText(text), nil
	case tables.KindInt, tables.KindOption:
		return strconv.Atoi(text)
	case tables.KindDecimal:
		return types.NewDecimalFromString(text)
	case tables.KindDate:
		return types.NewDateFromString(text)
	case tables.KindDateTime:
		t, err := time.Parse(time.RFC3339, text)
		if err != nil {
			return nil, err
		}
		return types.NewDateTimeFromTime(t), nil
	case tables.KindBool:
		switch text {
		case "1":
			return true, nil
		case "0":
			return false, nil
		}
	}
	return nil, fmt.Errorf("key value %q cannot be read", text)
}
