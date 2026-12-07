package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// POST /api/auth/companies makes every company table: never without a login, and only for a
// SUPER user
func TestCreateCompanyNeedsSuper(t *testing.T) {
	db, err := sql.Open("sqlite3", "file:"+t.Name()+"?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if err := (&gtables.Company{}).CreateTableWithDBType(db, "", database.DBTypeSQLite); err != nil {
		t.Fatal(err)
	}
	h := NewAuthHandlerWithDBType(db, database.DBTypeSQLite)
	for _, c := range []struct {
		name string
		sess *session.Session
		want int
	}{
		{"no login", nil, 401},
		{"not SUPER", func() *session.Session {
			s := &session.Session{UserID: "CLERK", Language: "en-US"}
			s.SetPermissions(true, false, map[string]session.TablePermission{"COMPANY": {Read: true, Insert: true}})
			return s
		}(), 403},
		{"SUPER", func() *session.Session {
			s := &session.Session{UserID: "ADMIN", Language: "en-US"}
			s.SetPermissions(true, true, nil)
			return s
		}(), 200},
	} {
		app := fiber.New()
		sess := c.sess
		app.Use(func(ctx *fiber.Ctx) error {
			ctx.Locals("session", sess)
			return ctx.Next()
		})
		app.Post("/api/auth/companies", h.CreateCompany)
		req := httptest.NewRequest("POST", "/api/auth/companies", strings.NewReader(`{"name":"new_`+strings.ReplaceAll(strings.ToLower(c.name), " ", "_")+`","display_name":"GAMMA Å Holding"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != c.want {
			t.Errorf("%s: %d, want %d", c.name, resp.StatusCode, c.want)
		}
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM "Company"`).Scan(&n); err != nil || n != 1 {
		t.Errorf("%d companies, want only the SUPER user's (%v)", n, err)
	}
	// the company keeps the name users see, Æ/Ø/Å and all
	var name, displayName string
	if err := db.QueryRow(`SELECT name, display_name FROM "Company"`).Scan(&name, &displayName); err != nil {
		t.Fatal(err)
	}
	if name != "new_super" || displayName != "GAMMA Å Holding" {
		t.Errorf("company %q %q, want new_super with display name GAMMA Å Holding", name, displayName)
	}
}

// GET /api/auth/user tells the company switch dialog whether to offer New Company: SUPER only
func TestCurrentUserCanCreateCompany(t *testing.T) {
	db, err := sql.Open("sqlite3", "file:"+t.Name()+"?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	user := &gtables.User{}
	if err := user.CreateTableWithDBType(db, "", database.DBTypeSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO "User" (user_id, user_name, kind) VALUES ('ADMIN', 'Admin', 0), ('CLERK', 'Clerk', 0)`); err != nil {
		t.Fatal(err)
	}
	h := NewAuthHandlerWithDBType(db, database.DBTypeSQLite)
	for _, c := range []struct {
		user  string
		super bool
	}{{"ADMIN", true}, {"CLERK", false}} {
		sess := &session.Session{UserID: c.user, Language: "en-US"}
		sess.SetPermissions(true, c.super, nil)
		app := fiber.New()
		app.Use(func(ctx *fiber.Ctx) error {
			ctx.Locals("session", sess)
			return ctx.Next()
		})
		app.Get("/api/auth/user", h.GetCurrentUser)
		resp, err := app.Test(httptest.NewRequest("GET", "/api/auth/user", nil))
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Data struct {
				CanCreateCompany bool `json:"can_create_company"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Data.CanCreateCompany != c.super {
			t.Errorf("%s: can_create_company %v, want %v", c.user, body.Data.CanCreateCompany, c.super)
		}
	}
}
