package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/signin"
)

// SignedIn is a new session. The website keeps the token in a cookie that scripts cannot read.
type SignedIn struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Session is who is signed in.
type Session struct {
	Name        string `json:"name"`
	Email       string `json:"email,omitempty"`
	Image       string `json:"image,omitempty"`
	WorkspaceID string `json:"workspace_id"`
	Active      bool   `json:"active" doc:"Has a plan now. Without one, the studio stays closed."`
	Returning   bool   `json:"returning" doc:"Has or had a plan."`
	Staff       string `json:"staff,omitempty" enum:"support,admin" doc:"May open the admin panel."`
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
	enter := func(ctx context.Context, p signin.Person) (*body[SignedIn], error) {
		token, err := rules.SignIn(ctx, p)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(SignedIn{token, time.Now().Add(core.SessionLasts)}), nil
	}

	type ways struct {
		TelegramClientID string `json:"telegram_client_id,omitempty"`
		GoogleClientID   string `json:"google_client_id,omitempty"`
		Anyone           bool   `json:"anyone"`
	}
	huma.Register(people, huma.Operation{
		OperationID: "ways-to-sign-in", Method: http.MethodGet, Path: "/sign-in",
	}, func(context.Context, *struct{}) (*body[ways], error) {
		shown := ways{Anyone: secrets.Anyone}
		if secrets.SignIn.Telegram.On() {
			shown.TelegramClientID = secrets.SignIn.Telegram.ID
		}
		if secrets.SignIn.Google.On() {
			shown.GoogleClientID = secrets.SignIn.Google.ID
		}
		return answer(shown), nil
	})

	for name, way := range map[string]struct {
		on     bool
		finish func(context.Context, signin.Return) (signin.Person, error)
	}{
		"telegram": {secrets.SignIn.Telegram.On(), secrets.SignIn.WithTelegram},
		"google":   {secrets.SignIn.Google.On(), secrets.SignIn.WithGoogle},
	} {
		huma.Register(people, huma.Operation{
			OperationID: "sign-in-" + name, Method: http.MethodPost, Path: "/sign-in/" + name,
		}, func(ctx context.Context, in *struct {
			Body struct {
				Code     string `json:"code" minLength:"1"`
				Redirect string `json:"redirect_uri" minLength:"1"`
				Verifier string `json:"verifier" minLength:"43"`
			}
		}) (*body[SignedIn], error) {
			if !way.on {
				return nil, refuse(ctx, core.NotAvailableYet, "This way to sign in is not set up yet.", nil)
			}
			person, err := way.finish(ctx, signin.Return{Code: in.Body.Code, Redirect: in.Body.Redirect, Verifier: in.Body.Verifier})
			if errors.Is(err, signin.ErrRefused) {
				return nil, refuse(ctx, core.SignedOut, "This sign-in was not confirmed. Please try again.", nil)
			}
			if err != nil {
				return nil, explain(ctx, err)
			}
			return enter(ctx, person)
		})
	}

	if secrets.Anyone {
		huma.Register(people, huma.Operation{
			OperationID: "sign-in-anyone", Method: http.MethodPost, Path: "/sign-in/anyone",
		}, func(ctx context.Context, in *struct {
			Body struct {
				Email string `json:"email" format:"email"`
			}
		}) (*body[SignedIn], error) {
			name, _, _ := strings.Cut(in.Body.Email, "@")
			return enter(ctx, signin.Person{Google: "dev:" + in.Body.Email, Name: name, Email: in.Body.Email})
		})
	}

	huma.Register(people, huma.Operation{
		OperationID: "session", Method: http.MethodGet, Path: "/session",
	}, func(ctx context.Context, in *sessionInput) (*body[Session], error) {
		who, err := rules.Session(ctx, in.Token)
		if err != nil {
			return nil, explain(ctx, err)
		}
		shown := Session{Name: who.Name, WorkspaceID: publicID("ws", who.WorkspaceID), Active: who.Active, Returning: who.Returning}
		if who.Role != "customer" {
			shown.Staff = who.Role
		}
		if who.Email != nil {
			shown.Email = *who.Email
		}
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
