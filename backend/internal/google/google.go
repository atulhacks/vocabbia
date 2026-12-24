// Package google finishes "Continue with Google": it trades the one-time code for who the person is.
package google

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const tokenURL = "https://oauth2.googleapis.com/token" //nolint:gosec // An address, not a secret.

// ErrRefused means the code was wrong, used before or too old: signing in again fixes it.
var ErrRefused = errors.New("google did not accept this sign-in")

// Client is one Google sign-in client, made in Google's console.
type Client struct {
	ID     string `env:"GOOGLE_CLIENT_ID"`
	Secret string `env:"GOOGLE_CLIENT_SECRET"`
	URL    string `env:"GOOGLE_TOKEN_URL"` // Only tests change this.
}

// Person is who signed in. The email address has been checked by Google.
type Person struct {
	ID, Name, Email, Picture string
}

// Finish trades the code for a person. redirect and verifier must be the ones the sign-in began with.
func (c Client) Finish(ctx context.Context, code, redirect, verifier string) (Person, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	address := c.URL
	if address == "" {
		address = tokenURL
	}
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "client_id": {c.ID}, "client_secret": {c.Secret},
		"redirect_uri": {redirect}, "code_verifier": {verifier},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return Person{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return Person{}, fmt.Errorf("ask google: %w", err)
	}
	defer func() { _ = answer.Body.Close() }()
	var got struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(answer.Body, 1<<20)).Decode(&got); err != nil {
		return Person{}, fmt.Errorf("google answered %d: %w", answer.StatusCode, err)
	}
	if got.Error == "invalid_grant" {
		return Person{}, ErrRefused
	}
	if answer.StatusCode != http.StatusOK {
		return Person{}, fmt.Errorf("google answered %d: %s", answer.StatusCode, got.Error)
	}
	return c.read(got.IDToken)
}

// read trusts the token's signature because it came straight from Google over HTTPS, never through
// the browser. Everything else is checked.
func (c Client) read(token string) (Person, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Person{}, errors.New("google sent no identity")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Person{}, err
	}
	var claims struct {
		Issuer   string `json:"iss"`
		Audience string `json:"aud"`
		Expires  int64  `json:"exp"`
		Subject  string `json:"sub"`
		Name     string `json:"name"`
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
		Picture  string `json:"picture"`
	}
	if err := json.Unmarshal(raw, &claims); err != nil {
		return Person{}, err
	}
	issued := claims.Issuer == "https://accounts.google.com" || claims.Issuer == "accounts.google.com"
	if !issued || claims.Audience != c.ID || time.Now().Unix() > claims.Expires || claims.Subject == "" {
		return Person{}, errors.New("google's identity is not for us, or is too old")
	}
	if !claims.Verified || claims.Email == "" {
		return Person{}, ErrRefused
	}
	if claims.Name == "" {
		claims.Name, _, _ = strings.Cut(claims.Email, "@")
	}
	return Person{claims.Subject, claims.Name, claims.Email, claims.Picture}, nil
}
