// Package mailtest is a fake IMAP server for tests: an in-memory mailbox on 127.0.0.1 without
// TLS, and the way to open it as the engine would
package mailtest

import (
	"bytes"
	"net"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/mail"
)

// IMAPServer is a running fake mailbox of one user
type IMAPServer struct {
	Addr     string
	User     string
	Password string
	user     *imapmemserver.User
}

// NewIMAPServer starts a fake IMAP server with one user and an INBOX; withMove false leaves
// MOVE out (the client then copies, flags and expunges)
func NewIMAPServer(t *testing.T, user, password string, withMove bool) *IMAPServer {
	t.Helper()
	memServer := imapmemserver.New()
	memUser := imapmemserver.NewUser(user, password)
	err := memUser.Create("INBOX", nil)
	if err != nil {
		t.Fatal(err)
	}
	memServer.AddUser(memUser)
	caps := imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapUIDPlus: {}}
	if withMove {
		caps[imap.CapMove] = struct{}{}
	}
	server := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return memServer.NewSession(), nil, nil
		},
		Caps:         caps,
		InsecureAuth: true,
		Logger:       quietLogger{},
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(ln) }()
	t.Cleanup(func() { _ = server.Close() })
	return &IMAPServer{Addr: ln.Addr().String(), User: user, Password: password, user: memUser}
}

type quietLogger struct{}

func (quietLogger) Printf(string, ...interface{}) {}

// Deliver puts an e-mail into a folder (made when missing)
func (s *IMAPServer) Deliver(t *testing.T, folder string, raw []byte) {
	t.Helper()
	_ = s.user.Create(folder, nil)
	_, err := s.user.Append(folder, literal{bytes.NewReader(raw), int64(len(raw))}, &imap.AppendOptions{})
	if err != nil {
		t.Fatal(err)
	}
}

type literal struct {
	*bytes.Reader
	size int64
}

func (l literal) Size() int64 { return l.size }

// Open opens the fake mailbox as mail.OpenMailbox opens a real one (cfg's login and inbox)
func (s *IMAPServer) Open(cfg mail.MailboxConfig) (*mail.Mailbox, error) {
	conn, err := net.Dial("tcp", s.Addr)
	if err != nil {
		return nil, err
	}
	return mail.OpenMailboxConn(conn, cfg)
}

// Count: the number of e-mails in a folder (0 when it does not exist)
func (s *IMAPServer) Count(t *testing.T, folder string) int {
	t.Helper()
	m, err := s.Open(mail.MailboxConfig{User: s.User, Password: s.Password, Inbox: folder})
	if err != nil {
		return 0
	}
	defer m.Close()
	return m.Count()
}
