package blobfile

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte(body))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The type comes from the bytes: PDF, JSON, XML, a DOCX (a zip), a zip, pictures, HTML, SVG
func TestDetect(t *testing.T) {
	docx := zipBytes(t, map[string]string{"[Content_Types].xml": "<Types/>", "word/document.xml": "<w:document/>"})
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	for _, c := range []struct {
		name string
		data []byte
		want string
	}{
		{"pdf", []byte("%PDF-1.7\n%âãÏÓ\n1 0 obj"), "application/pdf"},
		{"json", []byte(" {\"invoice\": 1023, \"lines\": [1, 2]}\n"), "application/json"},
		{"json array", []byte("[1,2,3]"), "application/json"},
		{"xml", []byte("<?xml version=\"1.0\"?>\n<Invoice><ID>1023</ID></Invoice>"), "application/xml"},
		{"docx", docx, "application/zip"},
		{"zip", zipBytes(t, map[string]string{"a.txt": "a"}), "application/zip"},
		{"png", png, "image/png"},
		{"html", []byte("<!DOCTYPE html><html><script>alert(1)</script></html>"), "text/html; charset=utf-8"},
		{"svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), "application/xml"},
		{"text", []byte("plain notes {not json"), "text/plain; charset=utf-8"},
	} {
		if got := Detect(c.data); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// Check: empty and too large refused; size and hash of the bytes
func TestCheck(t *testing.T) {
	if _, err := Check(nil, 0); err != ErrEmpty {
		t.Errorf("empty: %v", err)
	}
	if _, err := Check([]byte("12345"), 4); err != ErrTooLarge {
		t.Errorf("too large: %v", err)
	}
	data := []byte("%PDF-1.4 x")
	f, err := Check(data, 10)
	sum := sha256.Sum256(data)
	if err != nil || f.Size != 10 || f.Hash != hex.EncodeToString(sum[:]) || f.ContentType != "application/pdf" {
		t.Errorf("%+v %v", f, err)
	}
}

// Downloads are attachments, never sniffed; what a browser would run goes out as octet-stream;
// only PDF and pictures have a preview, inline in a sandbox
func TestHeaders(t *testing.T) {
	for stored, want := range map[string]string{
		"application/pdf":           "application/pdf",
		"application/json":          "application/json",
		"text/plain; charset=utf-8": "text/plain; charset=utf-8",
		"application/zip":           "application/zip",
		"text/html; charset=utf-8":  OctetStream,
		"image/svg+xml":             OctetStream,
		"application/xml":           OctetStream,
		"text/xml; charset=utf-8":   OctetStream,
		"application/javascript":    OctetStream,
		"text/javascript":           OctetStream,
		"":                          OctetStream,
	} {
		h := DownloadHeaders("x", stored)
		if h["Content-Type"] != want || h["X-Content-Type-Options"] != "nosniff" || !strings.HasPrefix(h["Content-Disposition"], "attachment;") {
			t.Errorf("%q: %v", stored, h)
		}
	}
	h := DownloadHeaders("Faktura 1023 – mai.pdf", "application/pdf")
	if h["Content-Disposition"] != `attachment; filename="Faktura 1023 _ mai.pdf"; filename*=UTF-8''Faktura%201023%20%E2%80%93%20mai.pdf` {
		t.Errorf("disposition %q", h["Content-Disposition"])
	}
	if h := DownloadHeaders("a\"b\r\n.txt", "text/plain"); strings.ContainsAny(h["Content-Disposition"], "\r\n") || strings.Contains(h["Content-Disposition"], `a"b`) {
		t.Errorf("unsafe name: %q", h["Content-Disposition"])
	}
	for _, stored := range []string{"application/pdf", "image/png", "image/jpeg", "image/webp"} {
		h, ok := PreviewHeaders("p", stored)
		if !ok || h["Content-Security-Policy"] != "sandbox" || !strings.HasPrefix(h["Content-Disposition"], "inline;") || h["X-Content-Type-Options"] != "nosniff" {
			t.Errorf("preview %s: %v %v", stored, h, ok)
		}
	}
	for _, stored := range []string{"text/html; charset=utf-8", "image/svg+xml", "application/xml", "application/json", "application/zip", "image/gif"} {
		if _, ok := PreviewHeaders("p", stored); ok {
			t.Errorf("a preview of %s", stored)
		}
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Users\x\Invoice.PDF`: "Invoice.PDF",
		"../../etc/passwd":       "passwd",
		"":                       "file",
		"..":                     "file",
		"a\x00b.txt":             "ab.txt",
	} {
		if got := CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q", in, got)
		}
	}
	if Extension("Report.Final.DOCX") != "docx" || Extension("noext") != "" {
		t.Error("Extension")
	}
}
