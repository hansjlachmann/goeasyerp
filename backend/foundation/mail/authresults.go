package mail

import (
	"bytes"
	netmail "net/mail"
	"strings"
)

// SenderVerified checks that the receiving mail server verified the sender: its
// Authentication-Results header — the topmost one, which the receiving server adds above
// everything the sender wrote — shows dkim=pass, spf=pass or dmarc=pass for the From
// address's domain (or a domain of the same family: one is the other or below it). Gives the
// reason when not.
func SenderVerified(raw []byte, from string) (bool, string) {
	msg, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return false, "the e-mail cannot be read"
	}
	address, err := netmail.ParseAddress(from)
	if err != nil {
		return false, "the sender's address cannot be read"
	}
	at := strings.LastIndex(address.Address, "@")
	if at < 0 {
		return false, "the sender's address has no domain"
	}
	fromDomain := strings.ToLower(address.Address[at+1:])
	results := msg.Header["Authentication-Results"]
	if len(results) == 0 {
		return false, "the e-mail has no Authentication-Results header (sender not verified)"
	}
	for _, result := range authResults(results[0]) {
		if result.value != "pass" {
			continue
		}
		var domain string
		switch result.method {
		case "dkim":
			domain = result.props["header.d"]
			if domain == "" {
				domain = afterAt(result.props["header.i"])
			}
		case "spf":
			domain = afterAt(result.props["smtp.mailfrom"])
			if domain == "" {
				domain = result.props["smtp.helo"]
			}
		case "dmarc":
			domain = result.props["header.from"]
		default:
			continue
		}
		if sameDomainFamily(domain, fromDomain) {
			return true, ""
		}
	}
	return false, "the sender was not verified (no DKIM, SPF or DMARC pass for " + fromDomain + ")"
}

// authResult is one method's result of an Authentication-Results header
type authResult struct {
	method, value string
	props         map[string]string
}

// authResults reads an Authentication-Results header: the server's id, then results separated
// by ";" — method=value and property=value pairs; comments in parentheses are left out
func authResults(header string) []authResult {
	header = removeComments(header)
	parts := strings.Split(header, ";")
	var results []authResult
	for _, part := range parts[1:] {
		fields := strings.Fields(part)
		if len(fields) == 0 {
			continue
		}
		method, value, found := strings.Cut(fields[0], "=")
		if !found {
			continue
		}
		result := authResult{method: strings.ToLower(method), value: strings.ToLower(value), props: map[string]string{}}
		for _, field := range fields[1:] {
			name, propValue, found := strings.Cut(field, "=")
			if found {
				result.props[strings.ToLower(name)] = strings.ToLower(strings.Trim(propValue, `"`))
			}
		}
		results = append(results, result)
	}
	return results
}

// removeComments: the text without its (comments), nested ones too
func removeComments(text string) string {
	var out strings.Builder
	depth := 0
	for _, r := range text {
		switch {
		case r == '(':
			depth++
		case r == ')' && depth > 0:
			depth--
		case depth == 0:
			out.WriteRune(r)
		}
	}
	return out.String()
}

// afterAt: the domain of an address (or of "@domain")
func afterAt(address string) string {
	at := strings.LastIndex(address, "@")
	if at < 0 {
		return ""
	}
	return address[at+1:]
}

// sameDomainFamily: a and b are the same domain, or one is below the other
func sameDomainFamily(a, b string) bool {
	a = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(a)), ".")
	b = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(b)), ".")
	if a == "" || b == "" || !strings.Contains(a, ".") || !strings.Contains(b, ".") {
		return false
	}
	return a == b || strings.HasSuffix(a, "."+b) || strings.HasSuffix(b, "."+a)
}
