package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
	"github.com/atulhacks/vocabbia/backend/internal/telegram"
)

// The team is told in Telegram when something needs them, and again when it is over.

const (
	lasting  = 2 * time.Minute  // a problem that goes away sooner, such as during an update, is not worth a message
	reminder = 12 * time.Hour   // for a problem that nobody has fixed
	lowAt    = 150_000          // Cartesia credits, about one Creator customer's month
	askEvery = 15 * time.Minute // how often Cartesia is asked what is left
	tryEvery = 5 * time.Minute  // how often a file is saved to see if that still works
)

type alert struct{ name, title string }

// Watch looks for trouble once. It is safe to call from every copy of the API, every minute.
func (c *Core) Watch(ctx context.Context, worker func(context.Context) (bool, error)) error {
	found, err := c.trouble(ctx, worker)
	if err != nil {
		return err
	}
	return c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		if mine, err := q.LockAlerts(ctx); err != nil || !mine {
			return err
		}
		people, err := q.WhomToTell(ctx)
		if err != nil {
			return err
		}
		names := make([]string, len(found))
		for i, a := range found {
			names[i] = a.name
			row, err := q.SeeAlert(ctx, dbgen.SeeAlertParams{Name: a.name, Title: a.title})
			if err != nil {
				return err
			}
			fresh := row.ToldAt == nil && time.Since(row.Since) >= lasting
			again := row.ToldAt != nil && time.Since(*row.ToldAt) >= reminder
			if (fresh || again) && c.tellTeam(ctx, people, "⚠️ "+safe(a.title)) {
				if err := q.AlertTold(ctx, a.name); err != nil {
					return err
				}
			}
		}
		over, err := q.ClearAlerts(ctx, names)
		if err != nil {
			return err
		}
		for _, a := range over {
			if a.ToldAt != nil {
				c.tellTeam(ctx, people, "✅ Over: "+safe(a.Title))
			}
		}
		return c.tellAboutMessages(ctx, q, people)
	})
}

func (c *Core) trouble(ctx context.Context, worker func(context.Context) (bool, error)) (found []alert, err error) {
	add := func(when bool, name, title string, parts ...any) {
		if when {
			found = append(found, alert{name, fmt.Sprintf(title, parts...)})
		}
	}
	working, err := worker(ctx)
	if err != nil {
		return nil, err
	}
	now, err := c.queries.Trouble(ctx)
	if err != nil {
		return nil, err
	}
	add(!working, "worker", "The worker has stopped. Long scripts, renewals and webhooks are waiting. Check it on Render.")
	add(now.Failed >= 5 && now.Failed*5 >= now.Jobs, "failing", "%d of the last %d requests failed. Check Cartesia and the API's logs.", now.Failed, now.Jobs)
	add(now.Late > 0, "late", "%d long scripts have waited more than ten minutes.", now.Late)
	add(now.Notices > 0, "notices", "%d payment notices from Razorpay were not handled.", now.Notices)

	sold, err := c.queries.CreditsSold(ctx, [16]byte{})
	if err != nil {
		return nil, err
	}
	add(sold*10 >= c.forSale*9, "full", "Nine tenths of the credits for sale are promised. Selling pauses when they run out.")

	add(c.shelfBroken(ctx), "storage", "Audio can’t be saved or played, and cloning and long scripts fail. The storage key was refused or Cloudflare R2 is down. Check S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY on Render.")

	if left, known := c.leftAtProvider(ctx); known {
		add(left < lowAt, "credits", "Fewer than %d credits are left at Cartesia. When they run out, nobody can make speech.", lowAt)
	}
	return found, nil
}

// shelfBroken tries the file storage now and then, and every time while it is broken.
func (c *Core) shelfBroken(ctx context.Context) bool {
	if c.store == nil {
		return false
	}
	c.shelf.Lock()
	defer c.shelf.Unlock()
	if c.shelf.broken || time.Since(c.shelf.asked) >= tryEvery {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		err := c.store.Check(ctx)
		c.shelf.asked, c.shelf.broken = time.Now(), err != nil
		if err != nil {
			c.log.Error("the file storage refused", "problem", err.Error())
		}
	}
	return c.shelf.broken
}

// leftAtProvider remembers the answer for a while. When Cartesia does not answer, the last one counts.
func (c *Core) leftAtProvider(ctx context.Context) (int64, bool) {
	if !c.office.On() {
		return 0, false
	}
	c.balance.Lock()
	defer c.balance.Unlock()
	if time.Since(c.balance.asked) >= askEvery {
		c.balance.asked = time.Now()
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if left, err := c.office.Balance(ctx); err == nil {
			c.balance.left, c.balance.known = left, true
		} else {
			c.log.Warn("cartesia did not say what is left", "problem", err.Error())
		}
	}
	return c.balance.left, c.balance.known
}

var topics = map[string]string{
	"misuse": "🚨 Someone reports a misused voice", "payment": "💬 A question about a payment", "privacy": "🔐 A question about personal data", "help": "💬 Someone asks for help",
}

func (c *Core) tellAboutMessages(ctx context.Context, q *dbgen.Queries, people []int64) error {
	untold, err := q.UntoldMessages(ctx)
	if err != nil {
		return err
	}
	// The worst first.
	slices.SortStableFunc(untold, func(a, b dbgen.UntoldMessagesRow) int {
		return boolToInt(b.Topic == "misuse") - boolToInt(a.Topic == "misuse")
	})
	for _, m := range untold {
		if !c.tellTeam(ctx, people, fmt.Sprintf("<b>%s</b>\n%s\n\nAnswer it in the admin panel, under Inbox.", topics[m.Topic], safe(shorten(m.Details, 300)))) {
			return nil // Nobody could be told. The next minute tries again.
		}
		if err := q.MessageTold(ctx, m.ID); err != nil {
			return err
		}
	}
	return nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// tellTeam says whether at least one admin got the message.
func (c *Core) tellTeam(ctx context.Context, people []int64, text string) (told bool) {
	for _, person := range people {
		err := c.telegram.Say(ctx, person, text)
		if err == nil {
			told = true
		} else if !errors.Is(err, telegram.ErrNotSetUp) {
			c.log.Warn("an admin was not told", "problem", err.Error())
		}
	}
	return told
}
