package llm

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/mail"
)

// An AI Provider's Base URL is a setting a user enters, so the server connects only to the
// addresses it may connect to as a mail server (S49, foundation/mail): never itself (loopback),
// the link-local network (the cloud metadata service), unspecified or multicast addresses;
// private ones too with SMTP_BLOCK_PRIVATE=true. The name is resolved, every address checked,
// and the connection made to the address checked.

// AddressRefusedError: the provider's address is one the server does not connect to
type AddressRefusedError struct {
	Host   string
	IP     net.IP
	Reason string
}

func (e *AddressRefusedError) Error() string {
	return fmt.Sprintf("the AI service %s (%s) is not allowed: %s", e.Host, e.IP, e.Reason)
}

// checkAddress is the rule (tests of this package allow their loopback service)
var checkAddress = func(ip net.IP) string { return mail.CheckAddress(ip, mail.BlockPrivate()) }

// dialChecked connects to the first allowed address of the host in address ("host:port")
func dialChecked(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	var refused, lastErr error
	for _, a := range addrs {
		reason := checkAddress(a.IP)
		if reason != "" {
			if refused == nil {
				refused = &AddressRefusedError{Host: host, IP: a.IP, Reason: reason}
			}
			continue
		}
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(a.IP.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	if refused != nil {
		return nil, refused
	}
	return nil, fmt.Errorf("the AI service %s has no address", host)
}

// CheckedHTTPClient is the HTTP client of the AI providers: connections only to allowed
// addresses, no proxy from the environment, no redirects (the API never redirects; a redirect
// could lead to an address not checked by name)
func CheckedHTTPClient() *http.Client {
	transport := &http.Transport{
		DialContext:           dialChecked,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
