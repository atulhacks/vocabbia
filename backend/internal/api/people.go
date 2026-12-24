package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/google"
)

// SignedIn is a new session. The website keeps the token in a cookie that scripts cannot read.
type SignedIn struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Session is who is signed in.
type Session struct {
	Name        string `json:"name"`
	Email       string `json:"email"`
	Image       string `json:"image,omitempty"`
	WorkspaceID string `json:"workspace_id"`
}

type sessionInput struct {
	Token string `header:"X-Session" required:"true"`
}

// registerPeople is how the website signs people in and out.
func registerPeople(api huma.API, rules *core.Core, secrets Secrets) {
	people := huma.NewGroup(api, "/internal")
	people.UseMiddleware(withSecret(secrets.Internal))
	people.UseSimpleModifier(func(op *huma.Operation) {
		op.Hidden = true
		op.Security = []map[string][]string{{"Internal": {}}}
	})
	enter := func(ctx context.Context, p google.Person) (*body[SignedIn], error) {
		token, err := rules.SignIn(ctx, p)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(SignedIn{token, time.Now().Add(core.SessionLasts)}), nil
	}

	type ways struct {
		GoogleClientID string `json:"google_client_id,omitempty"`
		Anyone         bool   `json:"anyone"`
	}
	huma.Register(people, huma.Operation{
		OperationID: "ways-to-sign-in", Method: http.MethodGet, Path: "/sign-in",
	}, func(context.Context, *struct{}) (*body[ways], error) {
		shown := ways{Anyone: secrets.Anyone}
		if secrets.Google.Secret != "" {
			shown.GoogleClientID = secrets.Google.ID
		}
		return answer(shown), nil
	})

	huma.Register(people, huma.Operation{
		OperationID: "sign-in-google", Method: http.MethodPost, Path: "/sign-in/google",
	}, func(ctx context.Context, in *struct {
		Body struct {
			Code     string `json:"code" minLength:"1"`
			Redirect string `json:"redirect_uri" minLength:"1"`
			Verifier string `json:"verifier" minLength:"43"`
		}
	}) (*body[SignedIn], error) {
		if secrets.Google.ID == "" || secrets.Google.Secret == "" {
			return nil, refuse(ctx, core.NotAvailableYet, "Signing in with Google is not set up yet.", nil)
		}
		person, err := secrets.Google.Finish(ctx, in.Body.Code, in.Body.Redirect, in.Body.Verifier)
		if errors.Is(err, google.ErrRefused) {
			return nil, refuse(ctx, core.SignedOut, "Google did not confirm this sign-in. Please try again.", nil)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return enter(ctx, person)
	})

	if secrets.Anyone {
		huma.Register(people, huma.Operation{
			OperationID: "sign-in-anyone", Method: http.MethodPost, Path: "/sign-in/anyone",
		}, func(ctx context.Context, in *struct {
			Body struct {
				Email string `json:"email" format:"email"`
			}
		}) (*body[SignedIn], error) {
			name, _, _ := strings.Cut(in.Body.Email, "@")
			return enter(ctx, google.Person{ID: "dev:" + in.Body.Email, Name: name, Email: in.Body.Email})
		})
	}

	huma.Register(people, huma.Operation{
		OperationID: "session", Method: http.MethodGet, Path: "/session",
	}, func(ctx context.Context, in *sessionInput) (*body[Session], error) {
		who, err := rules.Session(ctx, in.Token)
		if err != nil {
			return nil, explain(ctx, err)
		}
		shown := Session{Name: who.Name, Email: who.Email, WorkspaceID: publicID("ws", who.WorkspaceID)}
		if who.Image != nil {
			shown.Image = *who.Image
		}
		return answer(shown), nil
	})

	huma.Register(people, huma.Operation{
		OperationID: "sign-out", Method: http.MethodDelete, Path: "/session",
	}, func(ctx context.Context, in *sessionInput) (*struct{}, error) {
		if err := rules.SignOut(ctx, in.Token); err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})
}
