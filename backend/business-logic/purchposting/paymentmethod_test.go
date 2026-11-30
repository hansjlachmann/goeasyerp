package purchposting_test

import (
	"testing"

	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// vendEntries: the vendor entries of a document (its own and the payment or refund of its
// payment method), with their amounts
func vendEntries(t *testing.T, src ftables.Source, documentNo types.Code) []*gtables.VendorLedgerEntry {
	t.Helper()
	vendLedgEntry := gtables.NewVendorLedgerEntry(src)
	vendLedgEntry.SetRange("document_no", documentNo)
	var entries []*gtables.VendorLedgerEntry
	for found := vendLedgEntry.FindSet(); found; found = vendLedgEntry.Next() {
		entry := gtables.NewVendorLedgerEntry(src)
		entry.Copy(vendLedgEntry)
		entry.CalcFields("amount", "remaining_amount", "amount_lcy")
		entries = append(entries, entry)
	}
	return entries
}

func paidDocument(t *testing.T, src ftables.Source, documentType gtables.PurchaseHeaderDocument_type, vendor, paymentMethod, vendorDocNo string) *gtables.PurchaseHeader {
	t.Helper()
	purchHeader := newDocument(t, src, documentType, vendor)
	must(t, purchHeader.Validate("payment_method_code", types.Code(paymentMethod)))
	if documentType == gtables.PurchaseHeader_Document_type.CreditMemo {
		must(t, purchHeader.Validate("vendor_cr_memo_no", types.Code(vendorDocNo)))
	} else {
		must(t, purchHeader.Validate("vendor_invoice_no", types.Code(vendorDocNo)))
	}
	must(t, purchHeader.ModifyOrError(true))
	line := addLine(t, purchHeader, 10000, gtables.PurchaseLine_Type.GLAccount, "4130", "1")
	must(t, line.Validate("direct_unit_cost", dec("1000")))
	must(t, line.ModifyOrError(true))
	reread(t, purchHeader)
	return purchHeader
}

// A payment method with a balancing account pays the document at once: the invoice's vendor
// entry is closed by a payment from the G/L or bank account — also in a foreign currency from a
// bank account in that currency —, a credit memo's by a refund; without one the entry stays open
func TestPostPaymentMethodBalancing(t *testing.T) {
	src := demoCompany(t)

	// CASH: G/L account 1510
	purchPost := post(t, paidDocument(t, src, gtables.PurchaseHeader_Document_type.Invoice, "V00010", "CASH", "CASH-1"), false, false)
	invoiceNo := purchPost.InvoiceNo
	glBalance(t, src, invoiceNo)
	entries := vendEntries(t, src, invoiceNo)
	if len(entries) != 2 {
		t.Fatalf("invoice: %d vendor entries, want the invoice and its payment", len(entries))
	}
	invoice, payment := entries[0], entries[1]
	if invoice.Document_type != gtables.VendorLedgerEntry_Document_type.Invoice || payment.Document_type != gtables.VendorLedgerEntry_Document_type.Payment {
		t.Errorf("document types %v, %v", invoice.Document_type, payment.Document_type)
	}
	if invoice.Open || payment.Open || !invoice.Amount.IsNegative() {
		t.Errorf("invoice open %v amount %s, payment open %v", invoice.Open, invoice.Amount, payment.Open)
	}
	wantDec(t, "payment amount", payment.Amount, invoice.Amount.Neg())
	wantDec(t, "cash account", glAmount(t, src, invoiceNo, "1510"), invoice.Amount)

	// a credit memo: a refund into the cash account
	purchPost = post(t, paidDocument(t, src, gtables.PurchaseHeader_Document_type.CreditMemo, "V00010", "CASH", "CASH-CR-1"), false, false)
	crMemoNo := purchPost.CrMemoNo
	glBalance(t, src, crMemoNo)
	entries = vendEntries(t, src, crMemoNo)
	if len(entries) != 2 || entries[0].Open || entries[1].Open || !entries[0].Amount.IsPositive() {
		t.Fatalf("credit memo: %d vendor entries", len(entries))
	}
	wantDec(t, "cash account refund", glAmount(t, src, crMemoNo, "1510"), entries[0].Amount)

	// in GBP from the GBP bank account
	paymentMethod := gtables.NewPaymentMethod(src)
	paymentMethod.Code = "GBPBANK"
	paymentMethod.Bal_account_type = gtables.PaymentMethod_Bal_account_type.BankAccount
	paymentMethod.Bal_account_no = "B030"
	must(t, paymentMethod.InsertOrError(true))
	purchHeader := paidDocument(t, src, gtables.PurchaseHeader_Document_type.Invoice, "V00080", "GBPBANK", "GBP-1")
	if purchHeader.Currency_code != "GBP" {
		t.Fatalf("currency %q", purchHeader.Currency_code)
	}
	purchPost = post(t, purchHeader, false, false)
	glBalance(t, src, purchPost.InvoiceNo)
	entries = vendEntries(t, src, purchPost.InvoiceNo)
	if len(entries) != 2 || entries[0].Open || entries[1].Open {
		t.Fatalf("GBP: %d vendor entries", len(entries))
	}
	wantDec(t, "GBP invoice", entries[0].Amount, dec("-1000"))
	wantDec(t, "GBP payment (LCY)", entries[1].Amount_lcy, entries[0].Amount_lcy.Neg())
	bankEntry := gtables.NewBankAccountLedgerEntry(src)
	bankEntry.SetRange("document_no", purchPost.InvoiceNo)
	bankEntry.SetRange("bank_account_no", types.Code("B030"))
	if !bankEntry.FindFirst() {
		t.Fatal("no entry of the GBP bank account")
	}
	wantDec(t, "GBP bank entry", bankEntry.Amount, dec("-1000"))

	// no balancing account: the invoice stays open
	purchPost = post(t, paidDocument(t, src, gtables.PurchaseHeader_Document_type.Invoice, "V00010", "CARD", "CARD-1"), false, false)
	entries = vendEntries(t, src, purchPost.InvoiceNo)
	if len(entries) != 1 || !entries[0].Open {
		t.Errorf("CARD: %d vendor entries", len(entries))
	}
}
