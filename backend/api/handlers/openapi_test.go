package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/gofiber/fiber/v2"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
)

// getOpenAPI asks GET /api/openapi.json as the session's user; query: the ?… part
func getOpenAPI(t *testing.T, sess *session.Session, query string) (int, []byte) {
	t.Helper()
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		if sess != nil {
			c.Locals("session", sess)
		}
		return c.Next()
	})
	app.Get("/api/openapi.json", NewOpenAPIHandler("0.1.212").GetOpenAPI)
	resp, err := app.Test(httptest.NewRequest("GET", "/api/openapi.json"+query, nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body
}

// loadOpenAPI parses and validates the document as OpenAPI 3.1
func loadOpenAPI(t *testing.T, body []byte) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData(body)
	if err != nil {
		t.Fatalf("not an OpenAPI document: %v", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("the document is not valid OpenAPI: %v", err)
	}
	if doc.OpenAPI != "3.1.0" {
		t.Errorf("openapi = %q, want 3.1.0", doc.OpenAPI)
	}
	return doc
}

func superSession() *session.Session {
	s := &session.Session{UserID: "ADMIN", Language: "nb-NO"}
	s.SetPermissions(true, true, nil)
	return s
}

// The description of every table for a SUPER user is valid OpenAPI 3.1, in English whatever the
// user's language, and describes the fields as the API sends them
func TestOpenAPIDocument(t *testing.T) {
	if code, _ := getOpenAPI(t, nil, ""); code != fiber.StatusUnauthorized {
		t.Errorf("without a session: %d, want 401", code)
	}

	code, body := getOpenAPI(t, superSession(), "")
	if code != 200 {
		t.Fatalf("status %d: %s", code, body)
	}
	doc := loadOpenAPI(t, body)
	if doc.Info.Version != "0.1.212" {
		t.Errorf("info.version = %q", doc.Info.Version)
	}

	schemas := doc.Components.Schemas
	vendor := schemas["Vendor"]
	if vendor == nil || vendor.Value == nil {
		t.Fatal("no Vendor schema")
	}
	if vendor.Value.Title != "Vendor" {
		t.Errorf("Vendor title %q, want the English caption", vendor.Value.Title)
	}
	no := vendor.Value.Properties["no"].Value
	if !no.Type.Is("string") || no.MaxLength == nil || *no.MaxLength != 20 {
		t.Errorf("Vendor.no: %+v", no)
	}
	if !strings.Contains(no.Description, "primary key") {
		t.Errorf("Vendor.no does not say it is the key: %q", no.Description)
	}
	balance := vendor.Value.Properties["balance_lcy"].Value
	if !balance.ReadOnly || !balance.Type.Is("string") {
		t.Errorf("a FlowField is read-only, a decimal sent as text: %+v", balance)
	}

	header := schemas["Purchase_Header"].Value
	docType := header.Properties["document_type"].Value
	if !docType.Type.Is("integer") || len(docType.Enum) < 5 {
		t.Errorf("an option is an integer with its values: %+v", docType)
	}
	if !strings.Contains(docType.Description, "1 Order") {
		t.Errorf("the option values are not named: %q", docType.Description)
	}
	if !header.Properties["posting_date"].Value.Type.Is("string") {
		t.Error("a date is a string")
	}

	// a sensitive field never appears; a masked one says it is never sent back
	if _, ok := schemas["User"].Value.Properties["password_hash"]; ok {
		t.Error("User.password_hash is sensitive and must not be described")
	}
	smtpPassword := schemas["SMTP_Setup"].Value.Properties["password"].Value
	if !strings.Contains(smtpPassword.Description, "never sent back") {
		t.Errorf("SMTP_Setup.password: %q", smtpPassword.Description)
	}

	// the addresses: list/card/insert/modify/delete; a setup table without key; posted tables
	// neither inserted nor deleted
	for path, methods := range map[string][]string{
		"/api/tables/Vendor/list":                 {"get"},
		"/api/tables/Vendor/card/{key}":           {"get"},
		"/api/tables/Vendor/insert":               {"post"},
		"/api/tables/Vendor/modify/{key}":         {"put"},
		"/api/tables/Vendor/delete/{key}":         {"delete"},
		"/api/tables/General_Ledger_Setup/card":   {"get"},
		"/api/tables/General_Ledger_Setup/modify": {"put"},
		"/api/tables/G_L_Entry/modify/{key}":      {"put"},
	} {
		item := doc.Paths.Value(path)
		if item == nil {
			t.Errorf("%s is not described", path)
			continue
		}
		for _, m := range methods {
			if item.GetOperation(strings.ToUpper(m)) == nil {
				t.Errorf("%s %s is not described", m, path)
			}
		}
	}
	for _, path := range []string{"/api/tables/G_L_Entry/insert", "/api/tables/G_L_Entry/delete/{key}"} {
		if doc.Paths.Value(path) != nil {
			t.Errorf("%s: a posted table is neither inserted nor deleted through the API", path)
		}
	}
	if doc.Paths.Value("/api/version") == nil || doc.Paths.Value("/api/auth/user") == nil {
		t.Error("the system addresses are not described")
	}
	if doc.Components.SecuritySchemes["bearerAuth"] == nil {
		t.Error("the API token is not described")
	}
}

// A user who may only read vendors sees only Vendor, and only its reading addresses; asking for
// a table the user may not read answers as for an unknown table
func TestOpenAPIOnlyWhatTheCallerMay(t *testing.T) {
	reader := &session.Session{UserID: "CLERK", Language: "en-US"}
	reader.SetPermissions(true, false, map[string]session.TablePermission{"VENDOR": {Read: true}})

	code, body := getOpenAPI(t, reader, "")
	if code != 200 {
		t.Fatalf("status %d: %s", code, body)
	}
	doc := loadOpenAPI(t, body)
	var names []string
	for name := range doc.Components.Schemas {
		if name != "Error" {
			names = append(names, name)
		}
	}
	if len(names) != 1 || names[0] != "Vendor" {
		t.Errorf("schemas %v, want only Vendor", names)
	}
	for path, item := range doc.Paths.Map() {
		if strings.HasPrefix(path, "/api/tables/") && !strings.HasPrefix(path, "/api/tables/Vendor/") {
			t.Errorf("%s: a table the user may not read", path)
		}
		if item.Post != nil || item.Put != nil || item.Delete != nil {
			t.Errorf("%s: a write the user may not make", path)
		}
	}
	if doc.Paths.Value("/api/tables/Vendor/list") == nil || doc.Paths.Value("/api/tables/Vendor/card/{key}") == nil {
		t.Error("the user's own reading addresses are missing")
	}

	// with modify: the modify address, still no insert or delete
	reader.SetPermissions(true, false, map[string]session.TablePermission{"VENDOR": {Read: true, Modify: true}})
	_, body = getOpenAPI(t, reader, "")
	doc = loadOpenAPI(t, body)
	if doc.Paths.Value("/api/tables/Vendor/modify/{key}") == nil {
		t.Error("modify permission: the modify address is missing")
	}
	if doc.Paths.Value("/api/tables/Vendor/insert") != nil || doc.Paths.Value("/api/tables/Vendor/delete/{key}") != nil {
		t.Error("insert/delete described without the permission")
	}

	for _, query := range []string{"?tables=Customer", "?tables=Vendor,Customer", "?tables=No_Such_Table"} {
		if code, _ := getOpenAPI(t, reader, query); code != fiber.StatusNotFound {
			t.Errorf("%s: %d, want 404", query, code)
		}
	}

	// no roles in the company: nothing but the system addresses
	none := &session.Session{UserID: "NOBODY", Language: "en-US"}
	_, body = getOpenAPI(t, none, "")
	doc = loadOpenAPI(t, body)
	if len(doc.Components.Schemas) != 1 {
		t.Errorf("a user without roles sees %d schemas", len(doc.Components.Schemas))
	}
}

// ?tables= limits the description to the tables named
func TestOpenAPITablesParameter(t *testing.T) {
	code, body := getOpenAPI(t, superSession(), "?tables=Vendor,%20Purchase_Header")
	if code != 200 {
		t.Fatalf("status %d: %s", code, body)
	}
	doc := loadOpenAPI(t, body)
	var tableSchemas []string
	for name := range doc.Components.Schemas {
		if name != "Error" && !strings.HasPrefix(name, "Job") {
			tableSchemas = append(tableSchemas, name)
		}
	}
	sort.Strings(tableSchemas)
	if strings.Join(tableSchemas, ",") != "Purchase_Header,Vendor" {
		t.Errorf("table schemas %v, want Vendor and Purchase_Header", tableSchemas)
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatal(err)
	}
	if paths, _ := raw["paths"].(map[string]any); paths["/api/tables/Customer/list"] != nil {
		t.Error("a table not asked for is described")
	}
}
