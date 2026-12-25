package core

import (
	"context"
	"io"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// Visitor is someone talking to the Telegram bot.
type Visitor struct {
	*Caller
	Again   bool   // this update was handled before
	Memory  []byte // what the bot wrote down about them, as JSON
	Credits int64
}

// Visit finds the person behind an update, and gives them a workspace the first time. An update of
// zero is not remembered.
func (c *Core) Visit(ctx context.Context, telegram, update int64, name string) (*Visitor, error) {
	v := &Visitor{}
	var workspace uuid.UUID
	err := c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		if update != 0 {
			added, err := q.SeeUpdate(ctx, update)
			if err != nil {
				return err
			}
			if v.Again = added == 0; v.Again {
				return nil
			}
		}
		known, err := q.GetVisitor(ctx, telegram)
		if missing(err) {
			// Two first messages at once, or one while signing in on the website, make one account.
			if err := q.LockTelegramPerson(ctx, telegram); err != nil {
				return err
			}
			known, err = q.GetVisitor(ctx, telegram)
		}
		if missing(err) {
			if workspace, err = q.CreateWorkspace(ctx, name); err != nil {
				return err
			}
			v.Memory = []byte("{}")
			return q.SaveVisitor(ctx, dbgen.SaveVisitorParams{TelegramID: telegram, WorkspaceID: workspace})
		}
		workspace, v.Memory = known.WorkspaceID, known.Settings
		return err
	})
	if err != nil || v.Again {
		return v, err
	}
	if v.Caller, err = c.Enter(ctx, workspace, "telegram"); err != nil {
		return nil, err
	}
	if v.Plan != nil {
		v.Credits, _, err = c.Balance(ctx, v.Caller)
	}
	return v, err
}

// Remember changes what the bot knows about someone, such as the voice they chose. What is not
// mentioned stays, and a null is forgotten.
func (c *Core) Remember(ctx context.Context, telegram int64, changes []byte) error {
	return c.queries.SetMemory(ctx, dbgen.SetMemoryParams{TelegramUserID: telegram, Changes: changes})
}

// Library is every public voice, by name.
func (c *Core) Library(ctx context.Context) ([]dbgen.Voice, error) { return c.queries.ListLibrary(ctx) }

// LibrarySample opens the sample of a public voice. The caller must close it.
func (c *Core) LibrarySample(ctx context.Context, id uuid.UUID) (io.ReadCloser, string, error) {
	voice, err := c.queries.GetLibraryVoice(ctx, id)
	if missing(err) {
		return nil, "", fail(NotFound, "There is no such voice.")
	}
	if err != nil {
		return nil, "", err
	}
	return c.sample(ctx, &voice)
}
