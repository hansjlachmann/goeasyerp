package tables

import (
	"strings"

	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/functions"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recref"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// sentEmailEntryLogic is the business logic of table 909 Sent_Email_Entry: the log of the
// documents sent by e-mail (routine 908 Document E-mail writes it; the table API only reads it:
// posted)
type sentEmailEntryLogic struct{}

func init() {
	gtables.RegisterSentEmailEntryLogic(sentEmailEntryLogic{})
	functions.Register("table", gtables.SentEmailEntryTableName, "ShowDocument", functions.For(SentEmailEntryShowDocument))
}

// sentEmailDocumentCards: the card of each kind of document sent by e-mail
var sentEmailDocumentCards = map[gtables.SentEmailEntryDocument_type]int{
	gtables.SentEmailEntry_Document_type.SalesQuote:           41,
	gtables.SentEmailEntry_Document_type.OrderConfirmation:    42,
	gtables.SentEmailEntry_Document_type.BlanketSalesOrder:    507,
	gtables.SentEmailEntry_Document_type.SalesShipment:        130,
	gtables.SentEmailEntry_Document_type.SalesInvoice:         132,
	gtables.SentEmailEntry_Document_type.SalesCreditMemo:      134,
	gtables.SentEmailEntry_Document_type.Reminder:             438,
	gtables.SentEmailEntry_Document_type.FinanceChargeMemo:    450,
	gtables.SentEmailEntry_Document_type.PurchaseQuote:        49,
	gtables.SentEmailEntry_Document_type.PurchaseOrder:        50,
	gtables.SentEmailEntry_Document_type.BlanketPurchaseOrder: 509,
}

// OnInsert: the next entry number, the time and the user (when the caller has not set them)
func (sentEmailEntryLogic) OnInsert(rec *gtables.SentEmailEntry) error {
	sentEmailEntry := gtables.NewSentEmailEntry(rec)
	sentEmailEntry.LockTable()
	rec.Entry_no = 1
	if sentEmailEntry.FindLast() {
		rec.Entry_no = sentEmailEntry.Entry_no + 1
	}
	if rec.Sent_at.IsZero() {
		rec.Sent_at = types.Now()
	}
	if rec.User_id == "" {
		rec.User_id = types.Code(system.CopyStr(fcodeunits.CurrentUserID(), 1, 50))
	}
	return nil
}

// OnModify runs before a record is modified
func (sentEmailEntryLogic) OnModify(rec *gtables.SentEmailEntry) error {
	return nil
}

// OnDelete runs before a record is deleted
func (sentEmailEntryLogic) OnDelete(rec *gtables.SentEmailEntry) error {
	return nil
}

// OnRename runs before a primary key field changes; rec.XRec() holds the old values
func (sentEmailEntryLogic) OnRename(rec *gtables.SentEmailEntry) error {
	return nil
}

// SentEmailEntryShowDocument opens the document that was sent on its card (Esc goes back); a
// document deleted since (an order posted in full) is an error naming it
func SentEmailEntryShowDocument(rec *gtables.SentEmailEntry) (fcodeunits.Result, error) {
	pageID, ok := sentEmailDocumentCards[rec.Document_type]
	id, err := recordid.Parse(string(rec.Record_id))
	if !ok || err != nil || id.IsZero() {
		return fcodeunits.Result{}, apperrors.TableRecordNotFound(gtables.SentEmailEntryTableName, rec.Document_no.String())
	}
	tableName, _ := gtables.RegistryNameByID(id.TableID())
	document, err := recref.Open(rec.GetDB(), rec.GetDBType(), rec.GetCompany(), id.TableID())
	if err != nil {
		return fcodeunits.Result{}, err
	}
	found := document.Get(id)
	if !found {
		return fcodeunits.Result{}, apperrors.TableRecordNotFound(tableName, rec.Document_no.String())
	}
	return showDocument(pageID, strings.Join(id.KeyValues(), ",")), nil
}
