package cartesia

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// These need an admin key, which cannot make speech. A speech key cannot ask for them.

// On says whether there is a key at all.
func (c *Client) On() bool { return c.key != "" }

// Day is what we used on one day, counted in UTC.
type Day struct {
	Start   time.Time `json:"start_ts"`
	Credits int64     `json:"credits"`
}

// Balance is how many credits our account has left.
func (c *Client) Balance(ctx context.Context) (int64, error) {
	var said struct {
		Left int64 `json:"remaining_credits"`
	}
	return said.Left, c.json(ctx, http.MethodGet, "/balance", "", nil, &said)
}

// Used is what every day between two moments cost us.
func (c *Client) Used(ctx context.Context, from, until time.Time) ([]Day, error) {
	var said struct{ Data []Day }
	query := url.Values{"start_ts": {from.Format(time.RFC3339)}, "end_ts": {until.Format(time.RFC3339)}, "interval": {"day"}}
	err := c.json(ctx, http.MethodGet, "/usage/credits?"+query.Encode(), "", nil, &said)
	return said.Data, err
}
