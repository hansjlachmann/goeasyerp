package demodata

import (
	"fmt"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/pdf"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// insertDemoAttachments attaches a small PDF to the first vendor (its signed terms) and to the
// open purchase invoice (the vendor's invoice as received), so Document Attachments and the
// cards' Attachments parts have files to show
func insertDemoAttachments(src ftables.Source, counts *Counts) error {
	vendor := gtables.NewVendor(src)
	if vendor.FindFirst() {
		err := attachDemoPDF(src, vendor, "Terms of trade "+string(vendor.No)+".pdf", "Terms of trade",
			[]string{"Terms of trade", string(vendor.Name), "Payment: as agreed in the vendor card", "Delivery: free to the warehouse"})
		if err != nil {
			return err
		}
		counts.DocumentAttachments++
	}
	purchHeader := gtables.NewPurchaseHeader(src)
	purchHeader.SetRange("document_type", gtables.PurchaseHeader_Document_type.Invoice)
	if purchHeader.FindFirst() {
		err := attachDemoPDF(src, purchHeader, "Vendor invoice "+string(purchHeader.No)+".pdf", "The vendor's invoice as received",
			[]string{"Invoice", string(purchHeader.Pay_to_name), "Our purchase invoice " + string(purchHeader.No)})
		if err != nil {
			return err
		}
		counts.DocumentAttachments++
	}
	return nil
}

// attachDemoPDF makes a one-page PDF of the lines and attaches it to the record
func attachDemoPDF(src ftables.Source, rec recordid.Described, fileName, description string, lines []string) error {
	doc, err := pdf.New("a4", false, pdf.Margins{Top: 20, Bottom: 20, Left: 20, Right: 20})
	if err != nil {
		return err
	}
	doc.SetTitle(fileName)
	doc.AddPage()
	for i, line := range lines {
		style := pdf.Style{Size: 11}
		if i == 0 {
			style = pdf.Style{Size: 16, Bold: true}
		}
		doc.Text(20, 25+float64(i)*10, 170, line, style)
	}
	data, err := doc.Bytes()
	if err != nil {
		return err
	}
	id, err := recordid.Format(rec)
	if err != nil {
		return err
	}
	docAttachment := gtables.NewDocumentAttachment(src)
	docAttachment.Init()
	docAttachment.Record_id = types.Text(id.String())
	docAttachment.File_name = types.Text(fileName)
	docAttachment.Description = types.Text(description)
	docAttachment.Content = data
	err = docAttachment.InsertOrError(true)
	if err != nil {
		return fmt.Errorf("demo attachment %s: %w", fileName, err)
	}
	return nil
}
