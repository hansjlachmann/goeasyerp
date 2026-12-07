package mail

import (
	"bytes"
	"encoding/base64"
	"errors"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"strings"
	"time"
)

// ParsedMessage is an e-mail read from its raw form (.eml, an IMAP message): the headers that
// matter, its text and its attachments
type ParsedMessage struct {
	From        string
	To          string
	Subject     string
	Date        time.Time
	MessageID   string
	Text        string // the text part, else the HTML part as text
	Attachments []ParsedAttachment
}

// ParsedAttachment is a file of an e-mail (also a part without a file name that is not the
// message text: a scanned invoice sent as an image)
type ParsedAttachment struct {
	Name        string
	ContentType string // as the e-mail says; the reader decides the type by the bytes
	Data        []byte
}

// maxParts: an e-mail with more parts than this is read only so far (a nesting bomb)
const maxParts = 200

// maxDepth: multipart parts nested deeper are left out
const maxDepth = 10

// ParseMessage reads an e-mail; a message that is not an e-mail (no headers) is an error
func ParseMessage(raw []byte) (*ParsedMessage, error) {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	decoder := new(mime.WordDecoder)
	decode := func(text string) string {
		decoded, err := decoder.DecodeHeader(text)
		if err != nil {
			return text
		}
		return decoded
	}
	parsed := &ParsedMessage{
		From:      decode(msg.Header.Get("From")),
		To:        decode(msg.Header.Get("To")),
		Subject:   decode(msg.Header.Get("Subject")),
		MessageID: strings.TrimSpace(msg.Header.Get("Message-Id")),
	}
	date, err := msg.Header.Date()
	if err == nil {
		parsed.Date = date
	}
	var textPart, htmlPart string
	parts := 0
	var walk func(header map[string][]string, body io.Reader, depth int) error
	walk = func(header map[string][]string, body io.Reader, depth int) error {
		parts++
		if parts > maxParts || depth > maxDepth {
			return nil
		}
		get := func(name string) string {
			values := header[name]
			if len(values) == 0 {
				return ""
			}
			return values[0]
		}
		contentType := get("Content-Type")
		if contentType == "" {
			contentType = "text/plain"
		}
		mediaType, params, err := mime.ParseMediaType(contentType)
		if err != nil {
			mediaType = "application/octet-stream"
		}
		if strings.HasPrefix(mediaType, "multipart/") {
			reader := multipart.NewReader(body, params["boundary"])
			for {
				part, err := reader.NextRawPart()
				if errors.Is(err, io.EOF) {
					return nil
				}
				if err != nil {
					return err
				}
				err = walk(part.Header, part, depth+1)
				if err != nil {
					return err
				}
			}
		}
		data, err := io.ReadAll(decodeTransfer(body, get("Content-Transfer-Encoding")))
		if err != nil {
			return err
		}
		disposition, dispositionParams, _ := mime.ParseMediaType(get("Content-Disposition"))
		name := decode(dispositionParams["filename"])
		if name == "" {
			name = decode(params["name"])
		}
		isText := mediaType == "text/plain" || mediaType == "text/html"
		if disposition != "attachment" && name == "" && isText {
			text := toUTF8(data, params["charset"])
			if mediaType == "text/plain" && textPart == "" {
				textPart = text
			}
			if mediaType == "text/html" && htmlPart == "" {
				htmlPart = text
			}
			return nil
		}
		if strings.HasPrefix(mediaType, "multipart/") || mediaType == "message/delivery-status" {
			return nil
		}
		parsed.Attachments = append(parsed.Attachments, ParsedAttachment{Name: name, ContentType: mediaType, Data: data})
		return nil
	}
	err = walk(msg.Header, msg.Body, 0)
	if err != nil {
		return nil, err
	}
	parsed.Text = textPart
	if strings.TrimSpace(parsed.Text) == "" {
		parsed.Text = HTMLToText(htmlPart)
	}
	return parsed, nil
}

// decodeTransfer undoes a part's Content-Transfer-Encoding
func decodeTransfer(body io.Reader, encoding string) io.Reader {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		return base64.NewDecoder(base64.StdEncoding, newlineSkipper{body})
	case "quoted-printable":
		return quotedprintable.NewReader(body)
	}
	return body
}

// newlineSkipper leaves out line breaks (base64 bodies are cut into lines)
type newlineSkipper struct{ r io.Reader }

func (n newlineSkipper) Read(p []byte) (int, error) {
	for {
		count, err := n.r.Read(p)
		kept := 0
		for _, b := range p[:count] {
			if b != '\r' && b != '\n' && b != ' ' && b != '\t' {
				p[kept] = b
				kept++
			}
		}
		if kept > 0 || err != nil {
			return kept, err
		}
	}
}

// toUTF8: a text part in its charset as UTF-8 (UTF-8 and US-ASCII as they are, ISO-8859-1 and
// Windows-1252 converted; others as they are)
func toUTF8(data []byte, charset string) string {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "iso-8859-1", "latin1", "iso-8859-15", "windows-1252", "cp1252":
		runes := make([]rune, len(data))
		for i, b := range data {
			runes[i] = rune(b)
		}
		return string(runes)
	}
	return string(data)
}

var (
	htmlDropped   = regexp.MustCompile(`(?is)<(script|style|head)[^>]*>.*?</(script|style|head)>`)
	htmlLink      = regexp.MustCompile(`(?is)<a\s[^>]*href\s*=\s*["']([^"']*)["'][^>]*>(.*?)</a>`)
	htmlBreak     = regexp.MustCompile(`(?i)<\s*(br|/p|/div|/tr|/li|/h[1-6])\s*/?>`)
	htmlCell      = regexp.MustCompile(`(?i)</t[dh]\s*>`)
	htmlTag       = regexp.MustCompile(`(?s)<[^>]*>`)
	blankLines    = regexp.MustCompile(`\n[ \t]*\n([ \t]*\n)+`)
	spacesAndTabs = regexp.MustCompile(`[ \t]+`)
)

// HTMLToText: an HTML body as plain text — tags removed, links as "text (address)", line breaks
// kept where the HTML breaks lines, table cells separated
func HTMLToText(text string) string {
	if text == "" {
		return ""
	}
	text = htmlDropped.ReplaceAllString(text, "")
	text = htmlLink.ReplaceAllString(text, "$2 ($1)")
	text = htmlBreak.ReplaceAllString(text, "\n")
	text = htmlCell.ReplaceAllString(text, "\t")
	text = htmlTag.ReplaceAllString(text, "")
	text = html.UnescapeString(text)
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(spacesAndTabs.ReplaceAllString(line, " "))
	}
	text = strings.Join(lines, "\n")
	text = blankLines.ReplaceAllString(text, "\n\n")
	return strings.TrimSpace(text)
}
