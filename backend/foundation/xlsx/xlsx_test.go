package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
	"time"
)

func parts(t *testing.T, data []byte) map[string]string {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		// every part is well-formed XML
		dec := xml.NewDecoder(bytes.NewReader(b))
		for {
			_, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%s: %v", f.Name, err)
			}
		}
		out[f.Name] = string(b)
	}
	return out
}

func TestWorkbook(t *testing.T) {
	var buf bytes.Buffer
	w, err := NewWriter(&buf, "Customer: List / Ledger [2026]", []Column{{Width: 10}, {Width: 30}, {}, {}, {}}, "dd.mm.yyyy")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Heading([]string{"No.", "Name", "Balance", "Date", "Changed"}); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	rows := [][]Cell{
		{{Kind: Text, Text: "C00010"}, {Kind: Text, Text: "Fjord & <Sons> \x01ÆØÅ"}, {Kind: Number, Text: "-1234.5", Format: NumberFormat("2:2")}, {Kind: Date, Time: day}, {Kind: DateTime, Time: day.Add(13*time.Hour + 30*time.Minute)}},
		{{Kind: Text, Text: "=cmd|' /C calc'!A0"}, {Kind: Empty}, {Kind: Number, Text: "7", Format: NumberFormat("")}, {Kind: Date}, {Kind: Number, Text: "not a number"}},
	}
	for _, r := range rows {
		if err := w.Row(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	p := parts(t, buf.Bytes())
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml", "xl/worksheets/sheet1.xml"} {
		if _, ok := p[name]; !ok {
			t.Errorf("part %s missing", name)
		}
	}
	sheet := p["xl/worksheets/sheet1.xml"]
	for _, want := range []string{
		`state="frozen"`,
		`<c r="A1" t="inlineStr" s="1"><is><t xml:space="preserve">No.</t>`,
		`Fjord &amp; &lt;Sons&gt; ÆØÅ`,
		`<c r="C2" s="4"><v>-1234.5</v>`,
		`<c r="D2" s="2"><v>46366</v>`,                                               // 2026-12-10
		`<c r="E2" s="3"><v>46366.56250000</v>`,                                      // 13:30
		`<c r="A3" t="inlineStr"><is><t xml:space="preserve">=cmd|' /C calc'!A0</t>`, // a text, never a formula
		`<c r="C3" s="5"><v>7</v>`,
		`<c r="E3" t="inlineStr"><is><t xml:space="preserve">not a number</t>`,
		`<autoFilter ref="A1:E3"/>`,
		`<col min="2" max="2" width="30.00" customWidth="1"/>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet lacks %s", want)
		}
	}
	if strings.Contains(sheet, "<f>") || strings.Contains(sheet, `r="B3"`) || strings.Contains(sheet, `r="D3"`) {
		t.Error("a formula or an empty cell written")
	}
	if !strings.Contains(p["xl/workbook.xml"], `<sheet name="Customer  List   Ledger  2026" sheetId="1"`) {
		t.Errorf("sheet name: %s", p["xl/workbook.xml"])
	}
	styles := p["xl/styles.xml"]
	for _, want := range []string{`numFmtId="164" formatCode="dd.mm.yyyy"`, `numFmtId="165" formatCode="dd.mm.yyyy hh:mm"`, `numFmtId="166" formatCode="#,##0.00"`, `numFmtId="167" formatCode="#,##0.#####"`, `<cellXfs count="6">`} {
		if !strings.Contains(styles, want) {
			t.Errorf("styles lack %s", want)
		}
	}
}

func TestHelpers(t *testing.T) {
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 701: "ZZ", 702: "AAA"} {
		if got := ColumnName(i); got != want {
			t.Errorf("ColumnName(%d) = %s, want %s", i, got, want)
		}
	}
	for places, want := range map[string]string{"": "#,##0.#####", "2:2": "#,##0.00", "0:0": "#,##0", "2:5": "#,##0.00###"} {
		if got := NumberFormat(places); got != want {
			t.Errorf("NumberFormat(%q) = %s, want %s", places, got, want)
		}
	}
	for layout, want := range map[string]string{"02.01.2006": "dd.mm.yyyy", "01/02/2006": "mm/dd/yyyy", "02.01.06": "dd.mm.yy", "2006-01-02": "yyyy-mm-dd"} {
		if got := DateFormat(layout); got != want {
			t.Errorf("DateFormat(%q) = %s, want %s", layout, got, want)
		}
	}
	if got := SheetName(strings.Repeat("x", 40)); len(got) != 31 {
		t.Errorf("SheetName long: %q", got)
	}
	if got := SheetName("  "); got != "Sheet1" {
		t.Errorf("SheetName blank: %q", got)
	}
}

// A large sheet streams: 100,000 rows of five columns
func TestLargeSheet(t *testing.T) {
	var buf bytes.Buffer
	w, _ := NewWriter(&buf, "Big", make([]Column, 5), "")
	_ = w.Heading([]string{"a", "b", "c", "d", "e"})
	cells := []Cell{{Kind: Text, Text: "ITEM-1000"}, {Kind: Text, Text: "Description text"}, {Kind: Number, Text: "12.5", Format: "#,##0.00"}, {Kind: Date, Time: time.Now()}, {Kind: Number, Text: "3"}}
	for i := 0; i < 100000; i++ {
		if err := w.Row(cells); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if buf.Len() > 10<<20 {
		t.Errorf("100,000 rows took %d bytes", buf.Len())
	}
}
