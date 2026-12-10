package handlers

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/securitylog"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
)

// postExport posts an export and returns the status, the headers and the file
func postExport(t *testing.T, app *fiber.App, target, body string) (int, map[string]string, []byte) {
	t.Helper()
	req := httptest.NewRequest("POST", target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("POST %s: %v", target, err)
	}
	data, _ := io.ReadAll(resp.Body)
	headers := map[string]string{}
	for _, h := range []string{"Content-Type", "Content-Disposition", "X-Export-Rows"} {
		headers[h] = resp.Header.Get(h)
	}
	return resp.StatusCode, headers, data
}

func sheetXML(t *testing.T, data []byte) string {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("not a workbook: %v", err)
	}
	for _, f := range r.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			return string(b)
		}
	}
	t.Fatal("no sheet")
	return ""
}

const exportColumns = `"columns":[{"field":"no","caption":"No.","width":70},{"field":"name","caption":"Name","width":210},` +
	`{"field":"credit_limit_lcy","caption":"Credit Limit (LCY)","width":100},{"field":"blocked","caption":"Blocked"},` +
	`{"field":"application_method","caption":"Application Method"},{"field":"picture","caption":"Picture"}]`

// A list exports as the list shows it: the columns in the list's order with their captions, the
// filtered records, typed values (numbers, option captions, Yes/No); pictures are left out, and
// every export is a security event.
func TestExportRecords(t *testing.T) {
	events := captureSecurityEvents(t)
	app := newTablesTestApp(t)
	postJSON(t, app, "/api/tables/Customer/insert", `{"no":"C01","name":"=SUM(A1)","credit_limit_lcy":"1234.5","blocked":true,"application_method":1}`)
	postJSON(t, app, "/api/tables/Customer/insert", `{"no":"C02","name":"Bjørn; \"Fjord\" AS","credit_limit_lcy":"-7"}`)
	postJSON(t, app, "/api/tables/Customer/insert", `{"no":"C03","name":"Carl"}`)

	// Excel: the filtered list
	filters := url.QueryEscape(`[{"field":"no","expression":"C01|C02"}]`)
	status, headers, data := postExport(t, app, "/api/tables/Customer/export?page_id=22&sort_by=no&sort_order=desc&filters="+filters,
		`{"format":"xlsx","file_name":"Customer List","all":true,`+exportColumns+`}`)
	if status != 200 || !strings.Contains(headers["Content-Type"], "spreadsheetml") || headers["X-Export-Rows"] != "2" {
		t.Fatalf("export = %d %v %s", status, headers, data)
	}
	if !strings.Contains(headers["Content-Disposition"], "Customer List ") || !strings.Contains(headers["Content-Disposition"], ".xlsx") {
		t.Errorf("file name: %s", headers["Content-Disposition"])
	}
	sheet := sheetXML(t, data)
	for _, want := range []string{
		`<c r="A1" t="inlineStr" s="1"><is><t xml:space="preserve">No.</t>`,
		`<c r="C1" t="inlineStr" s="1"><is><t xml:space="preserve">Credit Limit (LCY)</t>`,
		`<c r="A2" t="inlineStr"><is><t xml:space="preserve">C02</t>`, // sorted descending
		`Bjørn; &quot;Fjord&quot; AS`,
		`<c r="C2" s="4"><v>-7</v>`,
		`<c r="D2" t="inlineStr"><is><t xml:space="preserve">No</t>`,
		`<c r="B3" t="inlineStr"><is><t xml:space="preserve">=SUM(A1)</t>`, // a text, not a formula
		`<c r="C3" s="4"><v>1234.5</v>`,
		`<c r="D3" t="inlineStr"><is><t xml:space="preserve">Yes</t>`,
		`<autoFilter ref="A1:E3"/>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet lacks %s", want)
		}
	}
	if strings.Contains(sheet, "Picture") || strings.Contains(sheet, "Carl") || strings.Contains(sheet, `r="F`) {
		t.Errorf("the picture column or an unfiltered record exported: %s", sheet)
	}
	// the option's caption (Application Method 1)
	if !strings.Contains(sheet, `<c r="E3" t="inlineStr"><is><t xml:space="preserve">Apply to Oldest</t>`) {
		t.Errorf("option caption missing: %s", sheet)
	}

	// CSV of the selected records: BOM, ",", quoting, the formula guard
	status, headers, data = postExport(t, app, "/api/tables/Customer/export", `{"format":"csv","keys":["C01","C02"],`+exportColumns+`}`)
	if status != 200 || !strings.HasPrefix(headers["Content-Type"], "text/csv") {
		t.Fatalf("csv = %d %s", status, data)
	}
	want := "\ufeffNo.,Name,Credit Limit (LCY),Blocked,Application Method\r\n" +
		"C01,'=SUM(A1),1234.5,Yes,Apply to Oldest\r\n" +
		"C02,\"Bjørn; \"\"Fjord\"\" AS\",-7,No,Manual\r\n"
	if string(data) != want {
		t.Errorf("csv =\n%q\nwant\n%q", data, want)
	}

	// Refused: an unknown field, a bad format, a key that does not exist, too many records
	if status, _, _ := postExport(t, app, "/api/tables/Customer/export", `{"format":"xlsx","all":true,"columns":[{"field":"nope"}]}`); status != 400 {
		t.Errorf("unknown field = %d", status)
	}
	if status, _, _ := postExport(t, app, "/api/tables/Customer/export", `{"format":"pdf","all":true,`+exportColumns+`}`); status != 400 {
		t.Errorf("bad format = %d", status)
	}
	if status, _, _ := postExport(t, app, "/api/tables/Customer/export", `{"format":"csv","keys":["NONE"],`+exportColumns+`}`); status != 404 {
		t.Errorf("missing key = %d", status)
	}
	old := maxExportRows
	maxExportRows = 2
	t.Cleanup(func() { maxExportRows = old })
	status, _, data = postExport(t, app, "/api/tables/Customer/export", `{"format":"csv","all":true,`+exportColumns+`}`)
	if status != 400 || !strings.Contains(string(data), "3 records") {
		t.Errorf("too many = %d %s", status, data)
	}

	exported := 0
	for _, e := range events() {
		if e.Kind == securitylog.DataExported {
			exported++
			if !strings.Contains(e.Details, "table=Customer") || !strings.Contains(e.Details, "rows=") {
				t.Errorf("event details: %s", e.Details)
			}
		}
	}
	if exported != 2 {
		t.Errorf("%d Data Exported events, want 2 (refused exports are not logged)", exported)
	}
}

// Batches: a list longer than one batch is exported whole and in order.
func TestExportInBatches(t *testing.T) {
	old := exportBatch
	exportBatch = 2
	t.Cleanup(func() { exportBatch = old })
	app := newTablesTestApp(t)
	for _, no := range []string{"C1", "C2", "C3", "C4", "C5"} {
		postJSON(t, app, "/api/tables/Customer/insert", `{"no":"`+no+`","name":"x"}`)
	}
	status, _, data := postExport(t, app, "/api/tables/Customer/export", `{"format":"csv","all":true,"columns":[{"field":"no","caption":"No."}]}`)
	if status != 200 || string(data) != "\ufeffNo.\r\nC1\r\nC2\r\nC3\r\nC4\r\nC5\r\n" {
		t.Errorf("export = %d %q", status, data)
	}
}

// CSV in a language with a decimal comma: ";" between the values, the comma in numbers, the
// captions and Yes/No in the language
func TestExportCSVDecimalComma(t *testing.T) {
	app := newTablesTestAppAs(t, &session.Session{IsSuper: true, HasRoles: true, Company: "TEST", Language: "nb-NO"})
	postJSON(t, app, "/api/tables/Customer/insert", `{"no":"C01","name":"Åse","credit_limit_lcy":"1234.5","blocked":true}`)
	status, _, data := postExport(t, app, "/api/tables/Customer/export", `{"format":"csv","all":true,"columns":[{"field":"no","caption":"Nr."},{"field":"credit_limit_lcy","caption":"Kredittgrense"},{"field":"blocked","caption":"Sperret"}]}`)
	if status != 200 || string(data) != "\ufeffNr.;Kredittgrense;Sperret\r\nC01;1234,5;Ja\r\n" {
		t.Errorf("csv = %d %q", status, data)
	}
}
