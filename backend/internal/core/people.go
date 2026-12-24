package core

import (
	"context"
	"crypto/rand"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
	"github.com/atulhacks/vocabbia/backend/internal/google"
)

// SessionLasts is how long someone stays signed in on one device.
const SessionLasts = 60 * 24 * time.Hour

// SignIn finds or creates the person's account and workspace, and returns a new session token.
func (c *Core) SignIn(ctx context.Context, p google.Person) (string, error) {
	token := rand.Text() + rand.Text()
	var image *string
	if p.Picture != "" {
		image = &p.Picture
	}
	err := c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		user, err := q.UpdateGoogleUser(ctx, dbgen.UpdateGoogleUserParams{Name: p.Name, Image: image, GoogleID: p.ID})
		if missing(err) {
			var saved dbgen.SaveUserRow
			saved, err = q.SaveUser(ctx, dbgen.SaveUserParams{Name: p.Name, Email: p.Email, Image: image, GoogleID: p.ID})
			if missing(err) {
				return fail(TooLate, "This email address already belongs to another account. Please contact support.")
			}
			user = saved.ID
			if err == nil && saved.Created {
				workspace, err := q.CreateWorkspace(ctx, p.Name)
				if err != nil {
					return err
				}
				if err := q.AddOwner(ctx, dbgen.AddOwnerParams{WorkspaceID: workspace, UserID: user}); err != nil {
					return err
				}
			}
		}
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
