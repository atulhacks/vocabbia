package api

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// Key is an API key without its secret.
type Key struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Hint        string     `json:"hint"`
	Scopes      []string   `json:"scopes"`
	CreditLimit *int64     `json:"credit_limit"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	ExpiresAt   *time.Time `json:"expires_at"`
	CreatedAt   time.Time  `json:"created_at"`
	Used        int64      `json:"credits_used" doc:"Since the plan last renewed."`
}

// KeyList is every key that works, and where to use them.
type KeyList struct {
	Items   []Key  `json:"items" nullable:"false"`
	Address string `json:"address"`
}

// registerInternal is for the website and the bot, which have already checked who is asking.
func registerInternal(api huma.API, rules *core.Core, secrets Secrets) {
	internal := huma.NewGroup(api, "/internal")
	internal.UseMiddleware(withSecret(secrets.Internal))
	internal.UseSimpleModifier(func(op *huma.Operation) {
		op.Hidden = true
		op.Security = []map[string][]string{{"Internal": {}}}
	})
	enter := func(ctx context.Context, public string) (*core.Caller, error) {
		id, err := parseID("ws", public)
		if err != nil {
			return nil, err
		}
		return rules.Enter(ctx, id, "web")
	}

	huma.Register(internal, huma.Operation{
		OperationID: "create-workspace", Method: http.MethodPost, Path: "/workspaces", DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *struct {
		Body struct {
			Name string `json:"name" minLength:"1" maxLength:"100"`
		}
	}) (*body[struct {
		ID string `json:"id"`
	}], error) {
		id, err := rules.CreateWorkspace(ctx, in.Body.Name)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(struct {
			ID string `json:"id"`
		}{publicID("ws", id)}), nil
	})

	huma.Register(internal, huma.Operation{
		OperationID: "redeem-code", Method: http.MethodPost, Path: "/workspaces/{id}/redeem", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			Code string `json:"code" maxLength:"60"`
		}
	}) (*struct{}, error) {
		who, err := enter(ctx, in.ID)
		if err == nil {
			// Counts against the limit per minute, which also stops anyone from guessing codes.
			err = rules.Allow(ctx, who, core.UsageRead)
		}
		if err == nil {
			err = rules.Redeem(ctx, who.Workspace, in.Body.Code)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})

	huma.Register(internal, huma.Operation{
		OperationID: "create-key", Method: http.MethodPost, Path: "/workspaces/{id}/keys", DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			Name        string     `json:"name" minLength:"1" maxLength:"60"`
			Scopes      []string   `json:"scopes,omitempty"`
			CreditLimit *int64     `json:"credit_limit,omitempty" minimum:"1"`
			ExpiresAt   *time.Time `json:"expires_at,omitempty"`
		}
	}) (*body[struct {
		ID     string `json:"id"`
		Secret string `json:"secret" doc:"Shown once."`
	}], error) {
		for _, s := range in.Body.Scopes {
			if !slices.Contains(core.AllScopes, s) {
				return nil, refuse(ctx, core.InvalidRequest, "There is no such permission.", map[string]any{"supported": core.AllScopes})
			}
		}
		who, err := enter(ctx, in.ID)
		if err != nil {
			return nil, explain(ctx, err)
		}
		secret, row, err := rules.CreateKey(ctx, who, core.NewKey{Name: in.Body.Name, Scopes: in.Body.Scopes, CreditLimit: in.Body.CreditLimit, ExpiresAt: in.Body.ExpiresAt})
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(struct {
			ID     string `json:"id"`
			Secret string `json:"secret" doc:"Shown once."`
		}{publicID("key", row.ID), secret}), nil
	})

	huma.Register(internal, huma.Operation{
		OperationID: "list-keys", Method: http.MethodGet, Path: "/workspaces/{id}/keys",
	}, func(ctx context.Context, in *IDInput) (*body[KeyList], error) {
		who, err := enter(ctx, in.ID)
		if err != nil {
			return nil, explain(ctx, err)
		}
		keys, err := rules.Keys(ctx, who)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(KeyList{Address: secrets.Address, Items: each(keys, func(k *dbgen.ListKeysRow) Key {
			return Key{publicID("key", k.ID), k.Name, k.KeyHint, k.Scopes, k.CreditLimit, k.LastUsedAt, k.ExpiresAt, k.CreatedAt, k.Used}
		})}), nil
	})

	huma.Register(internal, huma.Operation{
		OperationID: "revoke-key", Method: http.MethodDelete, Path: "/workspaces/{id}/keys/{key}",
	}, func(ctx context.Context, in *struct {
		IDInput
		Key string `path:"key"`
	}) (*struct{}, error) {
		who, err := enter(ctx, in.ID)
		var key uuid.UUID
		if err == nil {
			key, err = parseID("key", in.Key)
		}
		if err == nil {
			err = rules.RevokeKey(ctx, who, key)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})
}

// AccessCode is a code without its secret.
type AccessCode struct {
	ID         string     `json:"id"`
	Hint       string     `json:"hint" doc:"The last four letters."`
	Plan       string     `json:"plan"`
	Days       int32      `json:"days"`
	Note       string     `json:"note"`
	RedeemedBy string     `json:"redeemed_by,omitempty"`
	Redeemer   string     `json:"redeemed_name,omitempty"`
	RedeemedAt *time.Time `json:"redeemed_at,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// registerAdmin is for whoever holds the admin key: before anyone is on the team, and for scripts.
func registerAdmin(api huma.API, rules *core.Core, secrets Secrets) {
	admin := huma.NewGroup(api, "/admin")
	admin.UseMiddleware(withSecret(secrets.Admin))
	admin.UseSimpleModifier(func(op *huma.Operation) {
		op.Hidden = true
		op.Security = []map[string][]string{{"Admin": {}}}
	})
	registerCodes(admin, rules)

	huma.Register(admin, huma.Operation{
		OperationID: "set-tester", Method: http.MethodPut, Path: "/workspaces/{id}/tester", DefaultStatus: http.StatusNoContent,
		Summary: "Let a workspace buy plans with test money",
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			Tester bool `json:"tester"`
		}
	}) (*struct{}, error) {
		id, err := parseID("ws", in.ID)
		if err == nil {
			err = rules.MarkTester(ctx, core.Boss, id, in.Body.Tester)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})

	huma.Register(admin, huma.Operation{
		OperationID: "erase-workspace", Method: http.MethodDelete, Path: "/workspaces/{id}",
		Summary: "Delete an account and everything in it",
	}, func(ctx context.Context, in *IDInput) (*struct{}, error) {
		id, err := parseID("ws", in.ID)
		if err == nil {
			err = rules.Erase(ctx, core.Boss, id, "Deleted with the admin key")
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})

	huma.Register(admin, huma.Operation{
		OperationID: "set-role", Method: http.MethodPut, Path: "/workspaces/{id}/role", DefaultStatus: http.StatusNoContent,
		Summary: "Let someone into the admin panel",
	}, func(ctx context.Context, in *roleInput) (*struct{}, error) {
		id, err := parseID("ws", in.ID)
		if err == nil {
			err = rules.SetRole(ctx, core.Boss, id, in.Body.Role)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})
}

// registerCodes makes and ends access codes, for the team and for the admin key.
func registerCodes(api huma.API, rules *core.Core) {
	who := func(ctx context.Context) *core.Staff {
		if s := staffOf(ctx); s != nil {
			return s
		}
		return core.Boss
	}
	type codeMade struct {
		ID   string `json:"id"`
		Code string `json:"code" doc:"Shown once."`
	}
	huma.Register(api, huma.Operation{
		OperationID: "create-access-code", Method: http.MethodPost, Path: "/access-codes", DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *struct {
		Body struct {
			Plan      string     `json:"plan" enum:"starter,creator,studio"`
			Days      int32      `json:"days" minimum:"1" maximum:"366" doc:"Credits arrive every 30 days until then."`
			Note      string     `json:"note,omitempty" maxLength:"200" doc:"Who it is for."`
			ExpiresAt *time.Time `json:"expires_at,omitempty" doc:"The last moment it can be redeemed."`
		}
	}) (*body[codeMade], error) {
		code, id, err := rules.MakeCode(ctx, who(ctx), core.NewAccessCode{Plan: in.Body.Plan, Days: in.Body.Days, Note: in.Body.Note, ExpiresAt: in.Body.ExpiresAt})
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(codeMade{publicID("code", id), code}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-access-codes", Method: http.MethodGet, Path: "/access-codes",
	}, func(ctx context.Context, _ *struct{}) (*body[list[AccessCode]], error) {
		codes, err := rules.AccessCodes(ctx)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(list[AccessCode]{Items: each(codes, func(c *dbgen.ListAccessCodesRow) AccessCode {
			shown := AccessCode{publicID("code", c.ID), c.CodeHint, c.PlanID, c.DurationDays, c.Note, "", c.RedeemedName, c.RedeemedAt, c.ExpiresAt, c.RevokedAt, c.CreatedAt}
			if c.RedeemedBy != nil {
				shown.RedeemedBy = publicID("ws", *c.RedeemedBy)
			}
			return shown
		})}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "revoke-access-code", Method: http.MethodDelete, Path: "/access-codes/{id}",
	}, func(ctx context.Context, in *IDInput) (*struct{}, error) {
		id, err := parseID("code", in.ID)
		if err == nil {
			err = rules.EndCode(ctx, who(ctx), id)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})
}
