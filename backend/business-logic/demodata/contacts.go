package demodata

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// demoEmail: a demo business partner's e-mail address — the box and a domain made from its
// name below example.com ("Fjordlys Interiør AS" → post@fjordlys-interioer.example.com), so
// an AI agent can find the partner by the sender's address or domain. Never a real domain.
func demoEmail(box, name string) string {
	replacer := strings.NewReplacer("æ", "ae", "ø", "oe", "å", "aa", "ä", "ae", "ö", "oe", "ü", "ue", "é", "e")
	words := strings.Fields(replacer.Replace(strings.ToLower(name)))
	for len(words) > 1 {
		last := words[len(words)-1]
		if last != "as" && last != "a/s" && last != "asa" && last != "ab" && last != "ltd" && last != "gmbh" && last != "aps" {
			break
		}
		words = words[:len(words)-1]
	}
	var slug strings.Builder
	for _, r := range strings.Join(words, "-") {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			slug.WriteRune(r)
		case slug.Len() > 0 && !strings.HasSuffix(slug.String(), "-"):
			slug.WriteRune('-')
		}
	}
	domain := strings.Trim(slug.String(), "-")
	if len(domain) > 50 {
		domain = strings.Trim(domain[:50], "-")
	}
	return box + "@" + domain + ".example.com"
}

// demoVATRegistrationNo: a made-up VAT registration number in the country's form, from the
// partner's number (the same every run): NO 9xx xxx xxx MVA, DK + 8 digits, GB + 9 digits
func demoVATRegistrationNo(country, no string) string {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(no))
	n := hash.Sum32()
	switch country {
	case "NO":
		digits := fmt.Sprintf("9%08d", n%100000000)
		return "NO" + digits + "MVA"
	case "DK":
		return fmt.Sprintf("DK%08d", 10000000+n%90000000)
	case "GB":
		return fmt.Sprintf("GB%09d", 100000000+n%900000000)
	}
	return fmt.Sprintf("%s%09d", country, 100000000+n%900000000)
}
