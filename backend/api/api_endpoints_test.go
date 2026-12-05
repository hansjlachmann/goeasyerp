package api

import (
	"database/sql"
	"regexp"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"

	"github.com/hansjlachmann/goeasyerp/backend/api/handlers"
	blpages "github.com/hansjlachmann/goeasyerp/backend/business-logic/pages"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// routeMatcher reports whether a method and path (placeholders <…> or {…} standing for the
// route's parameters, a query left out) is a route of the server
func routeMatcher(t *testing.T) func(method, path string) bool {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := NewServerWithDBType(db, database.DBTypeSQLite)
	s.Setup()

	type route struct{ method, path string }
	var routes []route
	for _, r := range s.app.GetRoutes(true) {
		routes = append(routes, route{r.Method, strings.TrimSuffix(r.Path, "/")})
	}
	placeholder := regexp.MustCompile(`<[^>]+>|\{[^}]+\}`)
	return func(method, path string) bool {
		path = strings.TrimSuffix(placeholder.ReplaceAllString(path, "*"), "/")
		if i := strings.Index(path, "?"); i >= 0 {
			path = path[:i]
		}
		for _, r := range routes {
			if r.method != method {
				continue
			}
			want := strings.Split(r.path, "/")
			got := strings.Split(path, "/")
			if len(want) != len(got) {
				continue
			}
			ok := true
			for i := range want {
				if strings.HasPrefix(want[i], ":") {
					continue
				}
				if want[i] != got[i] {
					ok = false
					break
				}
			}
			if ok {
				return true
			}
		}
		return false
	}
}

// Page 919 API Endpoints lists addresses written by hand: each one must be a route of the
// server (method and path, the placeholders <…> standing for the route's parameters), so the
// page cannot go on listing an address that was moved or removed
func TestAPIEndpointsAreRoutes(t *testing.T) {
	matches := routeMatcher(t)

	if matches("GET", "/api/tables/Vendor/nothing") || !matches("GET", "/api/tables/Vendor/list") {
		t.Fatal("the route check does not tell routes from other paths")
	}

	var endpoints []blpages.APIEndpoint
	for _, name := range []string{"Vendor", "General_Ledger_Setup", "G_L_Entry"} {
		if _, ok := gtables.GetTableFactory(name); !ok {
			t.Fatalf("table %s not found", name)
		}
		endpoints = append(endpoints, blpages.TableEndpoints(name)...)
	}
	endpoints = append(endpoints, blpages.AttachmentEndpoints("", 0)...)
	endpoints = append(endpoints, blpages.AttachmentEndpoints("Vendor", gtables.VendorTableID)...)
	for _, e := range endpoints {
		if !matches(e.Method, e.Path) {
			t.Errorf("%s %s is not a route of the server", e.Method, e.Path)
		}
	}
}

// Every address the API description (GET /api/openapi.json) names is a route of the server
func TestOpenAPIPathsAreRoutes(t *testing.T) {
	matches := routeMatcher(t)
	super := &session.Session{UserID: "ADMIN"}
	super.SetPermissions(true, true, nil)
	doc := handlers.BuildOpenAPI("dev", super, gtables.ListTableNames())
	paths, _ := doc["paths"].(map[string]any)
	if len(paths) < 100 {
		t.Fatalf("only %d paths described", len(paths))
	}
	for path, item := range paths {
		for method := range item.(map[string]any) {
			if !matches(strings.ToUpper(method), path) {
				t.Errorf("%s %s is not a route of the server", strings.ToUpper(method), path)
			}
		}
	}
}
