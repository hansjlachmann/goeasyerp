package tables

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/i18n"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/pdf"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// AIConversationEntry is one step of a run's conversation (field Conversation, a JSON array):
// the e-mail given to the model, the model's text, a tool call with its result, or a note of
// the engine. Files are kept by name and size only.
type AIConversationEntry struct {
	Turn    int             `json:"turn"`
	At      time.Time       `json:"at"`
	Kind    string          `json:"kind"` // email, text, tool, engine
	Text    string          `json:"text,omitempty"`
	Tool    string          `json:"tool,omitempty"`
	Input   json.RawMessage `json:"input,omitempty"`
	Result  string          `json:"result,omitempty"`
	IsError bool            `json:"is_error,omitempty"`
	// the turn's usage (on the model's text entry of the turn)
	InputTokens      int64  `json:"input_tokens,omitempty"`
	OutputTokens     int64  `json:"output_tokens,omitempty"`
	CacheReadTokens  int64  `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int64  `json:"cache_write_tokens,omitempty"`
	Model            string `json:"model,omitempty"`
}

// The kinds of conversation entries
const (
	AIConversationEmail  = "email"
	AIConversationText   = "text"
	AIConversationTool   = "tool"
	AIConversationEngine = "engine"
)

// AIAgentRunConversation reads a run's conversation
func AIAgentRunConversation(rec *gtables.AIAgentRun) []AIConversationEntry {
	var entries []AIConversationEntry
	if len(rec.Conversation) > 0 {
		_ = json.Unmarshal(rec.Conversation, &entries)
	}
	return entries
}

// AIAgentRunShowConversation: Show Conversation on page 925 — the run's conversation as a
// printout in the preview: per turn the model's text, each tool call with its input and result,
// the tokens of the turn; then the summary and the points to review
func AIAgentRunShowConversation(rec *gtables.AIAgentRun) (fcodeunits.Result, error) {
	entries := AIAgentRunConversation(rec)
	if len(entries) == 0 {
		return fcodeunits.Result{}, apperrors.AIAgentRunNoSource(strconv.Itoa(rec.Entry_no))
	}
	data, err := aiConversationPDF(rec, entries)
	if err != nil {
		return fcodeunits.Result{}, err
	}
	return fcodeunits.Result{Success: true, Data: map[string]interface{}{
		"pdf":      base64.StdEncoding.EncodeToString(data),
		"filename": "ai-agent-run-" + strconv.Itoa(rec.Entry_no) + ".pdf",
		"output":   "preview",
	}}, nil
}

// aiConversationPDF prints the conversation (A4, a line at a time, new pages as needed)
func aiConversationPDF(rec *gtables.AIAgentRun, entries []AIConversationEntry) ([]byte, error) {
	ts := i18n.GetInstance()
	language := fcodeunits.CurrentLanguage()
	doc, err := pdf.New("a4", false, pdf.Margins{Top: 15, Bottom: 15, Left: 15, Right: 15})
	if err != nil {
		return nil, err
	}
	doc.SetTitle(fmt.Sprintf("%s %d", ts.Message("AI_RUN_CONVERSATION", language), rec.Entry_no))
	width := doc.ContentWidth()
	left := doc.Margins().Left
	y := doc.Height() // forces the first page
	print := func(text string, style pdf.Style) {
		for _, paragraph := range strings.Split(text, "\n") {
			lines := doc.SplitText(paragraph, width, style)
			if len(lines) == 0 {
				lines = []string{""}
			}
			for _, line := range lines {
				if y+style.LineHeight() > doc.Height()-doc.Margins().Bottom {
					doc.AddPage()
					y = doc.Margins().Top
				}
				doc.Text(left, y, width, line, style)
				y += style.LineHeight()
			}
		}
	}
	heading := pdf.Style{Size: 12, Bold: true}
	bold := pdf.Style{Bold: true}
	normal := pdf.Style{}
	mono := pdf.Style{Size: 8, Mono: true}

	print(fmt.Sprintf("%s %d — %s", ts.Message("AI_RUN_CONVERSATION", language), rec.Entry_no, rec.Agent_user_id), heading)
	print(fmt.Sprintf("%s: %s", ts.Translate("tables.ai_agent_run.fields.from_address", language), rec.From_address), normal)
	print(fmt.Sprintf("%s: %s", ts.Translate("tables.ai_agent_run.fields.subject", language), rec.Subject), normal)
	print(fmt.Sprintf("%s: %s", ts.Translate("tables.ai_agent_run.fields.model", language), rec.Model), normal)
	y += 3
	turn := -1
	for _, entry := range entries {
		if entry.Turn != turn {
			turn = entry.Turn
			y += 2
			print(fmt.Sprintf("%s %d", ts.Message("AI_RUN_TURN", language), turn), bold)
		}
		switch entry.Kind {
		case AIConversationEmail:
			print(ts.Message("AI_RUN_EMAIL_GIVEN", language), bold)
			print(entry.Text, mono)
		case AIConversationText:
			print(entry.Text, normal)
			if entry.InputTokens+entry.OutputTokens > 0 {
				print(fmt.Sprintf("(%s: %d in, %d out, %d cache read, %d cache write)", entry.Model,
					entry.InputTokens, entry.OutputTokens, entry.CacheReadTokens, entry.CacheWriteTokens), mono)
			}
		case AIConversationTool:
			print("→ "+entry.Tool+" "+string(entry.Input), mono)
			result := entry.Result
			if len(result) > 2000 {
				result = result[:2000] + " …"
			}
			prefix := "← "
			if entry.IsError {
				prefix = "← ERROR "
			}
			print(prefix+result, mono)
		case AIConversationEngine:
			print("• "+entry.Text, normal)
		}
	}
	y += 3
	print(ts.Translate("tables.ai_agent_run.fields.summary", language), bold)
	print(rec.Summary.String(), normal)
	if rec.Points_to_review != "" {
		print(ts.Translate("tables.ai_agent_run.fields.points_to_review", language), bold)
		print(rec.Points_to_review.String(), normal)
	}
	return doc.Bytes()
}
