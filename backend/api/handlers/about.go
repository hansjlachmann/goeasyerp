package handlers

import (
	"github.com/gofiber/fiber/v2"
	"github.com/hansjlachmann/goeasyerp"
	apitypes "github.com/hansjlachmann/goeasyerp/backend/api/types"
	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
)

// The About dialog's links: the product's own, never anything about the installation
const (
	aboutWebsite      = "https://goeasyerp.org"
	aboutContactEmail = "contact@goeasyerp.org"
	aboutReleasesURL  = "https://github.com/hansjlachmann/goeasyerp/releases"
)

// AboutHandler serves the About dialog (user menu)
type AboutHandler struct {
	version string
	build   func() int
}

// NewAboutHandler: version is the server's version, build the app build it runs (0: none)
func NewAboutHandler(version string, build func() int) *AboutHandler {
	return &AboutHandler{version: version, build: build}
}

// GetAbout returns the version, the app build, the licence and the product's links — nothing
// about the site (host, database, paths)
// GET /api/about
func (h *AboutHandler) GetAbout(c *fiber.Ctx) error {
	sess := getSession(c)
	if sess == nil || sess.GetUserID() == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(apitypes.NewErrorResponse(apperrors.NoActiveSession().Message("en-US")))
	}
	build := 0
	if h.build != nil {
		build = h.build()
	}
	return c.JSON(apitypes.NewSuccessResponse(fiber.Map{
		"version":           h.version,
		"build":             build,
		"license":           goeasyerp.License,
		"website":           aboutWebsite,
		"contact_email":     aboutContactEmail,
		"release_notes_url": releaseNotesURL(h.version),
	}))
}

// releaseNotesURL: this version's release on GitHub, or the list of releases for a version
// that is not a release (a development build)
func releaseNotesURL(version string) string {
	if version == "" || version == "dev" {
		return aboutReleasesURL
	}
	return aboutReleasesURL + "/tag/v" + version
}
