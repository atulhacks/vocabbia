// Package telegram does the few things that the API needs from Telegram itself: returning Stars from
// the admin panel, and telling the team when something is wrong. The bot does everything else.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// What went wrong, in terms the rest of the program can act on.
var (
	ErrNotSetUp    = errors.New("the bot's token is not set")
	ErrUnavailable = errors.New("telegram is not answering")
	ErrRefused     = errors.New("telegram refused the request")
)

// Client is safe for use by many goroutines.
type Client struct {
	token, address string
	http           *http.Client
}

// New returns a client. Without a token, it always answers ErrNotSetUp. Only tests change the address.
func New(token, address string) *Client {
	if address == "" {
		address = "https://api.telegram.org"
	}
	return &Client{token, address, &http.Client{Timeout: 15 * time.Second}}
}

// Refund gives someone all the Stars of one payment back.
func (c *Client) Refund(ctx context.Context, person int64, charge string) error {
	err := c.ask(ctx, "refundStarPayment", map[string]any{"user_id": person, "telegram_payment_charge_id": charge})
	if err != nil && strings.Contains(err.Error(), "ALREADY_REFUNDED") {
		return nil
	}
	return err
}

// StopRenewal ends a plan once the month that was paid for is over.
func (c *Client) StopRenewal(ctx context.Context, person int64, charge string) error {
	err := c.ask(ctx, "editUserStarSubscription", map[string]any{"user_id": person, "telegram_payment_charge_id": charge, "is_canceled": true})
	if err != nil && strings.Contains(err.Error(), "NOT_MODIFIED") {
		return nil
	}
	return err
}

// Say writes to someone who has used the bot. The text may have Telegram's own HTML in it.
func (c *Client) Say(ctx context.Context, chat int64, text string) error {
	return c.ask(ctx, "sendMessage", map[string]any{"chat_id": chat, "text": text, "parse_mode": "HTML"})
}

func (c *Client) ask(ctx context.Context, method string, send map[string]any) error {
	if c.token == "" {
		return ErrNotSetUp
	}
	raw, err := json.Marshal(send)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.address+"/bot"+c.token+"/"+method, bytes.NewReader(raw))
	if err != nil {
		return errors.New("the bot's token or address is not valid") // The real error has the token in it.
	}
	request.Header.Set("Content-Type", "application/json")
	answer, err := c.http.Do(request)
	if err != nil {
		return ErrUnavailable // The same here.
	}
	defer func() { _ = answer.Body.Close() }()
	var said struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(io.LimitReader(answer.Body, 1<<20)).Decode(&said); err != nil || answer.StatusCode >= 500 || answer.StatusCode == http.StatusTooManyRequests {
		return ErrUnavailable
	}
	if !said.OK {
		return fmt.Errorf("%w: %s", ErrRefused, said.Description)
	}
	return nil
}
