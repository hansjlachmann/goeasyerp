package api

import (
	"database/sql"
	"regexp"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"

	blpages "github.com/hansjlachmann/goeasyerp/backend/business-logic/pages"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Page 919 API Endpoints lists addresses written by hand: each one must be a route of the
// server (method and path, the placeholders <…> standing for the route's parameters), so the
// page cannot go on listing an address that was moved or removed
func TestAPIEndpointsAreRoutes(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := NewServerWithDBType(db, database.DBTypeSQLite)
	s.Setup()

	type route struct{ method, path string }
	var routes []route
	for _, r := range s.app.GetRoutes(true) {
		routes = append(routes, route{r.Method, strings.TrimSuffix(r.Path, "/")})
	}
	placeholder := regexp.MustCompile(`<[^>]+>`)
	matches := func(method, path string) bool {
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
