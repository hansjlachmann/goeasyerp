package mail

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// MailboxConfig is an IMAP mailbox: the server (TLS only), the login and the folder new
// e-mails arrive in
type MailboxConfig struct {
	Server   string
	Port     int // 993 when 0
	User     string
	Password string
	Inbox    string // INBOX when blank
	// TLSConfig: tests only (their certificate); nil verifies the server's certificate for its name
	TLSConfig *tls.Config
}

// MailboxMessage is a message of the inbox: its UID and size, not its contents
type MailboxMessage struct {
	UID  uint32
	Size int64
}

// ErrMailboxLogin: the server refused the login (a wrong address or app password)
var ErrMailboxLogin = errors.New("the mailbox login was refused")

// mailboxTimeout: how long one IMAP command may take
var mailboxTimeout = 60 * time.Second

// Mailbox is a connection to an IMAP mailbox with its inbox selected
type Mailbox struct {
	client  *imapclient.Client
	inbox   string
	delim   string
	folders map[string]bool
	count   uint32
}

// OpenMailbox connects to the server over TLS — to an address the mail rule allows, as for
// SMTP —, logs in and selects the inbox
func OpenMailbox(cfg MailboxConfig) (*Mailbox, error) {
	host := strings.TrimSpace(cfg.Server)
	port := cfg.Port
	if port == 0 {
		port = 993
	}
	conn, err := dialChecked(host, strconv.Itoa(port), mailboxTimeout)
	if err != nil {
		return nil, err
	}
	tlsConfig := cfg.TLSConfig
	if tlsConfig == nil {
		tlsConfig = &tls.Config{ServerName: strings.Trim(host, "[]"), MinVersion: tls.VersionTLS12}
	}
	tlsConn := tls.Client(conn, tlsConfig)
	_ = tlsConn.SetDeadline(time.Now().Add(mailboxTimeout))
	err = tlsConn.Handshake()
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = tlsConn.SetDeadline(time.Time{})
	return OpenMailboxConn(tlsConn, cfg)
}

// OpenMailboxConn logs in and selects the inbox on a connection already made (tests: a fake
// server without TLS)
func OpenMailboxConn(conn net.Conn, cfg MailboxConfig) (*Mailbox, error) {
	client := imapclient.New(conn, &imapclient.Options{})
	m := &Mailbox{client: client, inbox: cfg.Inbox, folders: map[string]bool{}}
	if m.inbox == "" {
		m.inbox = "INBOX"
	}
	err := m.timed(client.WaitGreeting)
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	err = m.timed(func() error { return client.Login(cfg.User, cfg.Password).Wait() })
	if err != nil {
		_ = client.Close()
		var imapErr *imap.Error
		if errors.As(err, &imapErr) && imapErr.Type == imap.StatusResponseTypeNo {
			return nil, ErrMailboxLogin
		}
		return nil, err
	}
	err = m.timed(func() error {
		data, err := client.Select(m.inbox, nil).Wait()
		if err == nil {
			m.count = data.NumMessages
		}
		return err
	})
	if err != nil {
		_ = m.Close()
		return nil, fmt.Errorf("the folder %s cannot be opened: %w", m.inbox, err)
	}
	return m, nil
}

// timed runs an IMAP command; one that takes longer than mailboxTimeout closes the connection
// (the command then ends with an error)
func (m *Mailbox) timed(command func() error) error {
	timer := time.AfterFunc(mailboxTimeout, func() { _ = m.client.Close() })
	defer timer.Stop()
	return command()
}

// Count: the number of messages in the inbox when it was selected
func (m *Mailbox) Count() int {
	return int(m.count)
}

// Messages: the inbox's messages, oldest first (by UID), at most max (0: all)
func (m *Mailbox) Messages(max int) ([]MailboxMessage, error) {
	var uids []imap.UID
	err := m.timed(func() error {
		data, err := m.client.UIDSearch(&imap.SearchCriteria{}, nil).Wait()
		if err == nil {
			uids = data.AllUIDs()
		}
		return err
	})
	if err != nil || len(uids) == 0 {
		return nil, err
	}
	if max > 0 && len(uids) > max {
		uids = uids[:max]
	}
	var buffers []*imapclient.FetchMessageBuffer
	err = m.timed(func() error {
		var err error
		buffers, err = m.client.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{UID: true, RFC822Size: true}).Collect()
		return err
	})
	if err != nil {
		return nil, err
	}
	sizes := map[imap.UID]int64{}
	for _, buffer := range buffers {
		sizes[buffer.UID] = buffer.RFC822Size
	}
	messages := make([]MailboxMessage, 0, len(uids))
	for _, uid := range uids {
		messages = append(messages, MailboxMessage{UID: uint32(uid), Size: sizes[uid]})
	}
	return messages, nil
}

// Fetch: a message's whole text (RFC 822), without marking it read
func (m *Mailbox) Fetch(uid uint32) ([]byte, error) {
	section := &imap.FetchItemBodySection{Peek: true}
	var raw []byte
	err := m.timed(func() error {
		buffers, err := m.client.Fetch(imap.UIDSetNum(imap.UID(uid)), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{section}}).Collect()
		if err != nil {
			return err
		}
		if len(buffers) == 0 {
			return fmt.Errorf("message %d is no longer in the folder", uid)
		}
		raw = buffers[0].FindBodySection(section)
		return nil
	})
	return raw, err
}

// Move moves a message to a folder below the prefix (prefix/name, made when missing): MOVE, or
// COPY + \Deleted + EXPUNGE where the server has no MOVE
func (m *Mailbox) Move(uid uint32, prefix, name string) error {
	folder, err := m.ensureFolder(prefix, name)
	if err != nil {
		return err
	}
	return m.timed(func() error {
		_, err := m.client.Move(imap.UIDSetNum(imap.UID(uid)), folder).Wait()
		return err
	})
}

// Folders: the mailbox's folders
func (m *Mailbox) Folders() ([]string, error) {
	var list []*imap.ListData
	err := m.timed(func() error {
		var err error
		list, err = m.client.List("", "*", nil).Collect()
		return err
	})
	if err != nil {
		return nil, err
	}
	var folders []string
	for _, data := range list {
		folders = append(folders, data.Mailbox)
		m.folders[data.Mailbox] = true
		if m.delim == "" && data.Delim != 0 {
			m.delim = string(data.Delim)
		}
	}
	return folders, nil
}

// ensureFolder: the folder's full name (prefix, the server's separator, name), made when missing
func (m *Mailbox) ensureFolder(prefix, name string) (string, error) {
	if m.delim == "" {
		_, err := m.Folders()
		if err != nil {
			return "", err
		}
		if m.delim == "" {
			m.delim = "/"
		}
	}
	prefix = strings.Trim(strings.TrimSpace(prefix), m.delim)
	folder := name
	if prefix != "" {
		folder = prefix + m.delim + name
	}
	if m.folders[folder] {
		return folder, nil
	}
	if prefix != "" && !m.folders[prefix] {
		err := m.create(prefix)
		if err != nil {
			return "", err
		}
	}
	err := m.create(folder)
	if err != nil {
		return "", err
	}
	return folder, nil
}

// create makes a folder; one that already exists is fine
func (m *Mailbox) create(folder string) error {
	err := m.timed(func() error { return m.client.Create(folder, nil).Wait() })
	var imapErr *imap.Error
	if err != nil && errors.As(err, &imapErr) && imapErr.Code == imap.ResponseCodeAlreadyExists {
		err = nil
	}
	if err != nil {
		return fmt.Errorf("the folder %s cannot be made: %w", folder, err)
	}
	m.folders[folder] = true
	return nil
}

// Close logs out and closes the connection
func (m *Mailbox) Close() error {
	_ = m.timed(func() error { return m.client.Logout().Wait() })
	return m.client.Close()
}
