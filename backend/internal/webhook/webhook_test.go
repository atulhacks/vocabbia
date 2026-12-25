package webhook

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

// The example that every Standard Webhooks library is tested with.
func TestSignsLikeEveryoneElse(t *testing.T) {
	key, _ := base64.StdEncoding.DecodeString("MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw")
	got := Sign(key, "msg_p5jXN8AQM9LWM0D4loKWxJek", time.Unix(1614265330, 0), []byte(`{"test": 2432232314}`))
	if got != "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=" {
		t.Error(got)
	}
}

func TestOnlyThePublicInternetIsReachable(t *testing.T) {
	for address, want := range map[string]bool{
		"8.8.8.8": true, "2606:4700::1111": true, "127.0.0.1": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false,
		"169.254.169.254": false, "100.64.1.1": false, "0.0.0.0": false, "255.255.255.255": false, "224.0.0.1": false,
		"::1": false, "::": false, "fe80::1": false, "fd00::1": false, "::ffff:127.0.0.1": false, "::ffff:10.0.0.1": false,
		"64:ff9b::a00:1": false, "2002:a00:1::": false, "fe80::1%eth0": false,
	} {
		if got := Public(netip.MustParseAddr(address)); got != want {
			t.Errorf("%s: public %v, want %v", address, got, want)
		}
	}
}

func TestChecksAddresses(t *testing.T) {
	s, err := New(Settings{Key: "k"})
	if err != nil {
		t.Fatal(err)
	}
	for _, good := range []string{"https://example.com/hooks", " https://example.com:443/a?b=c "} {
		if _, err := s.Check(good); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	for _, bad := range []string{
		"", "example.com", "http://example.com", "ftp://example.com", "https://", "https://me:pass@example.com", "https://example.com:8443", "https://example.com/#a",
		"https://localhost", "https://vocabbia-api:4000", "https://vocabbia-api", "https://127.0.0.1/", "https://[::1]/", "https://10.0.0.1", "https://db.internal", "https://printer.local.",
	} {
		if _, err := s.Check(bad); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

// Even a name that passed the check must not lead inside, because names can change where they point.
func TestNeverConnectsInside(t *testing.T) {
	called := false
	inside := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer inside.Close()
	s, _ := New(Settings{Key: "k"})
	at, _ := url.Parse(inside.URL)
	for _, address := range []string{inside.URL, "https://localhost:" + at.Port(), "https://2130706433:" + at.Port()} {
		_, locked := s.NewSecret([]byte("a"))
		answer, err := s.Send(t.Context(), Message{ID: "msg_1", URL: address, Endpoint: []byte("a"), Locked: locked, Body: []byte("{}")})
		if err != nil || answer.Problem == "" || called {
			t.Errorf("%s: %+v, %v, called %v", address, answer, err, called)
		}
	}
}

func TestASecretBelongsToOneEndpoint(t *testing.T) {
	s, _ := New(Settings{Key: "k", Anywhere: true})
	shown, locked := s.NewSecret([]byte("a"))
	if !strings.HasPrefix(shown, "whsec_") || strings.Contains(string(locked), shown) {
		t.Error("the secret is not locked")
	}
	if _, err := s.Send(t.Context(), Message{ID: "m", URL: "http://127.0.0.1:1", Endpoint: []byte("b"), Locked: locked}); err == nil {
		t.Error("another endpoint could use the secret")
	}
	other, _ := New(Settings{Key: "different", Anywhere: true})
	if _, err := other.Send(t.Context(), Message{ID: "m", URL: "http://127.0.0.1:1", Endpoint: []byte("a"), Locked: locked}); err == nil {
		t.Error("another key could unlock the secret")
	}
}
