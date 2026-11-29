package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A field of type RecordID is stored as a text of recordIDLength with an index of its own, is
// registered in tables_gen.go (a rename updates it) and cannot be a key, FlowField or FlowFilter
func TestRecordIDField(t *testing.T) {
	dir := t.TempDir()
	yaml := `table:
  id: 50100
  name: "Attachment_Test"
  fields:
    - name: entry_no
      no: 1
      type: int
      primary_key: true
    - name: record_id
      no: 2
      type: RecordID
      required: true
`
	file := filepath.Join(dir, "attachment_test.yaml")
	if err := os.WriteFile(file, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	def, err := parseYAML(file)
	if err != nil {
		t.Fatal(err)
	}
	f := def.Table.Fields[1]
	if f.Type != "types.Text" || f.Length != recordIDLength || !f.RecordID || f.DBName != "record_id" {
		t.Fatalf("the RecordID field: %+v", f)
	}
	if len(def.Table.Keys) != 1 || def.Table.Keys[0].Fields[0] != "record_id" {
		t.Fatalf("no index on the RecordID field: %+v", def.Table.Keys)
	}
	// a second pass (or a key the YAML names already) adds no second index
	if err := prepareRecordIDFields(def); err != nil || len(def.Table.Keys) != 1 {
		t.Fatalf("prepared twice: %v %d keys", err, len(def.Table.Keys))
	}

	data := prepareTemplateData(def)
	out := filepath.Join(dir, "tables_gen.go")
	if err := generateFile(out, "tables", tablesTemplate, []TemplateData{data}); err != nil {
		t.Fatal(err)
	}
	code, _ := os.ReadFile(out)
	if !strings.Contains(string(code), `recordid.RegisterField(recordid.Field{Table: AttachmentTestTableName, Column: "record_id", Global: false})`) {
		t.Errorf("the RecordID field is not registered:\n%s", code)
	}
	if !strings.Contains(string(code), "case AttachmentTestTableID:") {
		t.Error("NewRecordByID misses the table")
	}
	if err := generateFile(filepath.Join(dir, "attachment_gen.go"), "gen", boilerplateTemplate, data); err != nil {
		t.Fatal(err)
	}
	gen, _ := os.ReadFile(filepath.Join(dir, "attachment_gen.go"))
	for _, want := range []string{"VARCHAR(500)", "recordid.RenameRecord(", "func (t *AttachmentTest) TableFields() *tables.TableFields"} {
		if !strings.Contains(string(gen), want) {
			t.Errorf("generated table code misses %q", want)
		}
	}

	for name, bad := range map[string]Field{
		"key":         {Name: "ref", Type: "RecordID", PrimaryKey: true},
		"flow field":  {Name: "ref", Type: "RecordID", FlowField: true},
		"flow filter": {Name: "ref", Type: "RecordID", FlowFilter: true},
		"length":      {Name: "ref", Type: "RecordID", Length: 100},
	} {
		d := &TableDef{}
		d.Table.Name = "X"
		d.Table.Fields = []Field{bad}
		if err := prepareRecordIDFields(d); err == nil || !strings.Contains(err.Error(), "ref") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
