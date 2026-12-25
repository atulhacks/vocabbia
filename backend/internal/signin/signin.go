// Package signin finishes "Continue with Telegram" and "Continue with Google": it trades the
// one-time code someone came back with for who they are. Both speak OpenID Connect.
package signin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrRefused means the code was wrong, used before or too old: signing in again fixes it.
var ErrRefused = errors.New("this sign-in was not accepted")

// Client is what @BotFather or Google's console gives us. Without a secret it is switched off.
type Client struct {
	ID     string `env:"CLIENT_ID"`
	Secret string `env:"CLIENT_SECRET"`
	URL    string `env:"TOKEN_URL"` // Only tests change this.
}

// Clients are the ways to sign in.
type Clients struct {
	Telegram Client `envPrefix:"TELEGRAM_"`
	Google   Client `envPrefix:"GOOGLE_"`
}

// On reports whether this way to sign in is set up.
func (c Client) On() bool { return c.ID != "" && c.Secret != "" }

// Person is who signed in.
type Person struct {
	Google   string // Google's id for them, or empty
	Telegram int64  // Telegram's id for them, or zero
	Name     string
	Email    string // checked by Google. Telegram does not share one.
	Picture  string
}

// Return is what the browser came back with, and what the sign-in began with.
type Return struct {
	Code, Redirect, Verifier string
}

// WithTelegram finishes a sign-in with Telegram.
func (c Clients) WithTelegram(ctx context.Context, r Return) (Person, error) {
	got, err := c.Telegram.finish(ctx, r, "https://oauth.telegram.org/token", true, "https://oauth.telegram.org")
	if err != nil {
		return Person{}, err
	}
	id := got.ID.number()
	if id <= 0 {
		return Person{}, errors.New("telegram did not say who this is")
	}
	if got.Name == "" {
		got.Name = "Friend"
	}
	return Person{Telegram: id, Name: got.Name, Picture: got.Picture}, nil
}

// WithGoogle finishes a sign-in with Google.
func (c Clients) WithGoogle(ctx context.Context, r Return) (Person, error) {
	got, err := c.Google.finish(ctx, r, "https://oauth2.googleapis.com/token", false, "https://accounts.google.com", "accounts.google.com")
	if err != nil {
		return Person{}, err
	}
	if !got.Verified || got.Email == "" {
		return Person{}, ErrRefused
	}
	if got.Name == "" {
		got.Name, _, _ = strings.Cut(got.Email, "@")
	}
	return Person{Google: string(got.Subject), Name: got.Name, Email: got.Email, Picture: got.Picture}, nil
}

type claims struct {
	Issuer   string `json:"iss"`
	Audience either `json:"aud"`
	Expires  either `json:"exp"`
	Subject  either `json:"sub"`
	ID       either `json:"id"` // Telegram only
	Name     string `json:"name"`
	Email    string `json:"email"`
	Verified bool   `json:"email_verified"`
	Picture  string `json:"picture"`
}

// either is a value that may arrive as text or as a number. Telegram's guide shows the id as a
// number, but the real service sends text.
type either string

func (e *either) UnmarshalJSON(raw []byte) error {
	if len(raw) > 0 && raw[0] == '"' {
		return json.Unmarshal(raw, (*string)(e))
	}
	var number json.Number
	if err := json.Unmarshal(raw, &number); err != nil {
		return err
	}
	*e = either(number)
	return nil
}

// number is zero when this is not a whole number.
func (e either) number() int64 {
	n, err := strconv.ParseInt(string(e), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// finish trades the code. basic sends our secret in a header, as Telegram asks, and not in the form.
func (c Client) finish(ctx context.Context, r Return, address string, basic bool, issuers ...string) (claims, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if c.URL != "" {
		address = c.URL
	}
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {r.Code}, "client_id": {c.ID},
		"redirect_uri": {r.Redirect}, "code_verifier": {r.Verifier},
	}
	if !basic {
		form.Set("client_secret", c.Secret)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return claims{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if basic {
		request.SetBasicAuth(c.ID, c.Secret)
	}
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return claims{}, fmt.Errorf("finish signing in: %w", err)
	}
	defer func() { _ = answer.Body.Close() }()
	var got struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(answer.Body, 1<<20)).Decode(&got); err != nil {
		return claims{}, fmt.Errorf("the sign-in service answered %d: %w", answer.StatusCode, err)
	}
	if got.Error == "invalid_grant" {
		return claims{}, ErrRefused
	}
	if answer.StatusCode != http.StatusOK {
		return claims{}, fmt.Errorf("the sign-in service answered %d: %s", answer.StatusCode, got.Error)
	}
	return c.read(got.IDToken, issuers)
}

// read trusts the token's signature because it came straight from the service over HTTPS, never
// through the browser (OpenID Connect Core, 3.1.3.7). Everything else is checked.
func (c Client) read(token string, issuers []string) (claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return claims{}, errors.New("the sign-in service sent no identity")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return claims{}, err
	}
	var got claims
	if err := json.Unmarshal(raw, &got); err != nil {
		return claims{}, err
	}
	if !slices.Contains(issuers, got.Issuer) || string(got.Audience) != c.ID || time.Now().Unix() > got.Expires.number() || got.Subject == "" {
		return claims{}, errors.New("this identity is not for us, or is too old")
	}
	return got, nil
}
