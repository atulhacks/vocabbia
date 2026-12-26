package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// Letter is a message as the team sees it.
type Letter struct {
	ID         string     `json:"id"`
	Topic      string     `json:"topic"`
	Name       string     `json:"name"`
	Email      string     `json:"email"`
	Details    string     `json:"details"`
	Link       string     `json:"link,omitempty"`
	Status     string     `json:"status"`
	Note       string     `json:"note,omitempty"`
	CustomerID string     `json:"customer_id,omitempty" doc:"Who wrote it, if they were signed in."`
	Customer   string     `json:"customer,omitempty"`
	VoiceID    string     `json:"voice_id,omitempty" doc:"The voice it is about."`
	Voice      string     `json:"voice,omitempty"`
	OwnerID    string     `json:"owner_id,omitempty" doc:"Who made that voice."`
	Owner      string     `json:"owner,omitempty"`
	At         time.Time  `json:"at"`
	ClosedAt   *time.Time `json:"closed_at,omitempty"`
}

// Price is a plan on the public price list.
type Price struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Amount        int64  `json:"amount" doc:"In paise, each month."`
	Stars         int64  `json:"stars" doc:"The same plan in Telegram."`
	Credits       int64  `json:"credits"`
	MaxVoices     int32  `json:"max_voices"`
	MaxCharacters int32  `json:"max_characters_per_job"`
	API           bool   `json:"api"`
}

// registerPublic is what the website needs for people who are not signed in.
func registerPublic(api huma.API, rules *core.Core, secrets Secrets) {
	public := huma.NewGroup(api, "/internal")
	public.UseMiddleware(withSecret(secrets.Internal))
	public.UseSimpleModifier(func(op *huma.Operation) {
		op.Hidden = true
		op.Security = []map[string][]string{{"Internal": {}}}
	})

	huma.Register(public, huma.Operation{
		OperationID: "write-to-us", Method: http.MethodPost, Path: "/messages", DefaultStatus: http.StatusCreated, MaxBodyBytes: 32 << 10,
	}, func(ctx context.Context, in *struct {
		Session string `header:"X-Session"`
		Address string `header:"CF-Connecting-IP"`
		Body    struct {
			Topic   string `json:"topic" enum:"misuse,payment,privacy,help"`
			Name    string `json:"name" minLength:"1" maxLength:"100"`
			Email   string `json:"email" format:"email" maxLength:"200"`
			Details string `json:"details" minLength:"10" maxLength:"4000"`
			Link    string `json:"link,omitempty" maxLength:"500"`
		}
	}) (*body[struct {
		ID string `json:"id"`
	}], error) {
		b := in.Body
		id, err := rules.WriteToUs(ctx, core.Message{Topic: b.Topic, Name: b.Name, Email: b.Email, Details: b.Details, Link: b.Link, Session: in.Session, Address: in.Address})
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(struct {
			ID string `json:"id"`
		}{publicID("msg", id)}), nil
	})

	huma.Register(public, huma.Operation{
		OperationID: "prices", Method: http.MethodGet, Path: "/prices",
	}, func(ctx context.Context, _ *struct{}) (*body[list[Price]], error) {
		plans, stars, err := rules.Prices(ctx)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(list[Price]{Items: each(plans, func(p *dbgen.ListPlansRow) Price {
			return Price{p.ID, p.Name, p.Amount, stars[p.ID], p.MonthlyCredits, p.MaxVoices, p.MaxCharsPerRequest, p.Api}
		})}), nil
	})
}

// registerInbox is where the team reads and answers messages.
func registerInbox(staff huma.API, rules *core.Core) {
	huma.Register(staff, huma.Operation{
		OperationID: "staff-inbox", Method: http.MethodGet, Path: "/messages",
	}, func(ctx context.Context, in *struct {
		PageInput
		Status string `query:"status" enum:"open,closed"`
	}) (*body[list[Letter]], error) {
		s, err := in.search("msg")
		var found []dbgen.ListMessagesRow
		if err == nil {
			found, err = rules.Messages(ctx, in.Status, s.Before, s.Limit)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return pageOf(each(found, func(m *dbgen.ListMessagesRow) Letter {
			shown := Letter{
				ID: publicID("msg", m.ID), Topic: m.Topic, Name: m.Name, Email: m.Email, Details: m.Details, Link: m.Link, Status: m.Status, Note: m.Note,
				Customer: m.Customer, Voice: m.Voice, Owner: m.Owner, At: m.CreatedAt, ClosedAt: m.ResolvedAt,
			}
			if m.WorkspaceID != nil {
				shown.CustomerID = publicID("ws", *m.WorkspaceID)
			}
			if m.VoiceID != nil {
				shown.VoiceID = publicID("voice", *m.VoiceID)
			}
			if m.OwnerID != nil {
				shown.OwnerID = publicID("ws", *m.OwnerID)
			}
			return shown
		}), in.Limit, func(l *Letter) string { return l.ID }), nil
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-answer", Method: http.MethodPut, Path: "/messages/{id}", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			Status string `json:"status" enum:"open,actioned,dismissed"`
			Note   string `json:"note" maxLength:"300"`
		}
	}) (*struct{}, error) {
		id, err := parseID("msg", in.ID)
		if err == nil {
			err = rules.CloseMessage(ctx, staffOf(ctx), id, in.Body.Status, in.Body.Note)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})
}
