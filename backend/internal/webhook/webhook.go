// Package webhook sends signed messages to customers' own servers, following the Standard Webhooks
// specification. It never lets one of their addresses lead into our own network.
package webhook

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	secretPrefix = "whsec_"
	patience     = 10 * time.Second // how long a customer's server may take to answer
)

// Settings turn webhooks on.
type Settings struct {
	Key      string `env:"SECRETS_KEY"`       // locks the signing secrets in the database
	Anywhere bool   `env:"WEBHOOKS_ANYWHERE"` // Never set this on a real server: it allows local addresses.
}

// Sender is safe for use by many goroutines.
type Sender struct {
	lock     cipher.AEAD // nil when webhooks are off
	anywhere bool
	http     *http.Client
}

// New returns a sender. Without a key, On is false.
func New(s Settings) (*Sender, error) {
	sender := &Sender{anywhere: s.Anywhere}
	if s.Key != "" {
		key := sha256.Sum256([]byte("vocabbia webhooks " + s.Key))
		block, err := aes.NewCipher(key[:])
		if err != nil {
			return nil, err
		}
		if sender.lock, err = cipher.NewGCM(block); err != nil {
			return nil, err
		}
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if !s.Anywhere {
		// Checked at the moment of connecting, after the name was looked up. Checking the name earlier
		// would let someone change where it points in between.
		dialer.ControlContext = func(_ context.Context, _, address string, _ syscall.RawConn) error {
			to, err := netip.ParseAddrPort(address)
			if err != nil || !Public(to.Addr()) || to.Port() != 443 {
				return errPrivate
			}
			return nil
		}
	}
	sender.http = &http.Client{
		Timeout: patience,
		// Following one could lead anywhere, so the address must be the final one.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			Proxy: nil, DialContext: dialer.DialContext, DisableKeepAlives: true,
			TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: patience, MaxResponseHeaderBytes: 64 << 10,
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		},
	}
	return sender, nil
}

// On reports whether webhooks can be used.
func (s *Sender) On() bool { return s.lock != nil }

var errPrivate = errors.New("this address is not on the public internet")

// Ranges that are not ours to reach, besides those that netip knows about.
var closed = func() (all []netip.Prefix) {
	for _, p := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24",
		"203.0.113.0/24", "240.0.0.0/4", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20", "5f00::/16",
	} {
		all = append(all, netip.MustParsePrefix(p))
	}
	return all
}()

// Public reports whether an address is on the open internet.
func Public(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || a.Zone() != "" || !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range closed {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// Check says what is wrong with an address, or returns it tidied up.
func (s *Sender) Check(address string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return "", errors.New("This is not a web address. It should look like https://example.com/webhooks.") //nolint:staticcheck,revive // Shown to people as it is.
	}
	if s.anywhere {
		return u.String(), nil
	}
	if u.Scheme != "https" {
		return "", errors.New("The address must start with https://, so nobody can read along.") //nolint:staticcheck,revive // The same.
	}
	if u.User != nil || u.Fragment != "" || u.Port() != "" && u.Port() != "443" {
		return "", errors.New("Use a plain https:// address, without a password, a # or a port.") //nolint:staticcheck,revive // The same.
	}
	private := errors.New("This address can only be reached from inside a network. Use one on the public internet.") //nolint:staticcheck,revive // The same.
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !Public(ip) {
		return "", private
	}
	if name := strings.ToLower(strings.TrimSuffix(u.Hostname(), ".")); !strings.Contains(name, ".") && !strings.Contains(name, ":") ||
		strings.HasSuffix(name, ".localhost") || strings.HasSuffix(name, ".local") || strings.HasSuffix(name, ".internal") {
		return "", private
	}
	return u.String(), nil
}

// NewSecret makes a signing secret: as people see it, and locked for the database. The endpoint's id
// is part of the lock, so one customer's secret cannot be moved to another.
func (s *Sender) NewSecret(endpoint []byte) (shown string, locked []byte) {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	nonce := make([]byte, s.lock.NonceSize())
	_, _ = rand.Read(nonce)
	return secretPrefix + base64.StdEncoding.EncodeToString(raw), s.lock.Seal(nonce, nonce, raw, endpoint)
}

// Message is one thing to say.
type Message struct {
	ID       string
	URL      string
	Endpoint []byte
	Locked   []byte // the signing secret
	Body     []byte
}

// Answer is what came of it.
type Answer struct {
	Status  int    // zero when there was no answer
	Problem string // empty when it worked
}

// Send delivers a message once.
func (s *Sender) Send(ctx context.Context, m Message) (Answer, error) {
	if s.lock == nil || len(m.Locked) < s.lock.NonceSize() {
		return Answer{}, errors.New("webhooks are not set up")
	}
	key, err := s.lock.Open(nil, m.Locked[:s.lock.NonceSize()], m.Locked[s.lock.NonceSize():], m.Endpoint)
	if err != nil {
		return Answer{}, fmt.Errorf("unlock a signing secret: %w", err)
	}
	now := time.Now()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, m.URL, bytes.NewReader(m.Body))
	if err != nil {
		return Answer{Problem: "The address could not be used."}, nil
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "Vocabbia-Webhooks/1.0")
	request.Header.Set("webhook-id", m.ID)
	request.Header.Set("webhook-timestamp", strconv.FormatInt(now.Unix(), 10))
	request.Header.Set("webhook-signature", Sign(key, m.ID, now, m.Body))
	answer, err := s.http.Do(request)
	if err != nil {
		return Answer{Problem: explain(err)}, nil
	}
	defer func() { _ = answer.Body.Close() }()
	_, _ = io.CopyN(io.Discard, answer.Body, 64<<10)
	switch {
	case answer.StatusCode >= 200 && answer.StatusCode < 300:
		return Answer{Status: answer.StatusCode}, nil
	case answer.StatusCode >= 300 && answer.StatusCode < 400:
		return Answer{answer.StatusCode, "Your server sent us to another address. Give us the final one."}, nil
	}
	return Answer{answer.StatusCode, fmt.Sprintf("Your server answered %d. We need a 2xx answer.", answer.StatusCode)}, nil
}

// Sign makes the signature header.
func Sign(key []byte, id string, at time.Time, body []byte) string {
	mac := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(mac, "%s.%d.", id, at.Unix())
	mac.Write(body)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// explain says what went wrong without repeating anything about our own network.
func explain(err error) string {
	var dns *net.DNSError
	var slow net.Error
	var certificate *tls.CertificateVerificationError
	switch {
	case errors.Is(err, errPrivate):
		return "This address leads to a private network, so we did not call it."
	case errors.As(err, &dns):
		return "We could not find this address."
	case errors.As(err, &certificate):
		return "The certificate of this address is not valid."
	case errors.As(err, &slow) && slow.Timeout():
		return "Your server took longer than 10 seconds."
	}
	return "We could not connect to your server."
}
