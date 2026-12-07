package mail

import "testing"

func TestSenderVerified(t *testing.T) {
	message := func(results ...string) []byte {
		head := ""
		for _, result := range results {
			head += "Authentication-Results: " + result + "\r\n"
		}
		return []byte(head + "From: Buyer <buyer@shop.example.com>\r\nSubject: order\r\n\r\nbody\r\n")
	}
	from := "Buyer <buyer@shop.example.com>"
	cases := []struct {
		name string
		raw  []byte
		ok   bool
	}{
		{"dkim pass", message("mx.google.com; dkim=pass header.i=@shop.example.com header.s=s1 header.b=abc; spf=neutral"), true},
		{"dkim pass of the parent domain", message("mx.google.com; dkim=pass (2048-bit key) header.d=example.com"), true},
		{"spf pass", message("mx.google.com; dkim=none; spf=pass (google.com: domain of buyer@shop.example.com designates 192.0.2.1 as permitted sender) smtp.mailfrom=buyer@shop.example.com"), true},
		{"dmarc pass", message("mx.google.com; dmarc=pass (p=NONE) header.from=shop.example.com"), true},
		{"dkim pass of another domain", message("mx.google.com; dkim=pass header.d=attacker.example.net; spf=fail smtp.mailfrom=x@attacker.example.net"), false},
		{"all fail", message("mx.google.com; dkim=fail header.d=shop.example.com; spf=softfail smtp.mailfrom=buyer@shop.example.com"), false},
		{"no header", message(), false},
		// the sender's own header comes below the receiving server's: only the topmost counts
		{"forged header below", message("mx.google.com; dkim=fail header.d=shop.example.com", "mx.google.com; dkim=pass header.d=shop.example.com"), false},
	}
	for _, c := range cases {
		ok, reason := SenderVerified(c.raw, from)
		if ok != c.ok {
			t.Errorf("%s: %v (%s), want %v", c.name, ok, reason, c.ok)
		}
	}
}
