package mail

import (
	"strings"
	"testing"
)

// A multipart e-mail: the text part, an HTML alternative, a PDF attachment in base64, encoded
// headers
func TestParseMessage(t *testing.T) {
	raw := strings.Join([]string{
		"From: =?UTF-8?Q?Kj=C3=B8per?= <buyer@example.com>",
		"To: orders@example.com",
		"Subject: =?UTF-8?B?QmVzdGlsbGluZw==?=",
		"Message-ID: <abc@example.com>",
		"Date: Mon, 07 Dec 2026 09:00:00 +0100",
		"MIME-Version: 1.0",
		`Content-Type: multipart/mixed; boundary="outer"`,
		"",
		"--outer",
		`Content-Type: multipart/alternative; boundary="inner"`,
		"",
		"--inner",
		"Content-Type: text/plain; charset=utf-8",
		"Content-Transfer-Encoding: quoted-printable",
		"",
		"10 stk varenr. 1000 =C3=B8nskes.",
		"--inner",
		"Content-Type: text/html; charset=utf-8",
		"",
		"<p>10 stk</p>",
		"--inner--",
		"--outer",
		`Content-Type: application/pdf; name="order.pdf"`,
		`Content-Disposition: attachment; filename="order.pdf"`,
		"Content-Transfer-Encoding: base64",
		"",
		"JVBERi0xLjQK",
		"--outer--",
		"",
	}, "\r\n")
	msg, err := ParseMessage([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if msg.From != "Kjøper <buyer@example.com>" || msg.Subject != "Bestilling" || msg.MessageID != "<abc@example.com>" || msg.Date.IsZero() {
		t.Errorf("headers: %+v", msg)
	}
	if strings.TrimSpace(msg.Text) != "10 stk varenr. 1000 ønskes." {
		t.Errorf("text %q", msg.Text)
	}
	if len(msg.Attachments) != 1 || msg.Attachments[0].Name != "order.pdf" || string(msg.Attachments[0].Data) != "%PDF-1.4\n" {
		t.Errorf("attachments %+v", msg.Attachments)
	}
}

// An e-mail with only an HTML body is read as text: tags gone, links kept, scripts dropped
func TestParseMessageHTMLOnly(t *testing.T) {
	raw := "From: a@example.com\r\nContent-Type: text/html\r\n\r\n<html><head><style>p{}</style></head><body><script>x()</script><p>Order&nbsp;<b>42</b></p><a href=\"https://example.com/o\">see</a></body></html>"
	msg, err := ParseMessage([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg.Text, "Order 42") || !strings.Contains(msg.Text, "see (https://example.com/o)") || strings.Contains(msg.Text, "x()") {
		t.Errorf("text %q", msg.Text)
	}
}

// Text that is not an e-mail is refused
func TestParseMessageNotAnEmail(t *testing.T) {
	_, err := ParseMessage([]byte("%PDF-1.4"))
	if err == nil {
		t.Fatal("a PDF was read as an e-mail")
	}
}
