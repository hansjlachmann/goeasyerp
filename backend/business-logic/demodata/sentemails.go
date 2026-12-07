package demodata

import (
	"fmt"
	"time"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// insertDemoSentEmails logs the three latest posted sales invoices as sent by e-mail to their
// customers — the last one refused by the customer's mail server — so Sent E-mails has entries
// (the demo sends nothing)
func insertDemoSentEmails(src ftables.Source, today time.Time, counts *Counts) error {
	salesInvHeader := gtables.NewSalesInvoiceHeader(src)
	n := 0
	for found := salesInvHeader.FindLast(); found && n < 3; found = salesInvHeader.Next(-1) {
		id, err := recordid.Format(salesInvHeader)
		if err != nil {
			return err
		}
		cust := gtables.NewCustomer(src)
		address := "accounts@example.com"
		if cust.Get(salesInvHeader.Bill_to_customer_no) && cust.E_mail != "" {
			address = cust.E_mail.String()
		}
		sentEmailEntry := gtables.NewSentEmailEntry(src)
		sentEmailEntry.Init()
		sentEmailEntry.Sent_at = types.NewDateTimeFromTime(today.Add(time.Duration(-n-1) * time.Hour))
		sentEmailEntry.User_id = "ADMIN"
		sentEmailEntry.Document_type = gtables.SentEmailEntry_Document_type.SalesInvoice
		sentEmailEntry.Document_no = salesInvHeader.No
		sentEmailEntry.Record_id = types.Text(id.String())
		sentEmailEntry.Send_to = types.Text(address)
		sentEmailEntry.Subject = types.Text(fmt.Sprintf("Sales Invoice %s", salesInvHeader.No))
		sentEmailEntry.Message = types.Text(fmt.Sprintf("Dear %s,\n\nPlease find our sales invoice %s attached.", salesInvHeader.Bill_to_name, salesInvHeader.No))
		sentEmailEntry.Attachments = types.Text(fmt.Sprintf("Sales Invoice %s.pdf (38 KB)", salesInvHeader.No))
		sentEmailEntry.Status = gtables.SentEmailEntry_Status.Sent
		if n == 2 {
			sentEmailEntry.Status = gtables.SentEmailEntry_Status.Failed
			sentEmailEntry.Error_text = types.Text(fmt.Sprintf("550 5.1.1 <%s>: mailbox unavailable", address))
		}
		err = sentEmailEntry.InsertOrError(true)
		if err != nil {
			return fmt.Errorf("demo sent e-mail %s: %w", salesInvHeader.No, err)
		}
		counts.SentEmails++
		n++
	}
	return nil
}
