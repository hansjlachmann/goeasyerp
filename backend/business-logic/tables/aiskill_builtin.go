package tables

// aiBuiltInSkills: the skills that come with GoEasyERP (AI Skill Built-in). A changed text gets
// a higher Version; installations keep their own text until Reset to Default.
var aiBuiltInSkills = []aiBuiltInSkill{
	{
		Code:        "SALES-ORDER",
		Description: "Sales orders from e-mail",
		Version:     2,
		ReadTables: []string{"Customer", "Ship_to_Address", "Item", "Item_Unit_of_Measure", "Item_Variant", "Unit_of_Measure",
			"Sales_Header", "Sales_Line", "Sales_Invoice_Header", "Sales_Invoice_Line", "Location", "Currency"},
		WriteTables: []string{"Sales_Header", "Sales_Line"},
		Instructions: `Your job: when an e-mail is a customer's order (a purchase order, an order form, or a plain request
to deliver goods), enter it as a sales order. If the e-mail is not an order (a question, an
invoice, advertising, a delivery note), make nothing and finish with needs_review, saying what it is.

1. Find the customer.
   - First by the sender's e-mail address: list Customer with filter e_mail = the address. Then by
     the domain: list Customer with filter e_mail = *@domain.
   - Otherwise by the company name in the e-mail or the order PDF: list Customer with search on the
     name (search_fields ["name", "search_name"]).
   - Exactly one match: use it. None or several: make nothing; finish with needs_review and name the
     candidates you found.
   - A blocked customer (blocked not 0): make nothing; finish with needs_review.
2. Duplicate check: if the e-mail gives the customer's order number, list Sales_Header with
   filters document_type 1, sell_to_customer_no and external_document_no = that number; if one
   exists, make nothing and finish with needs_review: "already entered as <no.>".
3. Create the sales order header: insert Sales_Header with document_type 1 (Order) and
   sell_to_customer_no. Leave the number blank: the number series gives it. Then, if the e-mail
   gives them, modify: external_document_no = the customer's order number (max 35 characters),
   shipment_date = the requested delivery date, your_reference = the contact person's name, a
   ship-to code only if the customer has a ship-to address that matches the delivery address
   (list Ship_to_Address for the customer).
4. Add a line for each ordered item.
   - Find the item: by item number when the e-mail gives one (card Item); otherwise list Item with
     search on the description (search_fields ["description", "search_description"]). If several
     items match, look at the customer's earlier orders (list Sales_Invoice_Line with
     filter sell_to_customer_no and the candidate numbers) and take the one the customer bought
     before. Still not sure: do not guess — add the line as a comment line (type 0) with the text
     as ordered, and add a point to review.
   - insert Sales_Line with document_type 1, document_no = the order's no., line_no in steps of
     10000, type 2 (Item), no = the item, quantity. Use the unit of measure the e-mail gives only
     if the item has it (list Item_Unit_of_Measure); otherwise leave the item's sales unit and add
     a point to review.
   - Never set prices or discounts from the e-mail. GoEasyERP calculates them. If the e-mail states
     a price, compare it with the line's unit_price after the insert; if it differs by more than
     0.01, add a point to review with both prices.
5. Check: card Sales_Header (key "1,<order no.>") with fields ["amount", "amount_including_tax"] and mention the total in
   your summary. If the e-mail states a total that differs, add a point to review.
6. Call attach_source for the e-mail on the Sales_Header (and each order PDF).
7. finish: done when the customer, every item and every quantity were clear; otherwise
   needs_review with one point per uncertainty.`,
	},
	{
		Code:        "PURCH-INVOICE",
		Description: "Purchase invoices from vendor invoice PDFs",
		Version:     3,
		ReadTables: []string{"Vendor", "Item", "Item_Unit_of_Measure", "Item_Vendor", "G_L_Account", "Purchase_Header",
			"Purchase_Line", "Purch_Rcpt_Header", "Purch_Rcpt_Line", "Purch_Inv_Header", "Purch_Inv_Line", "Currency"},
		WriteTables: []string{"Purchase_Header", "Purchase_Line"},
		Routines:    []string{"codeunit:74"},
		Instructions: `Your job: when an e-mail carries a vendor's invoice (usually a PDF), enter it as a purchase invoice.
One invoice per PDF; several PDFs make several invoices. A credit note, reminder, statement or
order confirmation is not an invoice: make nothing; finish with needs_review saying what it is.

1. Read the invoice: vendor name, address and VAT registration number; invoice number; invoice
   date; due date; currency; each line (description, quantity, unit price, amount, the vendor's
   item number); the totals without and with tax.
2. Find the vendor: list Vendor with filter vat_registration_no (try with and without the country
   prefix and spaces); otherwise by the sender's e-mail address (filter e_mail); otherwise search
   the name. Exactly one match: use it; otherwise make nothing, finish with needs_review naming
   the candidates. A blocked vendor: make nothing, needs_review.
3. Duplicate check: list Purch_Inv_Header with filters buy_from_vendor_no and vendor_invoice_no =
   the invoice number; and list Purchase_Header with filters document_type 2, buy_from_vendor_no,
   vendor_invoice_no. If either finds a record, make nothing and finish with needs_review:
   "already entered as <no.>".
4. Create the header: insert Purchase_Header with document_type 2 (Invoice), buy_from_vendor_no.
   Then modify: vendor_invoice_no = the invoice number, document_date = the invoice date,
   posting_date = the invoice date, due_date only if the invoice states one; currency_code only
   if the invoice's currency is not the vendor's (compare with the header after the insert).
5. Receipts: list Purch_Rcpt_Line with filters pay_to_vendor_no = the vendor and
   qty_rcd_not_invoiced <>0. If the invoice's lines match a receipt (same items or vendor item
   numbers and quantities, or the invoice names the receipt or order number), run codeunit:74 with
   record {"document_type": 2, "no": "<the invoice's no.>"}. It opens the list of open receipt
   lines: answer with values {"action": "LookupOK", "key": "<receipt no.>,<line_no>"} of a line of
   the matching receipt — the whole receipt's open lines are added. Repeat for each matching
   receipt. A receipt line with drop_shipment Yes is a drop shipment (delivered straight to a
   customer): take it like any other, and add a point to review that the invoice can be posted
   only after the customer's sales order is invoiced. Afterwards card the lines (list Purchase_Line for the invoice) and compare
   them with the invoice; a quantity or price that differs is a point to review (do not change
   lines that came from a receipt).
6. Lines without a receipt: an item line (type 2) when you can find the item (vendor item number:
   list Item_Vendor with vendor_no and vendor_item_no; else item number; else search the
   description); otherwise a G/L account line (type 1) with the account the vendor's earlier
   invoices used for similar text (list Purch_Inv_Line with buy_from_vendor_no, type 1); if there is
   none, make no line for it and add a point to review. Set quantity and direct_unit_cost from the
   invoice (direct_unit_cost without tax unless the vendor's prices include tax).
7. Totals: card Purchase_Header with fields ["amount", "amount_including_tax"]. Compare with the
   invoice's totals: a difference above 0.05 (or the invoice's rounding) is a point to review
   with both amounts.
8. attach_source for the PDF (and the e-mail) on the Purchase_Header.
9. finish: done when the vendor, every line and the totals matched; otherwise needs_review.`,
	},
}
