package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// A browser sends the cookies other sites set for the whole domain along: a request with several
// KB of them is answered, one past the limit refused.
func TestRequestWithLongHeaders(t *testing.T) {
	app := fiber.New(appConfig(""))
	app.Get("/", func(c *fiber.Ctx) error { return c.SendString("ok") })
	status := func(cookies int) int {
		req := httptest.NewRequest("GET", "/?fields="+strings.Repeat("f", 1000), nil)
		req.Header.Set("Cookie", "other="+strings.Repeat("x", cookies))
		resp, err := app.Test(req)
		if err != nil {
			return 0 // the connection was closed
		}
		return resp.StatusCode
	}
	for _, cookies := range []int{0, 4000, 12000} {
		if got := status(cookies); got != 200 {
			t.Errorf("%d bytes of cookies: status %d", cookies, got)
		}
	}
	if got := status(20000); got == 200 {
		t.Error("20,000 bytes of cookies: accepted past the limit")
	}
}
