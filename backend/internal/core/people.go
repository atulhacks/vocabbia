package core

import (
	"context"
	"crypto/rand"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
	"github.com/atulhacks/vocabbia/backend/internal/signin"
)

// SessionLasts is how long someone stays signed in on one device.
const SessionLasts = 60 * 24 * time.Hour

// SignIn finds or creates the person's account and workspace, and returns a new session token.
func (c *Core) SignIn(ctx context.Context, p signin.Person) (string, error) {
	token := rand.Text() + rand.Text()
	var image *string
	if p.Picture != "" {
		image = &p.Picture
	}
	err := c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		find := fromGoogle
		if p.Telegram != 0 {
			find = fromTelegram
		}
		user, err := find(ctx, q, p, image)
		if err != nil {
			return err
		}
		return q.CreateSession(ctx, dbgen.CreateSessionParams{TokenHash: hash(token), UserID: user, ExpiresAt: time.Now().Add(SessionLasts)})
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

func fromGoogle(ctx context.Context, q *dbgen.Queries, p signin.Person, image *string) (uuid.UUID, error) {
	user, err := q.UpdateGoogleUser(ctx, dbgen.UpdateGoogleUserParams{Name: p.Name, Image: image, GoogleID: p.Google})
	if !missing(err) {
		return user, err
	}
	saved, err := q.SaveUser(ctx, dbgen.SaveUserParams{Name: p.Name, Email: p.Email, Image: image, GoogleID: p.Google})
	if missing(err) {
		return uuid.Nil, fail(TooLate, "This email address already belongs to another account. Please contact support.")
	}
	if err != nil || !saved.Created {
		return saved.ID, err
	}
	_, err = newWorkspace(ctx, q, p.Name, saved.ID)
	return saved.ID, err
}

// fromTelegram also links the person to the bot. Whichever they open first, the website or the bot,
// the other one has the same voices and credits.
func fromTelegram(ctx context.Context, q *dbgen.Queries, p signin.Person, image *string) (uuid.UUID, error) {
	if err := q.LockTelegramPerson(ctx, p.Telegram); err != nil {
		return uuid.Nil, err
	}
	account, err := q.GetTelegramAccount(ctx, p.Telegram)
	if err != nil && !missing(err) {
		return uuid.Nil, err
	}
	if account.UserID != nil {
		return *account.UserID, q.UpdatePerson(ctx, dbgen.UpdatePersonParams{ID: *account.UserID, Name: p.Name, Image: image})
	}
	known := err == nil // The bot met them first, and made their workspace.
	user, err := q.CreatePerson(ctx, dbgen.CreatePersonParams{Name: p.Name, Image: image})
	if err != nil {
		return uuid.Nil, err
	}
	if known {
		err = q.AddOwner(ctx, dbgen.AddOwnerParams{WorkspaceID: account.WorkspaceID, UserID: user})
	} else {
		account.WorkspaceID, err = newWorkspace(ctx, q, p.Name, user)
	}
	if err != nil {
		return uuid.Nil, err
	}
	return user, q.SaveTelegramAccount(ctx, dbgen.SaveTelegramAccountParams{TelegramID: p.Telegram, WorkspaceID: account.WorkspaceID, UserID: user})
}

func newWorkspace(ctx context.Context, q *dbgen.Queries, name string, owner uuid.UUID) (uuid.UUID, error) {
	workspace, err := q.CreateWorkspace(ctx, name)
	if err != nil {
		return uuid.Nil, err
	}
	return workspace, q.AddOwner(ctx, dbgen.AddOwnerParams{WorkspaceID: workspace, UserID: owner})
}

// Session returns who is signed in.
func (c *Core) Session(ctx context.Context, token string) (*dbgen.FindSessionRow, error) {
	who, err := c.queries.FindSession(ctx, hash(token))
	if missing(err) {
		return nil, fail(SignedOut, "Please sign in again.")
	}
	return &who, err
}

// EnterWithSession is Enter for someone signed in on the website.
func (c *Core) EnterWithSession(ctx context.Context, token string) (*Caller, error) {
	who, err := c.Session(ctx, token)
	if err != nil {
		return nil, err
	}
	return c.Enter(ctx, who.WorkspaceID, "web")
}

// SignOut ends one session.
func (c *Core) SignOut(ctx context.Context, token string) error {
	return c.queries.DeleteSession(ctx, hash(token))
}
