package aiagent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hansjlachmann/goeasyerp/backend/api/handlers"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/llm"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/pages"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/recordid"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
	"github.com/valyala/fasthttp"
)

// runState is one run while it works
type runState struct {
	engine  *Engine
	agent   *gtables.AIAgent
	sess    *session.Session
	skills  []tables.AIAgentRunSkill
	input   Input
	dryRun  bool
	model   string
	entryNo int
	turn    int

	usage      llm.Usage
	answeredBy string
	toolCalls  int

	records      []tables.AIAgentRunRecord
	firstRecord  string
	dryRunKeys   int
	wouldWrite   bool
	attached     map[string]bool
	waiting      map[string]bool   // jobs waiting for an answer (cancelled when the run ends)
	pending      map[string]string // writes refused and not yet done again: call → error
	conversation []tables.AIConversationEntry

	finished     bool
	busy         bool // the provider was busy (the batch leaves the e-mail for the next one)
	finishCalled bool
	finishStatus string
	summary      string
	points       []string
	forcedPoints []string
	forceReview  bool
	failed       bool
	errorText    string
}

// strictObject is a tool's input schema: an object of these properties, these required
func strictObject(properties map[string]any, required ...string) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}

var (
	stringSchema  = map[string]any{"type": "string"}
	filtersSchema = map[string]any{"type": "array", "items": strictObject(map[string]any{
		"field":      stringSchema,
		"expression": map[string]any{"type": "string", "description": "a value, a..b, a.., ..b, <, <=, >, >=, <>, | (or), * (any text), '' (blank); dates YYYY-MM-DD; options by number"},
	}, "field", "expression")}
	stringListSchema = map[string]any{"type": "array", "items": stringSchema}
	valuesSchema     = map[string]any{"type": "object", "description": "field: value (dates YYYY-MM-DD, decimals as numbers or text with a point, options by their number, check boxes true/false)", "additionalProperties": true}
	answersSchema    = map[string]any{"type": "array", "items": map[string]any{"type": "boolean"}, "description": "the answers to the questions the call asked so far, in their order (true Yes, false No)"}
)

// toolDefinitions: the tools the model may call (there is no delete, no posting, no e-mail)
func toolDefinitions() []llm.Tool {
	return []llm.Tool{
		{Name: "describe_table", Description: "The fields of a table you may read: names, types, captions, options (with their numbers), primary key, required and read-only fields.",
			InputSchema: strictObject(map[string]any{"table": stringSchema}, "table")},
		{Name: "list", Description: "Records of a table, filtered, searched and sorted; at most 50. Ask only for the fields you need.",
			InputSchema: strictObject(map[string]any{
				"table":         stringSchema,
				"filters":       filtersSchema,
				"search":        map[string]any{"type": "string", "description": "text to find (contains, any case) in search_fields"},
				"search_fields": stringListSchema,
				"fields":        map[string]any{"type": "array", "items": stringSchema, "description": "the fields to return (the primary key always comes)"},
				"sort_by":       stringSchema,
				"sort_order":    map[string]any{"type": "string", "enum": []string{"asc", "desc"}},
				"limit":         map[string]any{"type": "integer", "minimum": 1, "maximum": 50},
			}, "table")},
		{Name: "card", Description: "One record by its primary key (several key fields comma-separated in key order, e.g. \"1,SO-1001\").",
			InputSchema: strictObject(map[string]any{"table": stringSchema, "key": stringSchema, "fields": stringListSchema}, "table", "key")},
		{Name: "insert", Description: "Create a record in a table you may write. The answer is the saved record with what GoEasyERP filled in. If GoEasyERP asks a question, call again with answers.",
			InputSchema: strictObject(map[string]any{"table": stringSchema, "values": valuesSchema, "answers": answersSchema}, "table", "values")},
		{Name: "modify", Description: "Change fields of a record in a table you may write. The answer is the saved record. If GoEasyERP asks a question, call again with answers.",
			InputSchema: strictObject(map[string]any{"table": stringSchema, "key": stringSchema, "values": valuesSchema, "answers": answersSchema}, "table", "key", "values")},
		{Name: "run", Description: "Run a routine, report or function your skills allow (e.g. \"codeunit:74\", \"table:Sales_Header.CalcInvDiscount\") on a record given by its key fields. It may finish, or wait for an answer (a question, a request page, a page to pick a record from): then call answer.",
			InputSchema: strictObject(map[string]any{"object": stringSchema, "record": valuesSchema}, "object")},
		{Name: "answer", Description: "Answer what a routine waits for: a question (response true/false), a request page or a page to pick from (values; to pick a record: {\"action\": \"LookupOK\", \"key\": \"<key>\"}, to cancel: {\"action\": \"LookupCancel\"}).",
			InputSchema: strictObject(map[string]any{
				"job_id":     stringSchema,
				"confirm_id": stringSchema,
				"response":   map[string]any{"type": "boolean"},
				"values":     map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
			}, "job_id", "confirm_id")},
		{Name: "attach_source", Description: "Attach the e-mail (which: \"email\") or one of its files (which: the file's name) to a record you made.",
			InputSchema: strictObject(map[string]any{"table": stringSchema, "key": stringSchema, "which": stringSchema}, "table", "key", "which")},
		{Name: "finish", Description: "End your work on this e-mail: status done (everything went as the skill says) or needs_review (a person must check), a short summary, and what a person should check.",
			InputSchema: strictObject(map[string]any{
				"status":           map[string]any{"type": "string", "enum": []string{"done", "needs_review"}},
				"summary":          map[string]any{"type": "string", "maxLength": 500},
				"points_to_review": stringListSchema,
			}, "status", "summary", "points_to_review")},
	}
}

// toolError: a tool result the model sees as an error (it may correct the call)
type toolError struct{ message string }

func (e toolError) Error() string { return e.message }

func refused(format string, args ...any) error { return toolError{fmt.Sprintf(format, args...)} }

// callTool runs one tool call and logs it; gives the result text and whether it is an error
func (run *runState) callTool(name string, input json.RawMessage) (string, bool) {
	started := time.Now()
	result, err := run.dispatch(name, input)
	run.trackWrite(name, input, result, err)
	text := ""
	isError := err != nil
	if isError {
		text = mustJSON(map[string]any{"error": err.Error()})
	} else {
		text = mustJSON(result)
	}
	logged := text
	if len(logged) > 20000 {
		logged = logged[:20000] + " …"
	}
	run.conversation = append(run.conversation, tables.AIConversationEntry{
		Turn: run.turn, At: started, Kind: tables.AIConversationTool, Tool: name, Input: input, Result: logged, IsError: isError,
	})
	return text, isError
}

// readTools: the tools that only read; every other call (also one to a tool that does not
// exist) must succeed in the end, or the run needs review
var readTools = map[string]bool{"describe_table": true, "list": true, "card": true, "finish": true}

// trackWrite: a refused write stays pending until the same call (the same tool on the same
// table and key, routine or job) succeeds; a call answered with a question is still pending
func (run *runState) trackWrite(name string, input json.RawMessage, result any, err error) {
	if readTools[name] {
		return
	}
	var call struct {
		Table  string `json:"table"`
		Key    string `json:"key"`
		Object string `json:"object"`
		JobID  string `json:"job_id"`
	}
	_ = json.Unmarshal(input, &call)
	signature := strings.ToLower(strings.Join([]string{name, call.Table, call.Key, call.Object, call.JobID}, " "))
	if err != nil {
		run.pending[signature] = name + ": " + err.Error()
		return
	}
	answer, ok := result.(map[string]any)
	if ok && answer["question"] != nil {
		run.pending[signature] = name + ": a question was not answered"
		return
	}
	delete(run.pending, signature)
}

func mustJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return `{"error": "the result could not be written as JSON"}`
	}
	return string(data)
}

// dispatch: the tool's work
func (run *runState) dispatch(name string, input json.RawMessage) (any, error) {
	switch name {
	case "describe_table":
		return run.describeTable(input)
	case "list":
		return run.list(input)
	case "card":
		return run.card(input)
	case "insert":
		return run.insert(input)
	case "modify":
		return run.modify(input)
	case "run":
		return run.runObject(input)
	case "answer":
		return run.answer(input)
	case "attach_source":
		return run.attachSource(input)
	case "finish":
		return run.finish(input)
	}
	return nil, refused("there is no tool %q", name)
}

// readTable: the table's API name when a skill lets the agent read it
func (run *runState) readTable(name string) (string, error) {
	for _, skill := range run.skills {
		for _, table := range skill.ReadTables {
			if strings.EqualFold(table, name) {
				return table, nil
			}
		}
	}
	return "", refused("table %q is not one your skills may read", name)
}

// writeTable: the table's API name when a skill lets the agent write it
func (run *runState) writeTable(name string) (string, error) {
	for _, skill := range run.skills {
		for _, table := range skill.WriteTables {
			if strings.EqualFold(table, name) {
				return table, nil
			}
		}
	}
	return "", refused("table %q is not one your skills may create or change records in", name)
}

// routine: the routine in its stored form when a skill lets the agent run it
func (run *runState) routine(object string) (string, error) {
	for _, skill := range run.skills {
		for _, routine := range skill.Routines {
			if strings.EqualFold(routine, strings.TrimSpace(object)) {
				return routine, nil
			}
		}
	}
	return "", refused("%q is not a routine your skills may run", object)
}

func decode(input json.RawMessage, v any) error {
	err := json.Unmarshal(input, v)
	if err != nil {
		return refused("the tool's input is not valid: %v", err)
	}
	return nil
}

// apiError: a refused API call as the model sees it (the API's message)
func apiError(result apiResult) error {
	return toolError{result.errorText()}
}

func (run *runState) describeTable(input json.RawMessage) (any, error) {
	var in struct {
		Table string `json:"table"`
	}
	err := decode(input, &in)
	if err != nil {
		return nil, err
	}
	table, err := run.readTable(in.Table)
	if err != nil {
		return nil, err
	}
	schema, ok := handlers.OpenAPITableSchema(table)
	if !ok {
		return nil, refused("table %q does not exist", in.Table)
	}
	return schema, nil
}

func jsonParam(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func tablePath(table string) string {
	return "/api/tables/" + url.PathEscape(table)
}

func (run *runState) list(input json.RawMessage) (any, error) {
	var in struct {
		Table        string           `json:"table"`
		Filters      []map[string]any `json:"filters"`
		Search       string           `json:"search"`
		SearchFields []string         `json:"search_fields"`
		Fields       []string         `json:"fields"`
		SortBy       string           `json:"sort_by"`
		SortOrder    string           `json:"sort_order"`
		Limit        int              `json:"limit"`
	}
	err := decode(input, &in)
	if err != nil {
		return nil, err
	}
	table, err := run.readTable(in.Table)
	if err != nil {
		return nil, err
	}
	limit := in.Limit
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	query := url.Values{"compact": {"true"}, "limit": {strconv.Itoa(limit)}}
	if len(in.Filters) > 0 {
		query.Set("filters", jsonParam(in.Filters))
	}
	if in.Search != "" {
		query.Set("search", in.Search)
		query.Set("search_fields", jsonParam(in.SearchFields))
	}
	if len(in.Fields) > 0 {
		query.Set("fields", jsonParam(in.Fields))
	}
	if in.SortBy != "" {
		query.Set("sort_by", in.SortBy)
		query.Set("sort_order", in.SortOrder)
	}
	result, err := run.engine.call(run.sess, fasthttp.MethodGet, tablePath(table)+"/list", query, nil, nil)
	if err != nil {
		return nil, err
	}
	if !result.ok() {
		return nil, apiError(result)
	}
	return result.data(), nil
}

func (run *runState) card(input json.RawMessage) (any, error) {
	var in struct {
		Table  string   `json:"table"`
		Key    string   `json:"key"`
		Fields []string `json:"fields"`
	}
	err := decode(input, &in)
	if err != nil {
		return nil, err
	}
	table, err := run.readTable(in.Table)
	if err != nil {
		return nil, err
	}
	query := url.Values{"compact": {"true"}}
	if len(in.Fields) > 0 {
		query.Set("fields", jsonParam(in.Fields))
	}
	result, err := run.engine.call(run.sess, fasthttp.MethodGet, tablePath(table)+"/card/"+url.PathEscape(in.Key), query, nil, nil)
	if err != nil {
		return nil, err
	}
	if !result.ok() {
		return nil, apiError(result)
	}
	return result.data(), nil
}

// maxQuestions: a write call that asks more questions than this is refused
const maxQuestions = 5

// writeAnswer: a write's answer as the model sees it — the saved record, the notes, or the
// question GoEasyERP asks (nothing was saved)
func (run *runState) writeAnswer(result apiResult, answers []bool) (map[string]any, error) {
	if result.Question != "" {
		if len(answers) >= maxQuestions {
			return nil, refused("the call asked more than %d questions", maxQuestions)
		}
		return map[string]any{"question": result.Question, "answers_so_far": answers,
			"note": "nothing was saved; call again with answers (true Yes, false No) when you know the answer, else finish with needs_review"}, nil
	}
	if !result.ok() {
		return nil, apiError(result)
	}
	answer := map[string]any{"record": result.data()}
	if len(result.Notes) > 0 {
		answer["notes"] = result.Notes
	}
	return answer, nil
}

// recordKey: the record's key as the tools take it and its RecordID, from the record the API
// gave back
func recordKey(table string, data json.RawMessage) (string, string) {
	factory, ok := gtables.GetTableFactory(table)
	if !ok {
		return "", ""
	}
	var values map[string]any
	if json.Unmarshal(data, &values) != nil {
		return "", ""
	}
	rec := factory()
	rec.FromMap(values)
	described, ok := rec.(recordid.Described)
	if !ok {
		return "", ""
	}
	id, err := recordid.Format(described)
	if err != nil {
		return "", ""
	}
	return strings.Join(id.KeyValues(), ","), id.String()
}

// recordIDOf: the RecordID of a table's record given by its key text (key fields comma-separated
// in key order)
func recordIDOf(table, key string) string {
	factory, ok := gtables.GetTableFactory(table)
	if !ok {
		return ""
	}
	rec := factory()
	values := map[string]any{}
	parts := strings.Split(key, ",")
	i := 0
	for _, field := range rec.GetFields() {
		if !field.PrimaryKey {
			continue
		}
		if i >= len(parts) {
			return ""
		}
		values[field.Name] = parts[i]
		i++
	}
	if i != len(parts) {
		return ""
	}
	rec.FromMap(values)
	described, ok := rec.(recordid.Described)
	if !ok {
		return ""
	}
	id, err := recordid.Format(described)
	if err != nil {
		return ""
	}
	return id.String()
}

func (run *runState) insert(input json.RawMessage) (any, error) {
	var in struct {
		Table   string         `json:"table"`
		Values  map[string]any `json:"values"`
		Answers []bool         `json:"answers"`
	}
	err := decode(input, &in)
	if err != nil {
		return nil, err
	}
	table, err := run.writeTable(in.Table)
	if err != nil {
		return nil, err
	}
	if run.dryRun {
		run.dryRunKeys++
		run.wouldWrite = true
		key := fmt.Sprintf("DRYRUN-%d", run.dryRunKeys)
		run.records = append(run.records, tables.AIAgentRunRecord{Action: "would_insert", Text: table + " " + mustJSON(in.Values)})
		return map[string]any{"dry_run": true, "would": map[string]any{"insert": table, "values": in.Values}, "key": key}, nil
	}
	result, err := run.engine.call(run.sess, fasthttp.MethodPost, tablePath(table)+"/insert", nil, in.Values, in.Answers)
	if err != nil {
		return nil, err
	}
	answer, err := run.writeAnswer(result, in.Answers)
	if err != nil {
		return nil, err
	}
	if result.Question != "" {
		return answer, nil
	}
	key, id := recordKey(table, result.data())
	answer["key"] = key
	run.records = append(run.records, tables.AIAgentRunRecord{RecordID: id, Action: "insert"})
	if run.firstRecord == "" {
		run.firstRecord = id
	}
	return answer, nil
}

func (run *runState) modify(input json.RawMessage) (any, error) {
	var in struct {
		Table   string         `json:"table"`
		Key     string         `json:"key"`
		Values  map[string]any `json:"values"`
		Answers []bool         `json:"answers"`
	}
	err := decode(input, &in)
	if err != nil {
		return nil, err
	}
	table, err := run.writeTable(in.Table)
	if err != nil {
		return nil, err
	}
	if run.dryRun {
		run.wouldWrite = true
		run.records = append(run.records, tables.AIAgentRunRecord{RecordID: recordIDOf(table, in.Key), Action: "would_modify", Text: table + " " + in.Key + " " + mustJSON(in.Values)})
		return map[string]any{"dry_run": true, "would": map[string]any{"modify": table, "key": in.Key, "values": in.Values}}, nil
	}
	result, err := run.engine.call(run.sess, fasthttp.MethodPut, tablePath(table)+"/modify/"+url.PathEscape(in.Key), nil, in.Values, in.Answers)
	if err != nil {
		return nil, err
	}
	answer, err := run.writeAnswer(result, in.Answers)
	if err != nil {
		return nil, err
	}
	if result.Question != "" {
		return answer, nil
	}
	_, id := recordKey(table, result.data())
	if !run.recorded(id) {
		run.records = append(run.records, tables.AIAgentRunRecord{RecordID: id, Action: "modify"})
	}
	return answer, nil
}

// recorded: the run made or changed the record before
func (run *runState) recorded(id string) bool {
	for _, r := range run.records {
		if r.RecordID == id {
			return true
		}
	}
	return false
}

// jobWait: how long run and answer wait for a routine's next event
var jobWait = 60 * time.Second

func (run *runState) runObject(input json.RawMessage) (any, error) {
	var in struct {
		Object string         `json:"object"`
		Record map[string]any `json:"record"`
	}
	err := decode(input, &in)
	if err != nil {
		return nil, err
	}
	routine, err := run.routine(in.Object)
	if err != nil {
		return nil, err
	}
	if run.dryRun {
		run.wouldWrite = true
		run.records = append(run.records, tables.AIAgentRunRecord{Action: "would_run", Text: routine + " " + mustJSON(in.Record)})
		return map[string]any{"dry_run": true, "would": map[string]any{"run": routine, "record": in.Record}}, nil
	}
	body := map[string]any{"record": in.Record}
	kind, rest, _ := strings.Cut(routine, ":")
	switch kind {
	case "codeunit":
		id, _ := strconv.Atoi(rest)
		body["codeunit_id"] = id
	case "report":
		id, _ := strconv.Atoi(rest)
		body["report_id"] = id
	default:
		body["function"] = routine
	}
	result, err := run.engine.call(run.sess, fasthttp.MethodPost, "/api/jobs/start", nil, body, nil)
	if err != nil {
		return nil, err
	}
	if !result.ok() {
		return nil, apiError(result)
	}
	var started struct {
		JobID string `json:"job_id"`
	}
	data := result.data()
	_ = json.Unmarshal(data, &started)
	if started.JobID == "" {
		return map[string]any{"done": withoutFiles(data)}, nil
	}
	return run.follow(started.JobID)
}

// withoutFiles: a routine's result without the printouts and files (the model gets their size)
func withoutFiles(data json.RawMessage) any {
	var values map[string]any
	if json.Unmarshal(data, &values) != nil {
		return data
	}
	stripFiles(values)
	return values
}

func stripFiles(values map[string]any) {
	for _, name := range []string{"pdf", "file"} {
		text, ok := values[name].(string)
		if ok {
			values[name] = fmt.Sprintf("(%d bytes, not shown)", len(text)*3/4)
		}
	}
	if printouts, ok := values["printouts"].([]any); ok {
		values["printouts"] = fmt.Sprintf("(%d printouts, not shown)", len(printouts))
	}
	if inner, ok := values["data"].(map[string]any); ok {
		stripFiles(inner)
	}
}

// follow reads the job's events until it ends or waits for an answer (at most jobWait)
func (run *runState) follow(jobID string) (any, error) {
	dialog, ok := fcodeunits.GetJobRegistry().Get(jobID)
	if !ok {
		return nil, refused("routine %s is no longer running", jobID)
	}
	var notes []string
	timeout := time.After(jobWait)
	for {
		select {
		case event, open := <-dialog.Events():
			if !open {
				run.forgetJob(jobID)
				return map[string]any{"done": map[string]any{"notes": notes}}, nil
			}
			switch {
			case event.Completed && event.Error != "":
				run.forgetJob(jobID)
				return nil, toolError{event.Error}
			case event.Completed:
				run.forgetJob(jobID)
				data := map[string]any{}
				for name, value := range event.Data {
					data[name] = value
				}
				stripFiles(data)
				return map[string]any{"done": map[string]any{"message": event.Message, "data": data, "notes": notes}}, nil
			case event.EventType == "confirm", event.EventType == "request_input":
				run.waiting[jobID] = true
				return map[string]any{"waiting": map[string]any{"job_id": jobID, "confirm_id": event.ConfirmID,
					"event": event.EventType, "message": event.Message, "data": event.Data}, "notes": notes}, nil
			case event.EventType == "run_page":
				run.waiting[jobID] = true
				return map[string]any{"waiting": map[string]any{"job_id": jobID, "confirm_id": event.ConfirmID,
					"event": event.EventType, "page": run.pageRows(event.Data)}, "notes": notes}, nil
			case event.EventType == "notify" || event.Message != "" && event.EventType == "progress":
				if event.Message != "" {
					notes = append(notes, event.Message)
				}
			}
		case <-timeout:
			run.waiting[jobID] = true
			return map[string]any{"waiting": map[string]any{"job_id": jobID, "event": "still_running",
				"note": "the routine is still running; you cannot wait longer for it"}, "notes": notes}, nil
		}
	}
}

// pageRows: a page a routine opens for a pick — its source table's rows in the page's filters
// (up to 50, compact; only a table the agent may read)
func (run *runState) pageRows(data map[string]interface{}) map[string]any {
	page := map[string]any{"filters": data["filters"], "fixed_filters": data["fixed_filters"], "lookup_mode": data["lookup_mode"]}
	pageID, _ := data["page_id"].(int)
	definition, err := pages.GetRegistry().GetPage(pageID)
	if err != nil {
		return page
	}
	page["page"] = definition.Page.Name
	table, err := run.readTable(definition.Page.SourceTable)
	if err != nil {
		page["rows"] = "not shown: " + err.Error()
		return page
	}
	page["table"] = table
	filters := pageFilters(data["filters"])
	filters = append(filters, pageFilters(data["fixed_filters"])...)
	query := url.Values{"compact": {"true"}, "limit": {"50"}}
	if len(filters) > 0 {
		query.Set("filters", jsonParam(filters))
	}
	result, err := run.engine.call(run.sess, fasthttp.MethodGet, tablePath(table)+"/list", query, nil, nil)
	if err == nil && result.ok() {
		page["rows"] = result.data()
	}
	return page
}

// pageFilters: a run_page event's filters as the list API takes them ({field, expression})
func pageFilters(value any) []map[string]string {
	data, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var items []struct {
		Field      string `json:"field"`
		Expression string `json:"expression"`
		Value      any    `json:"value"`
	}
	if json.Unmarshal(data, &items) != nil {
		return nil
	}
	var filters []map[string]string
	for _, item := range items {
		expression := item.Expression
		if expression == "" && item.Value != nil {
			expression = fmt.Sprint(item.Value)
		}
		if item.Field != "" && expression != "" {
			filters = append(filters, map[string]string{"field": item.Field, "expression": expression})
		}
	}
	return filters
}

func (run *runState) forgetJob(jobID string) {
	delete(run.waiting, jobID)
	fcodeunits.GetJobRegistry().Remove(jobID)
}

// cancelWaitingJobs: the routines still waiting when the run ends are cancelled
func (run *runState) cancelWaitingJobs() {
	for jobID := range run.waiting {
		dialog, ok := fcodeunits.GetJobRegistry().Get(jobID)
		if ok {
			dialog.Cancel()
		}
		run.forgetJob(jobID)
	}
}

func (run *runState) answer(input json.RawMessage) (any, error) {
	var in struct {
		JobID     string            `json:"job_id"`
		ConfirmID string            `json:"confirm_id"`
		Response  bool              `json:"response"`
		Values    map[string]string `json:"values"`
	}
	err := decode(input, &in)
	if err != nil {
		return nil, err
	}
	if !run.waiting[in.JobID] {
		return nil, refused("no routine of yours waits with job_id %q", in.JobID)
	}
	body := map[string]any{"confirm_id": in.ConfirmID, "response": in.Response}
	if in.Values != nil {
		values := map[string]any{}
		for name, value := range in.Values {
			values[name] = value
		}
		body["values"] = values
	}
	result, err := run.engine.call(run.sess, fasthttp.MethodPost, "/api/jobs/"+url.PathEscape(in.JobID)+"/confirm", nil, body, nil)
	if err != nil {
		return nil, err
	}
	if !result.ok() {
		return nil, apiError(result)
	}
	return run.follow(in.JobID)
}

// sourceFile: the e-mail (which "email") or one of its files by name
func (run *runState) sourceFile(which string) (string, []byte, bool) {
	if strings.EqualFold(which, "email") {
		return run.input.RawName, run.input.Raw, len(run.input.Raw) > 0
	}
	for _, attachment := range run.input.Attachments {
		if strings.EqualFold(attachment.Name, which) {
			return attachment.Name, attachment.Data, true
		}
	}
	return "", nil, false
}

func (run *runState) attachSource(input json.RawMessage) (any, error) {
	var in struct {
		Table string `json:"table"`
		Key   string `json:"key"`
		Which string `json:"which"`
	}
	err := decode(input, &in)
	if err != nil {
		return nil, err
	}
	table, err := run.writeTable(in.Table)
	if err != nil {
		return nil, err
	}
	name, data, ok := run.sourceFile(in.Which)
	if !ok {
		return nil, refused("the e-mail has no file %q", in.Which)
	}
	id := recordIDOf(table, in.Key)
	if id == "" {
		return nil, refused("%q is not a key of table %s", in.Key, table)
	}
	if run.dryRun {
		run.wouldWrite = true
		return map[string]any{"dry_run": true, "would": map[string]any{"attach": name, "to": table + " " + in.Key}}, nil
	}
	return run.attach(id, name, data)
}

// attach puts a file on a record (Document Attachment), described by the e-mail it came from
func (run *runState) attach(recordID, name string, data []byte) (any, error) {
	if run.attached == nil {
		run.attached = map[string]bool{}
	}
	if run.attached[recordID+"\x00"+name] {
		return map[string]any{"attached": name, "note": "attached before"}, nil
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("record_id", recordID)
	description := fmt.Sprintf("E-mail from %s: %s", run.input.From, run.input.Subject)
	_ = form.WriteField("description", truncate(description, 250))
	part, err := form.CreateFormFile("file", name)
	if err != nil {
		return nil, err
	}
	_, _ = part.Write(data)
	_ = form.Close()
	result, err := run.engine.callRaw(run.sess, fasthttp.MethodPost, "/api/attachments", body.Bytes(), form.FormDataContentType())
	if err != nil {
		return nil, err
	}
	if !result.ok() {
		return nil, apiError(result)
	}
	run.attached[recordID+"\x00"+name] = true
	return map[string]any{"attached": name, "attachment": result.data()}, nil
}

// attachSourceToFirstRecord: the e-mail and its PDFs go onto the first record the run made, also
// when the model did not attach them
func (run *runState) attachSourceToFirstRecord() {
	if run.firstRecord == "" {
		return
	}
	if len(run.input.Raw) > 0 {
		_, err := run.attach(run.firstRecord, run.input.RawName, run.input.Raw)
		if err != nil {
			run.engineNote("the e-mail could not be attached: " + err.Error())
		}
	}
	for _, attachment := range run.input.Attachments {
		if attachment.MediaType != "application/pdf" || attachment.Name == run.input.RawName {
			continue
		}
		_, err := run.attach(run.firstRecord, attachment.Name, attachment.Data)
		if err != nil {
			run.engineNote("file " + attachment.Name + " could not be attached: " + err.Error())
		}
	}
}

func (run *runState) finish(input json.RawMessage) (any, error) {
	var in struct {
		Status         string   `json:"status"`
		Summary        string   `json:"summary"`
		PointsToReview []string `json:"points_to_review"`
	}
	err := decode(input, &in)
	if err != nil {
		return nil, err
	}
	if in.Status != "done" && in.Status != "needs_review" {
		return nil, refused("status must be done or needs_review")
	}
	run.finishCalled = true
	run.finishStatus = in.Status
	run.summary = truncate(in.Summary, 2048)
	for _, point := range in.PointsToReview {
		point = strings.TrimSpace(point)
		if point != "" {
			run.points = append(run.points, point)
		}
	}
	run.finished = true
	return map[string]any{"finished": true}, nil
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

// engineNote: a line of the engine in the conversation
func (run *runState) engineNote(text string) {
	run.conversation = append(run.conversation, tables.AIConversationEntry{Turn: run.turn, At: time.Now(), Kind: tables.AIConversationEngine, Text: text})
}

// logResponse puts the model's text of a turn into the conversation (with the turn's usage)
func (run *runState) logResponse(response llm.Response, usage llm.Usage) {
	var texts []string
	for _, block := range response.Content {
		if block.Type == llm.BlockText && strings.TrimSpace(block.Text) != "" {
			texts = append(texts, block.Text)
		}
	}
	run.conversation = append(run.conversation, tables.AIConversationEntry{
		Turn: run.turn, At: time.Now(), Kind: tables.AIConversationText, Text: strings.Join(texts, "\n"),
		InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens,
		CacheReadTokens: usage.CacheReadTokens, CacheWriteTokens: usage.CacheWriteTokens, Model: response.Model,
	})
}
