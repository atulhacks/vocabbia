package core

import (
	"context"
	"html"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// People can write to us without an account: to report a voice that was copied without permission, or
// to ask for help.

const (
	messagesPerHour = 5   // from one address
	messagesInAll   = 200 // from everyone, so a flood cannot fill the database
)

// Message is something a person wrote to us.
type Message struct {
	Topic, Name, Email, Details string
	Link                        string // to the voice or recording it is about
	Session, Address            string
}

var sharedLink = regexp.MustCompile(`/v/([A-Za-z0-9_-]{4,64})`)

// WriteToUs keeps a message for the team, who hear about it within a minute.
func (c *Core) WriteToUs(ctx context.Context, m Message) (uuid.UUID, error) {
	sender := hash("message from " + m.Address)
	recent, err := c.queries.CountMessages(ctx, sender)
	if err != nil {
		return uuid.Nil, err
	}
	if recent.Own >= messagesPerHour || recent.Everyone >= messagesInAll {
		return uuid.Nil, &Error{Code: RateLimited, Message: "That is a lot of messages. Please wait an hour, then try again.", RetryAfter: time.Hour}
	}
	saved := dbgen.SaveMessageParams{
		Topic: m.Topic, Name: strings.TrimSpace(m.Name), Email: strings.TrimSpace(m.Email), Details: strings.TrimSpace(m.Details), Link: strings.TrimSpace(m.Link), Sender: sender,
	}
	if m.Session != "" {
		if who, err := c.Session(ctx, m.Session); err == nil {
			saved.WorkspaceID = &who.WorkspaceID
		}
	}
	if found := sharedLink.FindStringSubmatch(m.Link); found != nil {
		if share, err := c.queries.FindShare(ctx, found[1]); err == nil {
			saved.VoiceID = &share.Voice.ID
		}
	}
	return c.queries.SaveMessage(ctx, saved)
}

// Messages lists what people wrote, newest first.
func (c *Core) Messages(ctx context.Context, status string, before *uuid.UUID, limit int32) ([]dbgen.ListMessagesRow, error) {
	return c.queries.ListMessages(ctx, dbgen.ListMessagesParams{Before: before, Status: status, PageSize: limit})
}

// CloseMessage records what was done about a message, or opens it again.
func (c *Core) CloseMessage(ctx context.Context, staff *Staff, id uuid.UUID, status, note string) error {
	return c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		changed, err := q.CloseMessage(ctx, dbgen.CloseMessageParams{ID: id, Status: status, Note: note})
		if err != nil {
			return err
		}
		if changed == 0 {
			return fail(NotFound, "There is no such message.")
		}
		return staff.note(ctx, q, "message."+status, "message", id, map[string]any{"reason": note})
	})
}

// Erase deletes a person's account and everything they made. It cannot be undone. Payments are kept
// without a name, because accounts have to be.
func (c *Core) Erase(ctx context.Context, staff *Staff, workspace uuid.UUID, reason string) error {
	who, err := c.queries.GetCustomer(ctx, workspace)
	if missing(err) {
		return fail(NotFound, "There is no such customer.")
	}
	if err != nil {
		return err
	}
	if who.Role != "customer" {
		return fail(TooLate, "This person is on the team. Take them off it first.")
	}
	// Money first: nobody may go on paying for an account that is gone.
	has, err := c.queries.LiveSubscription(ctx, workspace)
	if err != nil && !missing(err) {
		return err
	}
	if err == nil {
		if !has.CancelAtPeriodEnd {
			if err := c.EndPlan(ctx, staff, workspace, "The account is being deleted"); err != nil {
				return err
			}
		}
		if err := c.queries.EndSubscription(ctx, dbgen.EndSubscriptionParams{ID: has.ID, Status: "cancelled"}); err != nil {
			return err
		}
	}
	voices, err := c.queries.OwnVoices(ctx, &workspace)
	if err != nil {
		return err
	}
	for _, voice := range voices {
		if err := c.DeleteVoice(ctx, &Caller{Workspace: workspace}, voice); err != nil {
			return err
		}
	}
	if _, provided, err := c.words(ctx, c.queries, workspace); err != nil {
		return err
	} else if provided != "" {
		if _, err := c.provider.SaveWords(ctx, provided, "deleted", []cartesia.Word{}); err != nil {
			return providerError(err)
		}
	}
	return c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		if _, err := q.EraseWorkspace(ctx, workspace); err != nil {
			return err
		}
		return staff.note(ctx, q, "customer.erased", "workspace", workspace, map[string]any{"reason": reason})
	})
}

func safe(text string) string { return html.EscapeString(text) }

func shorten(text string, limit int) string {
	letters := []rune(text)
	if len(letters) <= limit {
		return text
	}
	return string(letters[:limit]) + "…"
}
