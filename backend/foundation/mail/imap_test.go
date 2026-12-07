package mail_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/mail"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/mail/mailtest"
)

func testMessage(n int) []byte {
	return []byte(fmt.Sprintf("From: a@example.com\r\nSubject: message %d\r\nMessage-ID: <m%d@example.com>\r\n\r\nbody %d\r\n", n, n, n))
}

// The inbox's messages oldest first, fetched whole, moved to folders made below the prefix —
// with MOVE and without it (copy, flag, expunge)
func TestMailboxReadAndMove(t *testing.T) {
	for _, withMove := range []bool{true, false} {
		t.Run(fmt.Sprintf("move=%v", withMove), func(t *testing.T) {
			server := mailtest.NewIMAPServer(t, "orders@example.com", "app-password", withMove)
			for n := 1; n <= 3; n++ {
				server.Deliver(t, "INBOX", testMessage(n))
			}
			m, err := server.Open(mail.MailboxConfig{User: "orders@example.com", Password: "app-password"})
			if err != nil {
				t.Fatal(err)
			}
			if m.Count() != 3 {
				t.Fatalf("count %d", m.Count())
			}
			messages, err := m.Messages(2)
			if err != nil || len(messages) != 2 || messages[0].UID >= messages[1].UID || messages[0].Size == 0 {
				t.Fatalf("messages %+v, %v", messages, err)
			}
			raw, err := m.Fetch(messages[0].UID)
			if err != nil || string(raw) != string(testMessage(1)) {
				t.Fatalf("fetch %q, %v", raw, err)
			}
			err = m.Move(messages[0].UID, "GoEasyERP", "Processed")
			if err != nil {
				t.Fatal(err)
			}
			err = m.Move(messages[1].UID, "GoEasyERP", "Skipped")
			if err != nil {
				t.Fatal(err)
			}
			folders, err := m.Folders()
			if err != nil || !slices.Contains(folders, "GoEasyERP/Processed") || !slices.Contains(folders, "GoEasyERP/Skipped") {
				t.Fatalf("folders %v, %v", folders, err)
			}
			m.Close()
			if server.Count(t, "INBOX") != 1 || server.Count(t, "GoEasyERP/Processed") != 1 || server.Count(t, "GoEasyERP/Skipped") != 1 {
				t.Errorf("inbox %d, processed %d, skipped %d", server.Count(t, "INBOX"), server.Count(t, "GoEasyERP/Processed"), server.Count(t, "GoEasyERP/Skipped"))
			}
		})
	}
}

// A wrong app password is ErrMailboxLogin
func TestMailboxLoginRefused(t *testing.T) {
	server := mailtest.NewIMAPServer(t, "orders@example.com", "app-password", true)
	_, err := server.Open(mail.MailboxConfig{User: "orders@example.com", Password: "wrong"})
	if !errors.Is(err, mail.ErrMailboxLogin) {
		t.Fatalf("err %v, want ErrMailboxLogin", err)
	}
}

// A real connection goes only to an address the mail rule allows: this server itself is refused
func TestMailboxAddressRefused(t *testing.T) {
	server := mailtest.NewIMAPServer(t, "orders@example.com", "app-password", true)
	_, port, _ := splitHostPort(server.Addr)
	_, err := mail.OpenMailbox(mail.MailboxConfig{Server: "127.0.0.1", Port: port, User: "x", Password: "y"})
	var refused *mail.AddressRefusedError
	if !errors.As(err, &refused) {
		t.Fatalf("err %v, want the address refused", err)
	}
}

func splitHostPort(addr string) (string, int, error) {
	var port int
	host := addr
	for i := len(addr) - 1; i >= 0; i-- {
		if addr[i] == ':' {
			host = addr[:i]
			_, err := fmt.Sscanf(addr[i+1:], "%d", &port)
			return host, port, err
		}
	}
	return host, 0, nil
}
