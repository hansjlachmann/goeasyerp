package handlers

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/reports"
	fapps "github.com/hansjlachmann/goeasyerp/backend/foundation/apps"
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/extensions"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/functions"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/i18n"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
)

// The routines in the API description: the job API (/api/jobs) the pages run routines, reports
// and page functions through, with the routines, reports and functions the caller may run —
// Execute on a routine or report, Modify on a function's table (a print function: Read), the
// functions of the described tables only. Described only when the caller may run something.

// openAPIRoutine is a routine or report the caller may run
type openAPIRoutine struct {
	id      int
	name    string
	table   string // the table its record comes from ("" none)
	printed bool   // a report printed with a layout (its answer holds a PDF)
}

// openAPIRoutines: the routines (codeunits) the caller may execute
func openAPIRoutines(sess *session.Session) []openAPIRoutine {
	var list []openAPIRoutine
	for id, name := range codeunits.List() {
		if !sess.CanExecute(session.ObjectCodeunit, id) || !extensions.ObjectEnabled(fapps.Codeunit, id) {
			continue
		}
		caption := i18n.GetInstance().Translate(fmt.Sprintf("codeunits.%d.caption", id), openAPILanguage)
		if caption == fmt.Sprintf("codeunits.%d.caption", id) {
			caption = name
		}
		factory, _ := codeunits.Get(id)
		list = append(list, openAPIRoutine{id: id, name: caption, table: routineSourceTable(factory)})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].id < list[j].id })
	return list
}

// openAPIReports: the reports the caller may execute
func openAPIReports(sess *session.Session) []openAPIRoutine {
	var list []openAPIRoutine
	for id := range reports.List() {
		if !sess.CanExecute(session.ObjectReport, id) || !extensions.ObjectEnabled(fapps.Report, id) {
			continue
		}
		factory, _ := reports.CodeunitFactory(id)
		list = append(list, openAPIRoutine{
			id:      id,
			name:    reports.Caption(id, openAPILanguage),
			table:   routineSourceTable(factory),
			printed: reports.Printed(id),
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].id < list[j].id })
	return list
}

// routineSourceTable: the table a routine's record comes from (made without a database: a
// routine only keeps it)
func routineSourceTable(factory fcodeunits.Factory) (table string) {
	if factory == nil {
		return ""
	}
	defer func() {
		if recover() != nil {
			table = ""
		}
	}()
	return factory(nil, "", database.DBTypeSQLite).SourceTable()
}

// openAPIFunction is a page function the caller may run
type openAPIFunction struct {
	call   string // its run_object text, without arguments
	table  string // the table of its record
	params []string
}

// openAPIFunctions: the functions on the described tables the caller may run (a field's "…"
// AssistEdit functions are left out: they work on the record as a page has it)
func openAPIFunctions(sess *session.Session, tableNames []string) []openAPIFunction {
	described := map[string]bool{}
	for _, name := range tableNames {
		described[strings.ToLower(name)] = true
	}
	var list []openAPIFunction
	for _, fn := range functions.All() {
		if fn.AssistEdit || !described[strings.ToLower(fn.Table)] {
			continue
		}
		call := fn.ObjectType + ":" + fn.Object + "." + fn.Name
		if runPermissionError(sess, 0, 0, call, openAPILanguage) != nil {
			continue
		}
		list = append(list, openAPIFunction{call: call, table: fn.Table, params: fn.Fn.Params})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].call < list[j].call })
	return list
}

// addJobPaths adds the job API to the document when the caller may run something
func addJobPaths(paths, schemas map[string]any, sess *session.Session, tableNames []string) bool {
	routines := openAPIRoutines(sess)
	reportList := openAPIReports(sess)
	fns := openAPIFunctions(sess, tableNames)
	if len(routines) == 0 && len(reportList) == 0 && len(fns) == 0 {
		return false
	}

	start := map[string]any{
		"record": map[string]any{
			"type":                 "object",
			"additionalProperties": true,
			"description": "The record to run on, by its primary key fields ({\"document_type\": 2, \"no\": \"PINV000003\"}). " +
				"The routine reads the stored record; other fields sent are ignored. A key that is not stored gives a blank record with only the key (a routine on an empty journal).",
		},
		"selection": map[string]any{
			"type":        "object",
			"description": "Several records of the record's table to work on (classic SetSelectionFilter): their keys (composite keys comma-joined), or all: every record in filters.",
			"properties": map[string]any{
				"keys": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 1000},
				"all":  map[string]any{"type": "boolean"},
			},
		},
		"filters": map[string]any{
			"type":        "array",
			"description": "Filters on the record's table the routine works within (as a list's filters), expressions as in the table API's filters.",
			"items": map[string]any{
				"type":     "object",
				"required": []string{"field", "expression"},
				"properties": map[string]any{
					"field":      map[string]any{"type": "string"},
					"expression": map[string]any{"type": "string"},
				},
			},
		},
		"fixed_filters": map[string]any{
			"type":        "array",
			"description": "Filters the routine cannot remove (filter group 2): a field and one value, or with expression: true a filter expression.",
			"items": map[string]any{
				"type":     "object",
				"required": []string{"field", "value"},
				"properties": map[string]any{
					"field":      map[string]any{"type": "string"},
					"value":      map[string]any{},
					"expression": map[string]any{"type": "boolean"},
				},
			},
		},
	}
	var choices []any
	if len(routines) > 0 {
		ids := make([]any, len(routines))
		names := make([]string, len(routines))
		lines := make([]string, len(routines))
		for i, r := range routines {
			ids[i], names[i] = r.id, r.name
			lines[i] = fmt.Sprintf("- %d %s%s", r.id, r.name, recordText(r.table))
		}
		start["codeunit_id"] = map[string]any{
			"type": "integer", "enum": ids, "x-enum-varnames": names,
			"description": "A routine the caller may run (Execute permission):\n" + strings.Join(lines, "\n"),
		}
		choices = append(choices, map[string]any{"required": []string{"codeunit_id"}})
	}
	if len(reportList) > 0 {
		ids := make([]any, len(reportList))
		names := make([]string, len(reportList))
		lines := make([]string, len(reportList))
		for i, r := range reportList {
			ids[i], names[i] = r.id, r.name
			kind := ""
			if r.printed {
				kind = " — printed (PDF)"
			}
			lines[i] = fmt.Sprintf("- %d %s%s%s", r.id, r.name, kind, recordText(r.table))
		}
		start["report_id"] = map[string]any{
			"type": "integer", "enum": ids, "x-enum-varnames": names,
			"description": "A report the caller may run (Execute permission). Its request page comes as a request_input event:\n" + strings.Join(lines, "\n"),
		}
		choices = append(choices, map[string]any{"required": []string{"report_id"}})
	}
	if len(fns) > 0 {
		var plain []any
		var withArgs, lines []string
		for _, f := range fns {
			text := f.call
			if len(f.params) > 0 {
				text += "(" + strings.Join(f.params, ", ") + ")"
				withArgs = append(withArgs, regexp.QuoteMeta(f.call))
			} else {
				plain = append(plain, f.call)
			}
			lines = append(lines, "- "+text)
		}
		var forms []any
		if len(plain) > 0 {
			forms = append(forms, map[string]any{"enum": plain})
		}
		if len(withArgs) > 0 {
			forms = append(forms, map[string]any{"pattern": `^(` + strings.Join(withArgs, "|") + `)\(.*\)$`})
		}
		start["function"] = map[string]any{
			"type":  "string",
			"anyOf": forms,
			"description": "A function of a page, run on the record of its table (Modify permission on the table; a print function: Read). " +
				"Arguments in parentheses: whole numbers, decimals, true/false or quoted text, e.g. table:Sales_Line.ItemAvailability(0):\n" + strings.Join(lines, "\n"),
		}
		choices = append(choices, map[string]any{"required": []string{"function"}})
	}
	schemas["JobStart"] = map[string]any{
		"type":        "object",
		"description": "What to run: exactly one of codeunit_id, report_id and function.",
		"properties":  start,
		"oneOf":       choices,
	}
	schemas["JobResult"] = map[string]any{
		"type":        "object",
		"description": "A run that ended within 2 seconds without asking anything: its result.",
		"required":    []string{"success", "message"},
		"properties": map[string]any{
			"success": map[string]any{"type": "boolean"},
			"message": map[string]any{"type": "string", "description": "The routine's message (in the user's language)"},
			"data":    map[string]any{"type": "object", "additionalProperties": true, "description": jobDataText},
			"dialog":  jobDialogSchema(),
			"refresh": map[string]any{"type": "boolean", "description": "The routine changed the record (a page would reload it)"},
		},
	}
	schemas["JobStarted"] = map[string]any{
		"type":        "object",
		"description": "A run that asks something, shows progress or takes longer: follow it on GET /api/jobs/{id}/events.",
		"required":    []string{"job_id"},
		"properties":  map[string]any{"job_id": map[string]any{"type": "string"}},
	}
	schemas["JobEvent"] = jobEventSchema()
	schemas["JobAnswer"] = map[string]any{
		"type":     "object",
		"required": []string{"confirm_id"},
		"properties": map[string]any{
			"confirm_id": map[string]any{"type": "string", "description": "The confirm_id of the confirm or request_input event answered"},
			"response":   map[string]any{"type": "boolean", "description": "The answer to a confirm event: true Yes, false No"},
			"values": map[string]any{
				"type":                 "object",
				"additionalProperties": map[string]any{"type": []string{"string", "number", "boolean", "null"}},
				"description": "The answer to a request_input event: a value per field name (dates YYYY-MM-DD, options by their number from 1, true/false, an upload field its upload_id), " +
					"a data item's filters as \"filters:<data item>\": a JSON array [{\"field\": …, \"expression\": …}], a printed report's output as \"_output\": \"pdf\". " +
					"A request without fields is answered {\"_ok\": \"1\"}; {} cancels. A run_page event is answered {\"action\": \"LookupCancel\"}.",
			},
		},
	}

	jobID := map[string]any{"name": "id", "in": "path", "required": true, "description": "The job_id of POST /api/jobs/start", "schema": map[string]any{"type": "string"}}
	notFound := func() map[string]any {
		return jsonResponse("No such job running for this user and company", map[string]any{"$ref": "#/components/schemas/Error"})
	}
	ref := func(name string) map[string]any { return map[string]any{"$ref": "#/components/schemas/" + name} }
	tags := []string{"Routines"}

	paths["/api/jobs/start"] = map[string]any{"post": map[string]any{
		"operationId": "startJob",
		"tags":        tags,
		"summary":     "Run a routine, a report or a page function",
		"description": "Runs as the caller, with the caller's permissions. A run that ends within 2 seconds without asking anything answers with its result; " +
			"otherwise with a job_id to follow on GET /api/jobs/{id}/events and to answer on POST /api/jobs/{id}/confirm. At most a few runs of one user at once (429).",
		"requestBody": map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": ref("JobStart")}}},
		"responses": map[string]any{
			"200": jsonResponse("The result, or the job to follow", envelope(map[string]any{"oneOf": []any{ref("JobResult"), ref("JobStarted")}})),
			"400": refResponse("BadRequest"),
			"401": refResponse("Unauthorized"),
			"403": jsonResponse("The caller may not run it (Execute permission, Modify on a function's table), or its app is disabled", ref("Error")),
			"404": jsonResponse("No such routine, report or function, or no such record for a function", ref("Error")),
			"429": jsonResponse("Too many requests, or too many runs of the user at once", ref("Error")),
			"500": jsonResponse("The routine stopped with an error (the message says why); nothing it did in its transaction is saved", ref("Error")),
		},
	}}
	paths["/api/jobs/{id}/events"] = map[string]any{"get": map[string]any{
		"operationId": "getJobEvents",
		"tags":        tags,
		"summary":     "Follow a job: its events as Server-Sent Events",
		"description": "A text/event-stream: first `event: connected`, then `event: progress` events whose data is a JobEvent (JSON), " +
			"keep-alive comments every 15 seconds, and `event: close` when the job has ended. The stream ends after the event with completed: true. " +
			"Events sent before the stream was opened are kept (up to 100). Answer confirm and request_input events on POST /api/jobs/{id}/confirm — unanswered, a question is No after 5 minutes.",
		"parameters": []any{jobID},
		"responses": map[string]any{
			"200": map[string]any{
				"description": "The events; the data of each progress event is a JobEvent",
				"content":     map[string]any{"text/event-stream": map[string]any{"schema": map[string]any{"type": "string"}}},
			},
			"401": refResponse("Unauthorized"),
			"404": notFound(),
		},
	}}
	paths["/api/jobs/{id}/confirm"] = map[string]any{"post": map[string]any{
		"operationId": "answerJob",
		"tags":        tags,
		"summary":     "Answer a question (confirm) or a request page (request_input) of a job",
		"parameters":  []any{jobID},
		"requestBody": map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": ref("JobAnswer")}}},
		"responses": map[string]any{
			"200": jsonResponse("Taken", envelope(map[string]any{"type": "object", "properties": map[string]any{"acknowledged": map[string]any{"type": "boolean"}}})),
			"400": jsonResponse("No question or request with that confirm_id is waiting", ref("Error")),
			"401": refResponse("Unauthorized"),
			"404": notFound(),
		},
	}}
	paths["/api/jobs/{id}/cancel"] = map[string]any{"post": map[string]any{
		"operationId": "cancelJob",
		"tags":        tags,
		"summary":     "Cancel a job",
		"parameters":  []any{jobID},
		"responses": map[string]any{
			"200": jsonResponse("Cancelled", envelope(map[string]any{"type": "object", "properties": map[string]any{"cancelled": map[string]any{"type": "boolean"}}})),
			"401": refResponse("Unauthorized"),
			"404": notFound(),
		},
	}}
	paths["/api/jobs/{id}/uploads"] = map[string]any{"post": map[string]any{
		"operationId": "startJobUpload",
		"tags":        tags,
		"summary":     "Start uploading a file for an upload field of a waiting request_input",
		"parameters":  []any{jobID},
		"requestBody": map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": map[string]any{
			"type":     "object",
			"required": []string{"field", "name", "size"},
			"properties": map[string]any{
				"field": map[string]any{"type": "string", "description": "The upload field's name"},
				"name":  map[string]any{"type": "string", "description": "The file's name"},
				"size":  map[string]any{"type": "integer", "description": "The file's size in bytes (at most the field's max_size)"},
			},
		}}}},
		"responses": map[string]any{
			"200": jsonResponse("Send the file in pieces of at most piece_size bytes; answer the field with upload_id once all is sent", envelope(map[string]any{
				"type": "object",
				"properties": map[string]any{
					"upload_id":  map[string]any{"type": "string"},
					"piece_size": map[string]any{"type": "integer"},
				},
			})),
			"400": jsonResponse("No upload field of a waiting request", ref("Error")),
			"401": refResponse("Unauthorized"),
			"404": notFound(),
			"413": jsonResponse("Larger than the field takes", ref("Error")),
		},
	}}
	paths["/api/jobs/{id}/uploads/{upload}"] = map[string]any{"put": map[string]any{
		"operationId": "appendJobUpload",
		"tags":        tags,
		"summary":     "Send the next piece of an upload",
		"parameters": []any{
			jobID,
			map[string]any{"name": "upload", "in": "path", "required": true, "description": "The upload_id", "schema": map[string]any{"type": "string"}},
			map[string]any{"name": "offset", "in": "query", "required": true, "description": "The bytes sent so far", "schema": map[string]any{"type": "integer", "minimum": 0}},
		},
		"requestBody": map[string]any{"required": true, "content": map[string]any{"application/octet-stream": map[string]any{"schema": map[string]any{"type": "string", "contentMediaType": "application/octet-stream"}}}},
		"responses": map[string]any{
			"200": jsonResponse("The bytes received so far", envelope(map[string]any{"type": "object", "properties": map[string]any{"received": map[string]any{"type": "integer"}}})),
			"400": refResponse("BadRequest"),
			"401": refResponse("Unauthorized"),
			"404": notFound(),
			"409": jsonResponse("offset is not where the file received so far ends", ref("Error")),
			"413": jsonResponse("Larger than the field takes", ref("Error")),
		},
	}}
	return true
}

func recordText(table string) string {
	if table == "" {
		return ""
	}
	return " — record: " + table
}

const jobDataText = "What the routine gives back: a printed report's pdf (base64), filename and output; a file it wrote (file, base64, and filename); " +
	"printouts (more printed documents, each {pdf, filename, output}); open_page (a page it would open afterwards: page_id, key)."

func jobDialogSchema() map[string]any {
	return map[string]any{
		"type":        "object",
		"description": "The routine's closing message box",
		"properties": map[string]any{
			"title":   map[string]any{"type": "string"},
			"message": map[string]any{"type": "string"},
			"type":    map[string]any{"type": "string", "description": "info, success, warning or error"},
		},
	}
}

// jobEventSchema: the data of a job's progress event (fcodeunits.ProgressEvent as GetJobEvents
// sends it)
func jobEventSchema() map[string]any {
	types := []string{"", "progress", "confirm", "request_input", "notify", "hyperlink", "run_page", "cancelled"}
	enum := make([]any, len(types))
	for i, t := range types {
		enum[i] = t
	}
	return map[string]any{
		"type":     "object",
		"required": []string{"job_id", "completed", "timestamp"},
		"properties": map[string]any{
			"job_id": map[string]any{"type": "string"},
			"event_type": map[string]any{"type": "string", "enum": enum, "description": "What happened:\n" +
				"- \"\" or progress: progress (field, value 0–10000 or a text in message);\n" +
				"- confirm: a question (message) — answer with confirm_id and response;\n" +
				"- request_input: a request page (message the title; data.fields: name, label, type date/text/multiline/number/option/bool/file/upload, required, default, options; " +
				"data.data_items: filters per data item; data.printed: a printed report) — answer with confirm_id and values;\n" +
				"- notify: a note to the user (message);\n" +
				"- hyperlink: an address to open (message);\n" +
				"- run_page: the routine opens a page (data.page_id …) and waits — answer with values {\"action\": \"LookupCancel\"};\n" +
				"- cancelled: the job was cancelled.\n" +
				"The last event has completed: true — with error (and error_details) when it failed, else its message and data."},
			"field":         map[string]any{"type": "integer"},
			"value":         map[string]any{"type": "integer"},
			"message":       map[string]any{"type": "string"},
			"completed":     map[string]any{"type": "boolean"},
			"error":         map[string]any{"type": "string"},
			"error_details": map[string]any{"type": "object", "additionalProperties": true, "description": "What lies behind the error (e.g. the G/L entries of a posting that does not balance)"},
			"timestamp":     map[string]any{"type": "integer", "description": "Milliseconds since 1970"},
			"confirm_id":    map[string]any{"type": "string"},
			"data":          map[string]any{"type": "object", "additionalProperties": true, "description": "The event's data; on the last event the result: " + jobDataText + " A closing message box comes as dialog."},
		},
	}
}
