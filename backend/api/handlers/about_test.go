package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/hansjlachmann/goeasyerp"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
)

// About: the version, the app build, the LICENSE file as it is and the product's links — for a
// logged-in user only
func TestGetAbout(t *testing.T) {
	get := func(sess *session.Session, version string) (int, map[string]interface{}) {
		app := fiber.New()
		app.Use(func(c *fiber.Ctx) error {
			c.Locals("session", sess)
			return c.Next()
		})
		app.Get("/api/about", NewAboutHandler(version, func() int { return 7 }).GetAbout)
		resp, err := app.Test(httptest.NewRequest("GET", "/api/about", nil), -1)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Data map[string]interface{} `json:"data"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		return resp.StatusCode, body.Data
	}

	if code, _ := get(nil, "0.1.206"); code != fiber.StatusUnauthorized {
		t.Errorf("without a session: %d, want 401", code)
	}
	code, data := get(&session.Session{UserID: "HANS", Language: "en-US"}, "0.1.206")
	if code != 200 {
		t.Fatalf("status %d", code)
	}
	if goeasyerp.License == "" || data["license"] != goeasyerp.License {
		t.Error("the licence is not the LICENSE file")
	}
	for field, want := range map[string]interface{}{
		"version":           "0.1.206",
		"build":             float64(7),
		"website":           "https://goeasyerp.org",
		"contact_email":     "contact@goeasyerp.org",
		"release_notes_url": "https://github.com/hansjlachmann/goeasyerp/releases/tag/v0.1.206",
	} {
		if data[field] != want {
			t.Errorf("%s = %v, want %v", field, data[field], want)
		}
	}
	if _, data = get(&session.Session{UserID: "HANS"}, "dev"); data["release_notes_url"] != "https://github.com/hansjlachmann/goeasyerp/releases" {
		t.Errorf("a development build: %v", data["release_notes_url"])
	}
}
