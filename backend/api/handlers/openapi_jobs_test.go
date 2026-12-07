package handlers

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/gofiber/fiber/v2"

	"github.com/hansjlachmann/goeasyerp/backend/business-logic/codeunits"
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
)

// jobStartProperty: a property of the JobStart schema (nil when the caller may run none)
func jobStartProperty(t *testing.T, doc *openapi3.T, name string) *openapi3.Schema {
	t.Helper()
	start := doc.Components.Schemas["JobStart"]
	if start == nil || start.Value == nil {
		t.Fatal("no JobStart schema")
	}
	p := start.Value.Properties[name]
	if p == nil {
		return nil
	}
	return p.Value
}

func enumInts(s *openapi3.Schema) []int {
	var ids []int
	for _, v := range s.Enum {
		switch x := v.(type) {
		case float64:
			ids = append(ids, int(x))
		case int:
			ids = append(ids, x)
		}
	}
	return ids
}

// A SUPER user gets the job addresses with every routine and report, a report's description
// says whether it prints, and the functions of the described tables
func TestOpenAPIRoutines(t *testing.T) {
	code, body := getOpenAPI(t, superSession(), "?tables=Purchase_Header")
	if code != 200 {
		t.Fatalf("status %d: %s", code, body)
	}
	doc := loadOpenAPI(t, body)
	for _, path := range []string{"/api/jobs/start", "/api/jobs/{id}/events", "/api/jobs/{id}/confirm", "/api/jobs/{id}/cancel", "/api/jobs/{id}/uploads", "/api/jobs/{id}/uploads/{upload}"} {
		if doc.Paths.Value(path) == nil {
			t.Errorf("%s is not described", path)
		}
	}
	routines := jobStartProperty(t, doc, "codeunit_id")
	if routines == nil || !slices.Contains(enumInts(routines), 91) || !strings.Contains(routines.Description, "91 Purch.-Post (Yes/No) — record: Purchase_Header") {
		t.Errorf("routine 91 is not offered with its record: %+v", routines)
	}
	reportIDs := jobStartProperty(t, doc, "report_id")
	if reportIDs == nil || !slices.Contains(enumInts(reportIDs), 406) || !strings.Contains(reportIDs.Description, "406 Purchase - Invoice — printed (PDF)") {
		t.Errorf("report 406 is not offered as printed: %v", reportIDs)
	}
	fn := jobStartProperty(t, doc, "function")
	if fn == nil || !strings.Contains(fn.Description, "table:Purchase_Header.PreviewPosting") {
		t.Fatalf("the functions of Purchase_Header are not offered: %v", fn)
	}
	if strings.Contains(fn.Description, "table:Sales_Header.") {
		t.Error("a function of a table not described is offered")
	}
	start := doc.Components.Schemas["JobStart"].Value
	if err := start.VisitJSON(map[string]any{"function": "table:Purchase_Header.PreviewPosting", "record": map[string]any{"document_type": 2, "no": "X"}}, openapi3.EnableJSONSchema2020()); err != nil {
		t.Errorf("a function run does not fit JobStart: %v", err)
	}
	if err := start.VisitJSON(map[string]any{"function": "table:Sales_Header.PreviewPosting"}, openapi3.EnableJSONSchema2020()); err == nil {
		t.Error("JobStart takes a function of a table not described")
	}
	if err := start.VisitJSON(map[string]any{"codeunit_id": 91, "report_id": 406}, openapi3.EnableJSONSchema2020()); err == nil {
		t.Error("JobStart takes a routine and a report at once")
	}
}

// A user sees only what the user may run: Execute on routine 91 and read/modify on
// Purchase_Header give routine 91 and Purchase_Header's functions, no reports; a reader without
// Execute or Modify gets no job addresses
func TestOpenAPIRoutinesOnlyWhatTheCallerMay(t *testing.T) {
	poster := &session.Session{UserID: "POSTER", Language: "en-US"}
	poster.SetPermissions(true, false, map[string]session.TablePermission{
		"PURCHASE_HEADER": {Read: true, Modify: true},
		"VENDOR":          {Read: true},
		"CODEUNIT 91":     {Execute: true},
	})
	code, body := getOpenAPI(t, poster, "")
	if code != 200 {
		t.Fatalf("status %d: %s", code, body)
	}
	doc := loadOpenAPI(t, body)
	if ids := enumInts(jobStartProperty(t, doc, "codeunit_id")); !slices.Equal(ids, []int{91}) {
		t.Errorf("routines %v, want only 91", ids)
	}
	if jobStartProperty(t, doc, "report_id") != nil {
		t.Error("reports offered without Execute permission")
	}
	fn := jobStartProperty(t, doc, "function")
	if fn == nil || !strings.Contains(fn.Description, "table:Purchase_Header.PreviewPosting") {
		t.Errorf("Purchase_Header's functions are missing: %v", fn)
	}
	if strings.Contains(fn.Description, "table:Vendor.") {
		t.Error("a function of a table the user may only read is offered")
	}

	reader := &session.Session{UserID: "CLERK", Language: "en-US"}
	reader.SetPermissions(true, false, map[string]session.TablePermission{"VENDOR": {Read: true}})
	_, body = getOpenAPI(t, reader, "")
	doc = loadOpenAPI(t, body)
	if doc.Paths.Value("/api/jobs/start") != nil || doc.Components.Schemas["JobStart"] != nil {
		t.Error("a user who may run nothing gets the job addresses")
	}
}

// askCodeunit asks a question and sends a note while openAPIAskQuestion is set, else answers at once
type askCodeunit struct{}

func (askCodeunit) ID() int             { return 99980 }
func (askCodeunit) Name() string        { return "openapi-ask-test" }
func (askCodeunit) SourceTable() string { return "" }
func (askCodeunit) UsesProgress() bool  { return false }
func (askCodeunit) Run(record interface{}) (fcodeunits.Result, error) {
	if fcodeunits.GetCurrentDialog() != nil && openAPIAskQuestion.Load() {
		if !fcodeunits.Confirm("Post the invoice?") {
			return fcodeunits.Result{Success: true, Message: "not posted"}, nil
		}
		fcodeunits.Notify("a note")
		return fcodeunits.Result{Success: true, Message: "posted"}, nil
	}
	return fcodeunits.Result{Success: true, Message: "done", Refresh: true}, nil
}

var (
	openAPIAskOnce     sync.Once
	openAPIAskQuestion atomic.Bool
)

// The job API's real answers fit the description: the result of a quick run, the job of one
// that asks, its events on the stream, and the answer to its question
func TestOpenAPIJobAnswersFitTheirSchemas(t *testing.T) {
	openAPIAskOnce.Do(func() {
		codeunits.Register(99980, "openapi-ask-test", func(database.Executor, string, database.DBType) fcodeunits.Codeunit {
			return askCodeunit{}
		})
	})
	_, body := getOpenAPI(t, superSession(), "?tables=Vendor")
	doc := loadOpenAPI(t, body)
	schema := func(name string) *openapi3.Schema { return doc.Components.Schemas[name].Value }
	fits := func(what, name string, v any) {
		t.Helper()
		if err := schema(name).VisitJSON(v, openapi3.EnableJSONSchema2020()); err != nil {
			t.Errorf("%s does not fit %s: %v\n%v", what, name, err, v)
		}
	}
	startAnswer := doc.Paths.Value("/api/jobs/start").Post.Responses.Value("200").Value.Content["application/json"].Schema.Value

	db, err := sql.Open("sqlite3", "file:"+t.Name()+"?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("session", &session.Session{UserID: "OPENAPITEST", IsSuper: true, HasRoles: true, Company: "TEST", Language: "en-US"})
		return c.Next()
	})
	h := NewJobsHandlerWithDBType(db, database.DBTypeSQLite)
	app.Post("/api/jobs/start", h.StartJob)
	app.Get("/api/jobs/:id/events", h.GetJobEvents)
	app.Post("/api/jobs/:id/confirm", h.RespondToConfirm)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = app.Listener(ln) }()
	t.Cleanup(func() { _ = app.Shutdown() })
	base := "http://" + ln.Addr().String()
	post := func(path, body string) map[string]any {
		t.Helper()
		resp, err := http.Post(base+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || resp.StatusCode != 200 {
			t.Fatalf("POST %s: %d %v %v", path, resp.StatusCode, out, err)
		}
		return out
	}

	// a quick run: its result
	quick := post("/api/jobs/start", `{"codeunit_id":99980,"record":{}}`)
	if err := startAnswer.VisitJSON(quick, openapi3.EnableJSONSchema2020()); err != nil {
		t.Errorf("a quick run's answer does not fit: %v\n%v", err, quick)
	}
	fits("a quick run's result", "JobResult", quick["data"])

	// a run that asks: its job, then its events on the stream
	openAPIAskQuestion.Store(true)
	t.Cleanup(func() { openAPIAskQuestion.Store(false) })
	started := post("/api/jobs/start", `{"codeunit_id":99980,"record":{}}`)
	if err := startAnswer.VisitJSON(started, openapi3.EnableJSONSchema2020()); err != nil {
		t.Errorf("a job's answer does not fit: %v\n%v", err, started)
	}
	fits("a started job", "JobStarted", started["data"])
	jobID, _ := started["data"].(map[string]any)["job_id"].(string)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", base+"/api/jobs/"+jobID+"/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Errorf("events Content-Type %q", ct)
	}
	var types []string
	scanner := bufio.NewScanner(resp.Body)
	event := ""
	for scanner.Scan() {
		line := scanner.Text()
		if name, ok := strings.CutPrefix(line, "event: "); ok {
			event = name
			continue
		}
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok || event != "progress" {
			continue
		}
		var ev map[string]any
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			t.Fatal(err)
		}
		fits("an event", "JobEvent", ev)
		kind, _ := ev["event_type"].(string)
		types = append(types, kind)
		if kind == "confirm" {
			answer := fmt.Sprintf(`{"confirm_id":%q,"response":true}`, ev["confirm_id"])
			var a map[string]any
			_ = json.Unmarshal([]byte(answer), &a)
			fits("the answer", "JobAnswer", a)
			post("/api/jobs/"+jobID+"/confirm", answer)
		}
		if ev["completed"] == true {
			if ev["message"] != "posted" {
				t.Errorf("last event %v", ev)
			}
			break
		}
	}
	if !slices.Contains(types, "confirm") || !slices.Contains(types, "notify") {
		t.Errorf("events %v, want a confirm and a notify", types)
	}
}
