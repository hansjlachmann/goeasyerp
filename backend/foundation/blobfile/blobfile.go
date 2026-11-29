// Package blobfile handles files kept in BLOB fields of content any (a record's attachments):
// the bytes are stored exactly as uploaded and never decoded or re-encoded, so everything about
// them that reaches a browser is decided here — the content type comes from the bytes (never
// from the name or the client), and a download can never be shown as a page of the site.
package blobfile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"
)

// OctetStream is the type of a file a browser must only save
const OctetStream = "application/octet-stream"

var (
	// ErrEmpty: an empty file
	ErrEmpty = errors.New("the file is empty")
	// ErrTooLarge: a file above the field's limit
	ErrTooLarge = errors.New("the file is too large")
)

// File is what is known of an uploaded file's bytes
type File struct {
	ContentType string // from the bytes (Detect)
	Size        int
	Hash        string // SHA-256, lower-case hex
}

// Check refuses an empty file and one above max bytes (0: no limit of its own) and describes
// the file
func Check(data []byte, max int) (File, error) {
	if len(data) == 0 {
		return File{}, ErrEmpty
	}
	if max > 0 && len(data) > max {
		return File{}, ErrTooLarge
	}
	sum := sha256.Sum256(data)
	return File{ContentType: Detect(data), Size: len(data), Hash: hex.EncodeToString(sum[:])}, nil
}

// Detect is the content type of the bytes: PDF by its signature, JSON and XML when they parse,
// otherwise the standard sniffing (http.DetectContentType) — the file name is never used
func Detect(data []byte) string {
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		return "application/pdf"
	}
	sniffed := http.DetectContentType(data)
	base, _, _ := mime.ParseMediaType(sniffed)
	if strings.HasPrefix(base, "text/") || base == OctetStream {
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
		if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid(trimmed) {
			return "application/json"
		}
		if len(trimmed) > 0 && trimmed[0] == '<' && base != "text/html" && isXML(trimmed) {
			return "application/xml"
		}
	}
	return sniffed
}

// isXML reports whether the bytes are one well-formed XML document
func isXML(data []byte) bool {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	elements := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return elements > 0
		}
		if err != nil {
			return false
		}
		if _, ok := tok.(xml.StartElement); ok {
			elements++
		}
	}
}

// ServedType is the Content-Type a download is sent with: the stored type, except types a
// browser would run or render as part of the site — HTML, SVG, XML, scripts — which become
// application/octet-stream
func ServedType(stored string) string {
	base, _, err := mime.ParseMediaType(stored)
	if err != nil || base == "" {
		return OctetStream
	}
	switch {
	case base == "text/html", base == "application/xhtml+xml",
		strings.Contains(base, "xml"), strings.Contains(base, "svg"),
		strings.Contains(base, "javascript"), strings.Contains(base, "ecmascript"),
		base == "text/css", base == "application/wasm":
		return OctetStream
	}
	return stored
}

// Previewable reports whether a file of the type may be shown in the browser (inline): PDF
// and PNG, JPEG, WebP pictures only
func Previewable(stored string) bool {
	base, _, _ := mime.ParseMediaType(stored)
	switch base {
	case "application/pdf", "image/png", "image/jpeg", "image/webp":
		return true
	}
	return false
}

// Headers are the response headers of a file sent to a browser
type Headers map[string]string

// DownloadHeaders: always an attachment (saved, never shown) with the file's name, never
// sniffed, its type by ServedType
func DownloadHeaders(fileName, stored string) Headers {
	return Headers{
		"Content-Type":            ServedType(stored),
		"Content-Disposition":     disposition("attachment", fileName),
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "default-src 'none'; sandbox",
		"Cache-Control":           "no-store",
	}
}

// PreviewHeaders: a previewable file shown inline in a sandbox (ok false for other types —
// they have no preview)
func PreviewHeaders(fileName, stored string) (Headers, bool) {
	if !Previewable(stored) {
		return nil, false
	}
	base, _, _ := mime.ParseMediaType(stored)
	return Headers{
		"Content-Type":            base,
		"Content-Disposition":     disposition("inline", fileName),
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "sandbox",
		"Cache-Control":           "no-store",
	}, true
}

// disposition is a Content-Disposition with the name as RFC 5987 UTF-8 and a plain fallback
func disposition(kind, fileName string) string {
	name := CleanName(fileName)
	fallback := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' || r == '%' {
			return '_'
		}
		return r
	}, name)
	return kind + `; filename="` + fallback + `"; filename*=UTF-8''` + url.PathEscape(name)
}

// CleanName is the file name to keep: the last part of a path, without control characters,
// at most 250 characters; "file" when nothing is left
func CleanName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(name)
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" || name == ".." {
		name = "file"
	}
	if utf8.RuneCountInString(name) > 250 {
		runes := []rune(name)
		name = string(runes[:250])
	}
	return name
}

// Extension is the name's extension in lower case without the point (at most 20 characters)
func Extension(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(CleanName(name)), "."))
	if utf8.RuneCountInString(ext) > 20 {
		return ""
	}
	return ext
}
