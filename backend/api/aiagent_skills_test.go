package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hansjlachmann/goeasyerp/backend/api/aiagent"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/apps"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/llm"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// stepModel is a fake model that works like the real one: each turn is a step that reads the
// results of the previous turn's tool calls and decides the next calls
type stepModel struct {
	t     *testing.T
	mu    sync.Mutex
	steps []func(results []map[string]any) llm.Response
	turn  int
}

func (m *stepModel) Turn(_ context.Context, request llm.Request) (llm.Response, llm.Usage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var results []map[string]any
	last := request.Messages[len(request.Messages)-1]
	for _, block := range last.Content {
		if block.Type != llm.BlockToolResult {
			continue
		}
		if block.IsError {
			m.t.Errorf("turn %d: a call was refused: %s", m.turn, block.Text)
		}
		var result map[string]any
		_ = json.Unmarshal([]byte(block.Text), &result)
		results = append(results, result)
	}
	usage := llm.Usage{InputTokens: 2000, OutputTokens: 200}
	if m.turn >= len(m.steps) {
		m.t.Errorf("the run asked for turn %d; the script has %d", m.turn+1, len(m.steps))
		return llm.Response{StopReason: llm.StopEndTurn, Content: []llm.Block{llm.Text("out of script")}}, usage, nil
	}
	step := m.steps[m.turn]
	m.turn++
	return step(results), usage, nil
}

// call: a tool call of the scripted model, its input as Go values
func call(name string, input map[string]any) []string {
	data, _ := json.Marshal(input)
	return []string{name, string(data)}
}

// calls: one turn's tool calls
func calls(list ...[]string) llm.Response {
	var flat []string
	for _, c := range list {
		flat = append(flat, c...)
	}
	return toolTurn(flat...)
}

func filter(field, expression string) map[string]any {
	return map[string]any{"field": field, "expression": expression}
}

// records: a list result's records
func records(t *testing.T, result map[string]any) []map[string]any {
	t.Helper()
	list, _ := result["records"].([]any)
	var out []map[string]any
	for _, item := range list {
		record, _ := item.(map[string]any)
		out = append(out, record)
	}
	return out
}

// agentDemoServer: the agent server on a SMALL demo company, the agent working with one built-in
// skill; its role may read the skill's read tables, insert and modify its write tables and
// attachments, and run its routines
func agentDemoServer(t *testing.T, model llm.Provider, skillCode string) (*sql.DB, *aiagent.Engine, *gtables.AIAgent) {
	t.Helper()
	_, db, engine, agent := agentTestServer(t, &scriptedModel{})
	old := tables.NewAIProvider
	tables.NewAIProvider = func(*gtables.AIProvider) (llm.Provider, error) { return model, nil }
	t.Cleanup(func() { tables.NewAIProvider = old })
	_, _, err := codeunits.CreateDemoDataIfEmpty(db, agentTestCompany, database.DBTypeSQLite, "SMALL")
	if err != nil {
		t.Fatal(err)
	}
	err = apps.SyncObjects(db, database.DBTypeSQLite) // the Object table, as at the server's start
	if err != nil {
		t.Fatal(err)
	}
	err = tables.EnsureBuiltInAISkills(db, database.DBTypeSQLite)
	if err != nil {
		t.Fatal(err)
	}
	global := ftables.DBSource(db, "", database.DBTypeSQLite)
	agentSkill := gtables.NewAIAgentSkill(global)
	agentSkill.SetRange("agent_user_id", agent.User_id)
	agentSkill.DeleteAll()
	agentSkill = gtables.NewAIAgentSkill(global)
	agentSkill.Agent_user_id = agent.User_id
	agentSkill.Skill_code = types.NewCode(skillCode)
	agentSkill.Sequence = 10
	if !agentSkill.Insert(false) {
		t.Fatal(agentSkill.TriggerError())
	}
	skill := gtables.NewAISkill(global)
	if !skill.Get(types.NewCode(skillCode)) {
		t.Fatalf("no built-in skill %s", skillCode)
	}
	permissions := gtables.NewPermission(global)
	permissions.SetRange("role_id", "AI-TEST")
	permissions.DeleteAll()
	rights := map[string]bool{"Document_Attachment": true} // table → may write
	for _, table := range strings.Split(skill.Read_tables.String(), ";") {
		name := strings.TrimSpace(table)
		if _, ok := rights[name]; !ok {
			rights[name] = false
		}
	}
	for _, table := range strings.Split(skill.Write_tables.String(), ";") {
		rights[strings.TrimSpace(table)] = true
	}
	for table, write := range rights {
		permission := gtables.NewPermission(global)
		permission.Role_id = "AI-TEST"
		permission.Table_name = types.Code(table)
		permission.Can_read = true
		permission.Can_insert = write
		permission.Can_modify = write
		if !permission.Insert(false) {
			t.Fatalf("permission %s: %v", table, permission.TriggerError())
		}
	}
	for _, routine := range strings.Split(skill.Routines.String(), ";") {
		kind, number, found := strings.Cut(strings.TrimSpace(routine), ":")
		if !found {
			continue
		}
		permission := gtables.NewPermission(global)
		permission.Role_id = "AI-TEST"
		permission.Table_name = types.Code(strings.ToUpper(kind) + " " + number)
		permission.Can_execute = true
		if !permission.Insert(false) {
			t.Fatal(permission.TriggerError())
		}
	}
	return db, engine, agent
}

// The sales order skill on the worked example: the customer found by the sender's address, the
// order made with the customer's PO number and delivery date, an item by its number and one by
// its description (two match: the one the customer bought before), the total checked, the
// e-mail attached; the run is Done
func TestAIAgentSkillSalesOrder(t *testing.T) {
	model := &stepModel{t: t}
	db, engine, agent := agentDemoServer(t, model, "SALES-ORDER")
	src := ftables.DBSource(db, agentTestCompany, database.DBTypeSQLite)
	customer := gtables.NewCustomer(src)
	if !customer.Get("C00010") || customer.E_mail == "" {
		t.Fatal("demo customer C00010 has no e-mail")
	}
	sender := customer.E_mail.String()

	var customerNo, orderKey, orderNo, paperNo string
	model.steps = []func([]map[string]any) llm.Response{
		func([]map[string]any) llm.Response {
			return calls(call("list", map[string]any{"table": "Customer", "filters": []any{filter("e_mail", sender)}, "fields": []string{"no", "name", "blocked"}}))
		},
		func(results []map[string]any) llm.Response {
			found := records(t, results[0])
			if len(found) != 1 {
				t.Fatalf("customers by e-mail: %v", results[0])
			}
			customerNo = found[0]["no"].(string)
			return calls(call("list", map[string]any{"table": "Sales_Header", "filters": []any{filter("document_type", "1"),
				filter("sell_to_customer_no", customerNo), filter("external_document_no", "4711")}}))
		},
		func(results []map[string]any) llm.Response {
			if len(records(t, results[0])) != 0 {
				t.Fatalf("a duplicate was found: %v", results[0])
			}
			return calls(call("insert", map[string]any{"table": "Sales_Header", "values": map[string]any{"document_type": 1, "sell_to_customer_no": customerNo}}))
		},
		func(results []map[string]any) llm.Response {
			orderKey = results[0]["key"].(string)
			orderNo = results[0]["record"].(map[string]any)["no"].(string)
			return calls(call("modify", map[string]any{"table": "Sales_Header", "key": orderKey,
				"values": map[string]any{"external_document_no": "4711", "shipment_date": "2026-12-15", "your_reference": "Kari"}}),
				call("card", map[string]any{"table": "Item", "key": "1000", "fields": []string{"no", "description", "blocked"}}))
		},
		func(results []map[string]any) llm.Response {
			return calls(call("insert", map[string]any{"table": "Sales_Line", "values": map[string]any{"document_type": 1, "document_no": orderNo,
				"line_no": 10000, "type": 2, "no": "1000", "quantity": 10}}),
				call("list", map[string]any{"table": "Item", "search": "copy paper", "search_fields": []string{"description", "search_description"}, "fields": []string{"no", "description"}}))
		},
		func(results []map[string]any) llm.Response {
			found := records(t, results[1])
			if len(found) < 2 {
				t.Fatalf("copy paper: %v", results[1])
			}
			var numbers []string
			for _, item := range found {
				numbers = append(numbers, item["no"].(string))
			}
			return calls(call("list", map[string]any{"table": "Sales_Invoice_Line", "filters": []any{filter("sell_to_customer_no", customerNo),
				filter("no", strings.Join(numbers, "|"))}, "fields": []string{"no"}, "limit": 50}))
		},
		func(results []map[string]any) llm.Response {
			bought := records(t, results[0])
			paperNo = "1000"
			if len(bought) > 0 {
				paperNo = bought[0]["no"].(string)
			}
			return calls(call("insert", map[string]any{"table": "Sales_Line", "values": map[string]any{"document_type": 1, "document_no": orderNo,
				"line_no": 20000, "type": 2, "no": paperNo, "quantity": 5}}))
		},
		func([]map[string]any) llm.Response {
			return calls(call("card", map[string]any{"table": "Sales_Header", "key": orderKey, "fields": []string{"amount", "amount_including_tax"}}),
				call("attach_source", map[string]any{"table": "Sales_Header", "key": orderKey, "which": "email"}))
		},
		func(results []map[string]any) llm.Response {
			amount := fmt.Sprint(results[0]["amount"])
			return calls(call("finish", map[string]any{"status": "done", "summary": "Sales order " + orderNo + " for " + customerNo + ", amount " + amount + ".", "points_to_review": []string{}}))
		},
	}
	email := "From: Kari <" + sender + ">\r\nTo: orders@example.com\r\nSubject: Order 4711\r\nMessage-ID: <po4711@example.com>\r\n" +
		"Date: Mon, 07 Dec 2026 09:00:00 +0100\r\n\r\nHello,\r\nplease send 10 x item 1000 and 5 packs of copy paper.\r\nOur PO 4711, delivery 15 December.\r\nKari\r\n"
	input, err := aiagent.EmailInput([]byte(email), "")
	if err != nil {
		t.Fatal(err)
	}
	entryNo, err := engine.Process(agent, input)
	if err != nil {
		t.Fatal(err)
	}
	run := agentRun(t, db, entryNo)
	if run.Status != gtables.AIAgentRun_Status.Done {
		t.Fatalf("status %v: %s %s", run.Status, run.Points_to_review, run.Error_text)
	}
	salesHeader := gtables.NewSalesHeader(src)
	if !salesHeader.GetByPK(gtables.SalesHeader_Document_type.Order, types.NewCode(orderNo)) {
		t.Fatalf("order %s not made", orderNo)
	}
	if salesHeader.Sell_to_customer_no != "C00010" || salesHeader.External_document_no != "4711" ||
		salesHeader.Shipment_date.String() != "2026-12-15" || salesHeader.Your_reference != "Kari" {
		t.Errorf("header: customer %s, PO %s, shipment %s, reference %s", salesHeader.Sell_to_customer_no,
			salesHeader.External_document_no, salesHeader.Shipment_date, salesHeader.Your_reference)
	}
	salesLine := gtables.NewSalesLine(src)
	salesLine.SetRange("document_type", gtables.SalesHeader_Document_type.Order)
	salesLine.SetRange("document_no", types.NewCode(orderNo))
	var lines []string
	for found := salesLine.FindSet(); found; found = salesLine.Next() {
		lines = append(lines, fmt.Sprintf("%s×%s@%s", salesLine.No, salesLine.Quantity, salesLine.Unit_price))
		if !salesLine.Unit_price.IsPositive() {
			t.Errorf("line %s has no price from GoEasyERP", salesLine.No)
		}
	}
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "1000×10") || !strings.HasPrefix(lines[1], paperNo+"×5") {
		t.Errorf("lines %v", lines)
	}
	attachment := gtables.NewDocumentAttachment(src)
	attachment.SetRange("record_id", run.First_record)
	if attachment.Count() != 1 || !strings.HasPrefix(run.First_record.String(), "36:") {
		t.Errorf("%d attachments on %s, want the e-mail on the order", attachment.Count(), run.First_record)
	}
}

// The purchase invoice skill on the worked example: the vendor found by the VAT registration
// no. on the invoice, the duplicate check, the invoice made with the vendor's invoice no. and
// date, the open receipt taken with routine 74 (a page to pick from: answered with a receipt
// line), the lines and totals checked, the PDF and the e-mail attached; the run is Done
func TestAIAgentSkillPurchaseInvoice(t *testing.T) {
	model := &stepModel{t: t}
	db, engine, agent := agentDemoServer(t, model, "PURCH-INVOICE")
	src := ftables.DBSource(db, agentTestCompany, database.DBTypeSQLite)
	receiptLine := gtables.NewPurchRcptLine(src)
	receiptLine.SetFilter("qty_rcd_not_invoiced", "<>0")
	receiptLine.SetRange("drop_shipment", false)
	if !receiptLine.FindFirst() {
		t.Fatal("the demo has no open receipt")
	}
	vendor := gtables.NewVendor(src)
	if !vendor.Get(receiptLine.Pay_to_vendor_no) || vendor.Vat_registration_no == "" || vendor.E_mail == "" {
		t.Fatalf("demo vendor %s has no VAT registration no. or e-mail", receiptLine.Pay_to_vendor_no)
	}
	receiptNo := receiptLine.Document_no.String()
	receiptLineKey := fmt.Sprintf("%s,%d", receiptLine.Document_no, receiptLine.Line_no)
	invoiceDate := time.Now().Format("2006-01-02")

	var vendorNo, invoiceKey, invoiceNo string
	model.steps = []func([]map[string]any) llm.Response{
		func([]map[string]any) llm.Response {
			return calls(call("list", map[string]any{"table": "Vendor", "filters": []any{filter("vat_registration_no", vendor.Vat_registration_no.String())},
				"fields": []string{"no", "name", "blocked", "currency_code"}}))
		},
		func(results []map[string]any) llm.Response {
			found := records(t, results[0])
			if len(found) != 1 {
				t.Fatalf("vendors by VAT no.: %v", results[0])
			}
			vendorNo = found[0]["no"].(string)
			return calls(call("list", map[string]any{"table": "Purch_Inv_Header", "filters": []any{filter("buy_from_vendor_no", vendorNo), filter("vendor_invoice_no", "INV-7781")}}),
				call("list", map[string]any{"table": "Purchase_Header", "filters": []any{filter("document_type", "2"), filter("buy_from_vendor_no", vendorNo), filter("vendor_invoice_no", "INV-7781")}}))
		},
		func(results []map[string]any) llm.Response {
			if len(records(t, results[0]))+len(records(t, results[1])) != 0 {
				t.Fatalf("a duplicate was found: %v", results)
			}
			return calls(call("insert", map[string]any{"table": "Purchase_Header", "values": map[string]any{"document_type": 2, "buy_from_vendor_no": vendorNo}}))
		},
		func(results []map[string]any) llm.Response {
			invoiceKey = results[0]["key"].(string)
			invoiceNo = results[0]["record"].(map[string]any)["no"].(string)
			return calls(call("modify", map[string]any{"table": "Purchase_Header", "key": invoiceKey,
				"values": map[string]any{"vendor_invoice_no": "INV-7781", "document_date": invoiceDate, "posting_date": invoiceDate}}),
				call("list", map[string]any{"table": "Purch_Rcpt_Line", "filters": []any{filter("pay_to_vendor_no", vendorNo), filter("qty_rcd_not_invoiced", "<>0")},
					"fields": []string{"document_no", "line_no", "no", "quantity", "qty_rcd_not_invoiced"}}))
		},
		func(results []map[string]any) llm.Response {
			if len(records(t, results[1])) == 0 {
				t.Fatalf("open receipt lines: %v", results[1])
			}
			return calls(call("run", map[string]any{"object": "codeunit:74", "record": map[string]any{"document_type": 2, "no": invoiceNo}}))
		},
		func(results []map[string]any) llm.Response {
			waiting, ok := results[0]["waiting"].(map[string]any)
			if !ok || waiting["event"] != "run_page" {
				t.Fatalf("routine 74: %v", results[0])
			}
			return calls(call("answer", map[string]any{"job_id": waiting["job_id"], "confirm_id": waiting["confirm_id"],
				"values": map[string]string{"action": "LookupOK", "key": receiptLineKey}}))
		},
		func(results []map[string]any) llm.Response {
			if results[0]["done"] == nil {
				t.Fatalf("routine 74 did not finish: %v", results[0])
			}
			return calls(call("list", map[string]any{"table": "Purchase_Line", "filters": []any{filter("document_type", "2"), filter("document_no", invoiceNo)},
				"fields": []string{"line_no", "type", "no", "quantity", "direct_unit_cost", "receipt_no"}}),
				call("card", map[string]any{"table": "Purchase_Header", "key": invoiceKey, "fields": []string{"amount", "amount_including_tax"}}))
		},
		func([]map[string]any) llm.Response {
			return calls(call("attach_source", map[string]any{"table": "Purchase_Header", "key": invoiceKey, "which": "invoice.pdf"}),
				call("attach_source", map[string]any{"table": "Purchase_Header", "key": invoiceKey, "which": "email"}))
		},
		func([]map[string]any) llm.Response {
			return calls(call("finish", map[string]any{"status": "done", "summary": "Purchase invoice " + invoiceNo + " for " + vendorNo + " from receipt " + receiptNo + ".", "points_to_review": []string{}}))
		},
	}
	pdf := "%PDF-1.4\n% invoice INV-7781\n"
	email := "From: " + vendor.Name.String() + " <" + vendor.E_mail.String() + ">\r\nTo: invoices@example.com\r\nSubject: Invoice INV-7781\r\nMessage-ID: <inv7781@example.com>\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"b\"\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nPlease find our invoice attached.\r\n" +
		"--b\r\nContent-Type: application/pdf; name=\"invoice.pdf\"\r\nContent-Disposition: attachment; filename=\"invoice.pdf\"\r\n\r\n" + pdf + "\r\n--b--\r\n"
	input, err := aiagent.EmailInput([]byte(email), "")
	if err != nil {
		t.Fatal(err)
	}
	entryNo, err := engine.Process(agent, input)
	if err != nil {
		t.Fatal(err)
	}
	run := agentRun(t, db, entryNo)
	if run.Status != gtables.AIAgentRun_Status.Done {
		t.Fatalf("status %v: %s %s", run.Status, run.Points_to_review, run.Error_text)
	}
	purchaseHeader := gtables.NewPurchaseHeader(src)
	if !purchaseHeader.GetByPK(gtables.PurchaseHeader_Document_type.Invoice, types.NewCode(invoiceNo)) {
		t.Fatalf("invoice %s not made", invoiceNo)
	}
	if purchaseHeader.Buy_from_vendor_no != vendor.No || purchaseHeader.Vendor_invoice_no != "INV-7781" || purchaseHeader.Document_date.String() != invoiceDate {
		t.Errorf("header: vendor %s, invoice no. %s, date %s", purchaseHeader.Buy_from_vendor_no, purchaseHeader.Vendor_invoice_no, purchaseHeader.Document_date)
	}
	purchaseLine := gtables.NewPurchaseLine(src)
	purchaseLine.SetRange("document_type", gtables.PurchaseHeader_Document_type.Invoice)
	purchaseLine.SetRange("document_no", types.NewCode(invoiceNo))
	purchaseLine.SetRange("receipt_no", types.NewCode(receiptNo))
	if purchaseLine.Count() == 0 {
		t.Error("the receipt's lines were not taken onto the invoice")
	}
	attachment := gtables.NewDocumentAttachment(src)
	attachment.SetRange("record_id", run.First_record)
	if attachment.Count() != 2 || !strings.HasPrefix(run.First_record.String(), "38:") {
		t.Errorf("%d attachments on %s, want the PDF and the e-mail on the invoice", attachment.Count(), run.First_record)
	}
}
