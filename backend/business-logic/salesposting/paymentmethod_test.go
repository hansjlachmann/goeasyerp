package salesposting_test

import (
	"testing"

	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// custEntries: the customer entries of a document (its own and the payment or refund of its
// payment method), with their amounts
func custEntries(t *testing.T, src ftables.Source, documentNo types.Code) []*gtables.CustomerLedgerEntry {
	t.Helper()
	custLedgEntry := gtables.NewCustomerLedgerEntry(src)
	custLedgEntry.SetRange("document_no", documentNo)
	var entries []*gtables.CustomerLedgerEntry
	for found := custLedgEntry.FindSet(); found; found = custLedgEntry.Next() {
		entry := gtables.NewCustomerLedgerEntry(src)
		entry.Copy(custLedgEntry)
		entry.CalcFields("amount", "remaining_amount")
		entries = append(entries, entry)
	}
	return entries
}

// salesGLAmount: what a document posted to a G/L account
func salesGLAmount(t *testing.T, src ftables.Source, documentNo, account types.Code) types.Decimal {
	t.Helper()
	glEntry := gtables.NewGLEntry(src)
	glEntry.SetRange("document_no", documentNo)
	glEntry.SetRange("gl_account_no", account)
	total := types.Decimal{}
	for found := glEntry.FindSet(); found; found = glEntry.Next() {
		total = total.Add(glEntry.Amount)
	}
	return total
}

func cashDocument(t *testing.T, src ftables.Source, documentType gtables.SalesHeaderDocument_type, paymentMethod string) *gtables.SalesHeader {
	t.Helper()
	salesHeader := newDocument(t, src, documentType, "C00020")
	must(t, salesHeader.Validate("payment_method_code", types.Code(paymentMethod)))
	must(t, salesHeader.ModifyOrError(true))
	addLine(t, salesHeader, 10000, gtables.SalesLine_Type.Item, "1000", "2")
	reread(t, salesHeader)
	return salesHeader
}

// A payment method with a balancing account pays the document at once: the invoice's customer
// entry is closed by a payment against the G/L or bank account, a credit memo's by a refund; a
// payment method without one leaves the entry open
func TestPostPaymentMethodBalancing(t *testing.T) {
	src := demoCompany(t)

	// CASH: G/L account 1510
	salesPost := post(t, cashDocument(t, src, gtables.SalesHeader_Document_type.Invoice, "CASH"), false, false)
	invoiceNo := salesPost.InvoiceNo
	glBalance(t, src, invoiceNo)
	entries := custEntries(t, src, invoiceNo)
	if len(entries) != 2 {
		t.Fatalf("invoice: %d customer entries, want the invoice and its payment", len(entries))
	}
	invoice, payment := entries[0], entries[1]
	if invoice.Document_type != gtables.CustomerLedgerEntry_Document_type.Invoice || payment.Document_type != gtables.CustomerLedgerEntry_Document_type.Payment {
		t.Errorf("document types %v, %v", invoice.Document_type, payment.Document_type)
	}
	if invoice.Open || payment.Open || !invoice.Remaining_amount.IsZero() || !payment.Remaining_amount.IsZero() {
		t.Errorf("invoice open %v remaining %s, payment open %v remaining %s", invoice.Open, invoice.Remaining_amount, payment.Open, payment.Remaining_amount)
	}
	wantDec(t, "payment amount", payment.Amount, invoice.Amount.Neg())
	wantDec(t, "cash account", salesGLAmount(t, src, invoiceNo, "1510"), invoice.Amount)

	// a credit memo: a refund from the cash account
	salesPost = post(t, cashDocument(t, src, gtables.SalesHeader_Document_type.CreditMemo, "CASH"), false, false)
	crMemoNo := salesPost.CrMemoNo
	glBalance(t, src, crMemoNo)
	entries = custEntries(t, src, crMemoNo)
	if len(entries) != 2 {
		t.Fatalf("credit memo: %d customer entries, want the credit memo and its refund", len(entries))
	}
	crMemo, refund := entries[0], entries[1]
	if crMemo.Open || refund.Open || !crMemo.Amount.IsNegative() {
		t.Errorf("credit memo open %v amount %s, refund open %v", crMemo.Open, crMemo.Amount, refund.Open)
	}
	wantDec(t, "cash account refund", salesGLAmount(t, src, crMemoNo, "1510"), crMemo.Amount)

	// a bank account
	paymentMethod := gtables.NewPaymentMethod(src)
	paymentMethod.Code = "BANKNOW"
	paymentMethod.Bal_account_type = gtables.PaymentMethod_Bal_account_type.BankAccount
	paymentMethod.Bal_account_no = "B010"
	must(t, paymentMethod.InsertOrError(true))
	salesPost = post(t, cashDocument(t, src, gtables.SalesHeader_Document_type.Invoice, "BANKNOW"), false, false)
	glBalance(t, src, salesPost.InvoiceNo)
	entries = custEntries(t, src, salesPost.InvoiceNo)
	bankEntry := gtables.NewBankAccountLedgerEntry(src)
	bankEntry.SetRange("document_no", salesPost.InvoiceNo)
	bankEntry.SetRange("bank_account_no", types.Code("B010"))
	if len(entries) != 2 || entries[0].Open || !bankEntry.FindFirst() {
		t.Fatalf("bank account: %d customer entries, bank entry found %v", len(entries), bankEntry.FindFirst())
	}
	wantDec(t, "bank entry", bankEntry.Amount, entries[0].Amount)

	// no balancing account: the invoice stays open
	salesPost = post(t, cashDocument(t, src, gtables.SalesHeader_Document_type.Invoice, "CARD"), false, false)
	entries = custEntries(t, src, salesPost.InvoiceNo)
	if len(entries) != 1 || !entries[0].Open {
		t.Errorf("CARD: %d customer entries, open %v", len(entries), len(entries) > 0 && entries[0].Open)
	}
}

// Paid at once with terms that give a payment discount: an invoice paid in full when it is posted
// offers no payment discount, so the payment of the whole amount closes both entries
func TestPostPaymentMethodWithPaymentDiscount(t *testing.T) {
	src := demoCompany(t)
	paymentTerms := gtables.NewPaymentTerms(src)
	paymentTerms.Code = "2% 8 DAYS"
	paymentTerms.Due_date_calculation = "30D"
	paymentTerms.Discount_date_calculation = "8D"
	paymentTerms.Discount_percent = dec("2")
	must(t, paymentTerms.InsertOrError(true))
	salesHeader := newDocument(t, src, gtables.SalesHeader_Document_type.Invoice, "C00020")
	must(t, salesHeader.Validate("payment_terms_code", types.Code("2% 8 DAYS")))
	must(t, salesHeader.Validate("payment_method_code", types.Code("CASH")))
	must(t, salesHeader.ModifyOrError(true))
	addLine(t, salesHeader, 10000, gtables.SalesLine_Type.Item, "1000", "2")
	reread(t, salesHeader)
	salesPost := post(t, salesHeader, false, false)
	glBalance(t, src, salesPost.InvoiceNo)
	entries := custEntries(t, src, salesPost.InvoiceNo)
	if len(entries) != 2 || entries[0].Open || entries[1].Open {
		t.Fatalf("%d entries, not both closed", len(entries))
	}
	if !entries[0].Pmt_disc_given_lcy.IsZero() {
		t.Errorf("payment discount given %s, want none", entries[0].Pmt_disc_given_lcy)
	}
	wantDec(t, "payment amount", entries[1].Amount, entries[0].Amount.Neg())
}
