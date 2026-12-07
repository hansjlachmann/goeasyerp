package tables

import (
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"

	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/functions"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/i18n"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/pages"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recref"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// aIAgentRunLogic is the business logic of table 908 AI_Agent_Run: the log of what the AI
// agents did. The engine writes it (Insert, and Modify without triggers); through the table API
// a person only marks a run Reviewed and writes a review note (the table is posted: only those
// fields are editable).
type aIAgentRunLogic struct{}

func init() {
	gtables.RegisterAIAgentRunLogic(aIAgentRunLogic{})
	functions.Register("table", gtables.AIAgentRunTableName, "MarkAsReviewed", functions.For(AIAgentRunMarkAsReviewed), functions.WithDialog())
	functions.Register("table", gtables.AIAgentRunTableName, "ShowConversation", functions.For(AIAgentRunShowConversation))
	functions.Register("table", gtables.AIAgentRunTableName, "ShowEmail", functions.For(AIAgentRunShowEmail))
	functions.Register("table", gtables.AIAgentRunTableName, "ShowDocument", functions.For(AIAgentRunShowDocument))
	functions.Register("table", gtables.AIAgentRunTableName, "ShowRecords", functions.For(AIAgentRunShowRecords))
}

// OnInsert: the next entry number, and the time when the engine has not set it
func (aIAgentRunLogic) OnInsert(rec *gtables.AIAgentRun) error {
	aiAgentRun := gtables.NewAIAgentRun(rec)
	aiAgentRun.LockTable()
	rec.Entry_no = 1
	if aiAgentRun.FindLast() {
		rec.Entry_no = aiAgentRun.Entry_no + 1
	}
	if rec.Started_at.IsZero() {
		rec.Started_at = types.Now()
	}
	return nil
}

// OnModify: a person changes a run only to mark it Reviewed (from Done, Needs Review or Failed)
// and to write a note; the reviewer and the time are set here. The engine's own writes do not
// run the triggers.
func (aIAgentRunLogic) OnModify(rec *gtables.AIAgentRun) error {
	xRec := rec.XRec()
	if rec.Status == xRec.Status {
		return nil
	}
	reviewable := xRec.Status == gtables.AIAgentRun_Status.Done || xRec.Status == gtables.AIAgentRun_Status.NeedsReview || xRec.Status == gtables.AIAgentRun_Status.Failed
	if rec.Status != gtables.AIAgentRun_Status.Reviewed || !reviewable {
		return apperrors.AIAgentRunStatus(strconv.Itoa(rec.Entry_no), aiAgentRunStatusCaption(xRec.Status))
	}
	rec.Reviewed_by = types.Code(system.CopyStr(fcodeunits.CurrentUserID(), 1, 50))
	rec.Reviewed_at = types.Now()
	return nil
}

// OnDelete runs before a record is deleted (the table API never deletes runs: posted)
func (aIAgentRunLogic) OnDelete(rec *gtables.AIAgentRun) error {
	return nil
}

// OnRename runs before a primary key field changes; rec.XRec() holds the old values
func (aIAgentRunLogic) OnRename(rec *gtables.AIAgentRun) error {
	return nil
}

// aiAgentRunStatusCaption: a status in the user's language
func aiAgentRunStatusCaption(status gtables.AIAgentRunStatus) string {
	return i18n.GetInstance().OptionCaption(gtables.AIAgentRunTableName, "status", i18n.Key(status.String()), fcodeunits.CurrentLanguage())
}

// AIAgentRunMarkAsReviewed: Mark as Reviewed on page 925 — the selected runs (Done, Needs
// Review or Failed; the others are left) become Reviewed, with the note the user gives
func AIAgentRunMarkAsReviewed(rec *gtables.AIAgentRun) (fcodeunits.Result, error) {
	ts := i18n.GetInstance()
	language := fcodeunits.CurrentLanguage()
	values := fcodeunits.RequestInput(ts.Message("AI_RUN_MARK_REVIEWED", language), []fcodeunits.InputField{
		{Name: "note", Label: ts.Message("AI_RUN_REVIEW_NOTE", language), Type: "text"},
	})
	if values == nil {
		return fcodeunits.Result{Success: true}, nil
	}
	note := system.CopyStr(strings.TrimSpace(values["note"]), 1, 250)
	rec.SetSelectionFilter()
	rec.LockTable()
	marked := 0
	for found := rec.FindSetBuffered(); found; found = rec.Next() {
		reviewable := rec.Status == gtables.AIAgentRun_Status.Done || rec.Status == gtables.AIAgentRun_Status.NeedsReview || rec.Status == gtables.AIAgentRun_Status.Failed
		if !reviewable {
			continue
		}
		rec.Status = gtables.AIAgentRun_Status.Reviewed
		if note != "" {
			rec.Review_note = types.Text(note)
		}
		err := rec.ModifyOrError(true)
		if err != nil {
			return fcodeunits.Result{}, err
		}
		marked++
	}
	return fcodeunits.Result{Success: true, Refresh: true,
		Message: system.StrSubstNo(ts.Message("AI_RUN_MARKED", language), marked)}, nil
}

// AIAgentRunShowEmail: Show E-mail — the e-mail (or the file of a Try) the run worked on, as a
// download
func AIAgentRunShowEmail(rec *gtables.AIAgentRun) (fcodeunits.Result, error) {
	if len(rec.Source_file) == 0 {
		return fcodeunits.Result{}, apperrors.AIAgentRunNoSource(strconv.Itoa(rec.Entry_no))
	}
	name := rec.Source_file_name.String()
	if name == "" {
		name = "run-" + strconv.Itoa(rec.Entry_no) + ".eml"
	}
	return fcodeunits.Result{Success: true, Data: map[string]interface{}{
		"file":     base64.StdEncoding.EncodeToString(rec.Source_file),
		"filename": name,
	}}, nil
}

// AIAgentRunRecord is a record a run inserted or changed (field Records)
type AIAgentRunRecord struct {
	RecordID string `json:"record_id"`
	Action   string `json:"action"` // insert, modify; with dry run: would_insert, would_modify, would_run
	Text     string `json:"text,omitempty"`
}

// AIAgentRunRecords reads a run's Records
func AIAgentRunRecords(rec *gtables.AIAgentRun) []AIAgentRunRecord {
	var records []AIAgentRunRecord
	if len(rec.Records) > 0 {
		_ = json.Unmarshal(rec.Records, &records)
	}
	return records
}

// AIAgentRunShowRecords: Show Records — what the run made or changed, one line each
func AIAgentRunShowRecords(rec *gtables.AIAgentRun) (fcodeunits.Result, error) {
	ts := i18n.GetInstance()
	language := fcodeunits.CurrentLanguage()
	records := AIAgentRunRecords(rec)
	if len(records) == 0 {
		return fcodeunits.Result{Success: true, Message: ts.Message("AI_RUN_NO_RECORDS", language)}, nil
	}
	var lines []string
	for _, r := range records {
		line := r.Action + ": " + aiRecordIDText(r.RecordID, language)
		if r.Text != "" {
			line = r.Action + ": " + r.Text
		}
		lines = append(lines, line)
	}
	return fcodeunits.Result{Success: true, Message: strings.Join(lines, "\n")}, nil
}

// aiRecordIDText: a RecordID as the user reads it ("Sales Header: Order, 1001")
func aiRecordIDText(text, language string) string {
	id, err := recordid.Parse(text)
	if err != nil || id.IsZero() {
		return text
	}
	return id.Display(language)
}

// AIAgentRunShowDocument: Show Document — the first record the run inserted, on its card
func AIAgentRunShowDocument(rec *gtables.AIAgentRun) (fcodeunits.Result, error) {
	id, err := recordid.Parse(string(rec.First_record))
	if err != nil || id.IsZero() {
		return fcodeunits.Result{}, apperrors.AIAgentRunNoDocument(strconv.Itoa(rec.Entry_no))
	}
	tableName, _ := gtables.RegistryNameByID(id.TableID())
	document, err := recref.Open(rec.GetDB(), rec.GetDBType(), rec.GetCompany(), id.TableID())
	if err != nil {
		return fcodeunits.Result{}, err
	}
	if !document.Get(id) {
		return fcodeunits.Result{}, apperrors.TableRecordNotFound(tableName, strings.Join(id.KeyValues(), ","))
	}
	key := strings.Join(id.KeyValues(), ",")
	pageID := aiDocumentCard(tableName, id.KeyValues())
	if pageID == 0 {
		return fcodeunits.Result{}, apperrors.AIAgentRunNoDocument(strconv.Itoa(rec.Entry_no))
	}
	return showDocument(pageID, key), nil
}

// aiDocumentCard: the card a record opens on — a sales or purchase document's card of its type,
// else the card page of the table's list page
func aiDocumentCard(tableName string, keyValues []string) int {
	if len(keyValues) > 0 {
		documentType, err := strconv.Atoi(keyValues[0])
		if err == nil {
			switch tableName {
			case gtables.SalesHeaderTableName:
				return salesDocumentCardIDs[gtables.SalesHeaderDocument_type(documentType)]
			case gtables.PurchaseHeaderTableName:
				return purchDocumentCardIDs[gtables.PurchaseHeaderDocument_type(documentType)]
			}
		}
	}
	registry := pages.GetRegistry()
	listID := registry.LookupPage(tableName)
	if listID == 0 {
		return 0
	}
	list, err := registry.GetPage(listID)
	if err != nil {
		return 0
	}
	return list.Page.CardPageID
}
