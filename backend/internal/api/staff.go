package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// Customer is a workspace as the team sees it.
type Customer struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Email          string     `json:"email,omitempty"`
	Image          string     `json:"image,omitempty"`
	Telegram       string     `json:"telegram_id,omitempty"`
	Role           string     `json:"role"`
	Suspended      bool       `json:"suspended"`
	Tester         bool       `json:"tester"`
	Plan           string     `json:"plan,omitempty"`
	PlanName       string     `json:"plan_name,omitempty"`
	Provider       string     `json:"provider,omitempty"`
	Test           bool       `json:"test" doc:"The plan was bought with test money."`
	Cancelled      bool       `json:"cancelled"`
	Failing        bool       `json:"failing"`
	PlanUntil      *time.Time `json:"plan_until,omitempty"`
	MonthlyCredits int64      `json:"monthly_credits"`
	Credits        int64      `json:"credits"`
	Used           int64      `json:"used" doc:"In the last 30 days."`
	CreatedAt      time.Time  `json:"created_at"`
}

func showCustomer(c *dbgen.Customer, used int64) Customer {
	shown := Customer{
		ID: publicID("ws", c.ID), Name: c.Name, Email: c.Email, Image: c.Image, Role: c.Role, Suspended: c.Status == "suspended", Tester: c.Tester,
		Plan: c.Plan, PlanName: c.PlanName, Provider: c.Provider, Test: c.Provider == "razorpay" && !c.Live, Cancelled: c.Cancelled, Failing: c.Failing,
		PlanUntil: c.PlanUntil, MonthlyCredits: c.MonthlyCredits, Credits: c.Credits, Used: used, CreatedAt: c.CreatedAt,
	}
	if c.TelegramID != 0 {
		shown.Telegram = strconv.FormatInt(c.TelegramID, 10)
	}
	return shown
}

// Money is a payment as the team sees it.
type Money struct {
	ID         string    `json:"id"`
	Reference  string    `json:"reference" doc:"The payment company's own id."`
	CustomerID string    `json:"customer_id"`
	Customer   string    `json:"customer"`
	Plan       string    `json:"plan,omitempty"`
	Provider   string    `json:"provider"`
	Currency   string    `json:"currency"`
	Amount     int64     `json:"amount"`
	Refunded   int64     `json:"refunded"`
	Test       bool      `json:"test"`
	Current    bool      `json:"current" doc:"It paid for the month that is running now."`
	PaidAt     time.Time `json:"paid_at"`
}

func showMoney(r *dbgen.AllPaymentsRow) Money {
	p := &r.Payment
	return Money{
		publicID("pay", p.ID), p.ProviderPaymentID, publicID("ws", p.WorkspaceID), r.Customer, r.Plan, p.Provider, p.Currency, p.Amount, p.Refunded,
		p.Provider == "razorpay" && !p.Live, p.PeriodEnd != nil && p.PeriodEnd.After(time.Now()), p.CreatedAt,
	}
}

// Note is something the team did.
type Note struct {
	ID         int64           `json:"id"`
	Action     string          `json:"action"`
	Actor      string          `json:"actor"`
	CustomerID string          `json:"customer_id,omitempty"`
	Customer   string          `json:"customer,omitempty"`
	Details    json.RawMessage `json:"details"`
	At         time.Time       `json:"at"`
}

func showNote(n *dbgen.ListNotesRow) Note {
	shown := Note{ID: n.ID, Action: n.Action, Actor: n.Actor, Customer: n.Customer, Details: n.Details, At: n.CreatedAt}
	if shown.Actor == "" {
		shown.Actor = core.Boss.Name
	}
	if n.TargetType == "workspace" {
		shown.CustomerID = "ws_" + n.TargetID
	}
	return shown
}

// Dossier is one customer's page.
type Dossier struct {
	Customer
	Totals struct {
		Clips      int64 `json:"clips"`
		Characters int64 `json:"characters"`
		Seconds    int64 `json:"transcribed_seconds"`
	} `json:"totals"`
	Keys     int32         `json:"keys"`
	Webhooks int32         `json:"webhooks"`
	Payments []Money       `json:"payments" nullable:"false"`
	Voices   []OwnVoice    `json:"voices" nullable:"false"`
	Work     []Work        `json:"work" nullable:"false" doc:"What was said is never shown."`
	Moves    []CreditsMove `json:"credit_moves" nullable:"false"`
	Notes    []Note        `json:"notes" nullable:"false"`
}

// OwnVoice is a cloned voice and who agreed to it.
type OwnVoice struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Language  string     `json:"language"`
	Speaker   string     `json:"speaker,omitempty" doc:"self or other_with_permission"`
	SpeakerIs string     `json:"speaker_name,omitempty"`
	AgreedAt  *time.Time `json:"agreed_at,omitempty"`
	Guests    int32      `json:"guests" doc:"People it was shared with."`
	CreatedAt time.Time  `json:"created_at"`
}

// Work is one job without its words.
type Work struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	Source  string    `json:"source"`
	Status  string    `json:"status"`
	Credits *int64    `json:"credits,omitempty"`
	Error   string    `json:"error,omitempty"`
	At      time.Time `json:"at"`
}

// CreditsMove is credits that came or went, other than by use.
type CreditsMove struct {
	ID      int64     `json:"id"`
	Credits int64     `json:"credits"`
	Reason  string    `json:"reason"`
	At      time.Time `json:"at"`
}

// Overview is the panel's first page.
type Overview struct {
	Test     bool       `json:"test"`
	Monthly  []Income   `json:"monthly" nullable:"false"`
	In       []Takings  `json:"takings" nullable:"false"`
	Everyone int64      `json:"everyone"`
	New      int64      `json:"new"`
	Before   int64      `json:"new_before"`
	OnCodes  int64      `json:"on_codes"`
	Failing  int64      `json:"failing"`
	Closed   int64      `json:"suspended"`
	Jobs     int64      `json:"jobs_today"`
	Failed   int64      `json:"failed_today"`
	Waiting  int64      `json:"waiting"`
	Notices  int64      `json:"stuck_notices" doc:"Payment notices that nobody has handled for 15 minutes."`
	Worker   bool       `json:"worker"`
	Sold     int64      `json:"credits_sold"`
	ForSale  int64      `json:"credits_for_sale"`
	Usage    []Everyday `json:"usage" nullable:"false"`
	Unread   int64      `json:"unread" doc:"Messages nobody has answered."`
}

// Income is what one plan brings in each month, paid one way.
type Income struct {
	Provider  string `json:"provider"`
	Plan      string `json:"plan"`
	Customers int64  `json:"customers"`
	Amount    int64  `json:"amount"`
}

// Takings is money that arrived in the last 30 days, or in the 30 before.
type Takings struct {
	Currency string `json:"currency"`
	Recent   bool   `json:"recent"`
	Amount   int64  `json:"amount"`
	Refunded int64  `json:"refunded"`
}

// Everyday is one day's use in one place.
type Everyday struct {
	Day     string `json:"day"`
	Source  string `json:"source"`
	Jobs    int64  `json:"jobs"`
	Credits int64  `json:"credits"`
}

// ProviderUse is our account at Cartesia.
type ProviderUse struct {
	On   bool       `json:"on"`
	Left int64      `json:"left"`
	Days []Everyday `json:"days" nullable:"false"`
}

type staffKey struct{}

func staffOf(ctx context.Context) *core.Staff {
	s, _ := ctx.Value(staffKey{}).(*core.Staff)
	return s
}

// asStaff lets in people on the team, through the website. Looking is for everyone on it. Anything
// else is for admins.
func asStaff(rules *core.Core, secrets Secrets) func(huma.Context, func(huma.Context)) {
	return func(hc huma.Context, next func(huma.Context)) {
		if !same(bearer(hc), secrets.Internal) {
			deny(hc, &core.Error{Code: core.InvalidKey, Message: "This address is private."})
			return
		}
		who, err := rules.EnterAsStaff(hc.Context(), hc.Header("X-Session"))
		if err == nil && who.Role != "admin" && hc.Method() != http.MethodGet {
			err = &core.Error{Code: core.MissingScope, Message: "Only an admin can change this."}
		}
		if err != nil {
			deny(hc, err)
			return
		}
		next(huma.WithValue(hc, staffKey{}, who))
	}
}

// PageInput is what every long list takes.
type PageInput struct {
	Search string `query:"search" maxLength:"100"`
	Cursor string `query:"cursor"`
	Limit  int32  `query:"limit" minimum:"1" maximum:"100" default:"25"`
}

func (p PageInput) search(kind string) (s core.Search, err error) {
	s = core.Search{Text: p.Search, Limit: p.Limit + 1}
	if p.Cursor != "" {
		var before uuid.UUID
		before, err = parseID(kind, p.Cursor)
		s.Before = &before
	}
	return s, err
}

// pageOf cuts off the extra row that says there is more.
func pageOf[T any](items []T, limit int32, id func(*T) string) *body[list[T]] {
	page := list[T]{Items: items}
	if len(items) > int(limit) {
		page.Items = items[:limit]
		page.NextCursor = id(&page.Items[limit-1])
	}
	return answer(page)
}

// registerStaff is the admin panel's side of the API.
func registerStaff(api huma.API, checks Checks, rules *core.Core, secrets Secrets) {
	staff := huma.NewGroup(api, "/internal/staff")
	staff.UseMiddleware(asStaff(rules, secrets))
	staff.UseSimpleModifier(func(op *huma.Operation) {
		op.Hidden = true
		op.Security = []map[string][]string{{"Internal": {}}}
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-overview", Method: http.MethodGet, Path: "/overview",
	}, func(ctx context.Context, in *struct {
		Days int32 `query:"days" minimum:"1" maximum:"90" default:"30"`
	}) (*body[Overview], error) {
		o, err := rules.Overview(ctx, in.Days)
		if err != nil {
			return nil, explain(ctx, err)
		}
		working, err := checks.Worker(ctx)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(Overview{
			Test: o.Test, Everyone: o.People.Everyone, New: o.People.Recent, Before: o.People.Before, OnCodes: o.People.OnCodes, Failing: o.People.Failing,
			Closed: o.People.Suspended, Jobs: o.Health.Jobs, Failed: o.Health.Failed, Waiting: o.Health.Waiting, Notices: o.Health.Notices, Worker: working,
			Sold: o.Sold, ForSale: o.ForSale, Unread: o.Unread,
			Monthly: each(o.Monthly, func(m *dbgen.MoneyNowRow) Income { return Income{m.Provider, m.Plan, m.Customers, m.Monthly} }),
			In:      each(o.In, func(t *dbgen.MoneyInRow) Takings { return Takings{t.Currency, t.Recent, t.Amount, t.Refunded} }),
			Usage: each(o.Usage, func(u *dbgen.AllUsageRow) Everyday {
				return Everyday{u.Day.UTC().Format(time.DateOnly), u.Source, u.Jobs, u.Credits}
			}),
		}), nil
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-provider", Method: http.MethodGet, Path: "/provider",
	}, func(ctx context.Context, in *struct {
		Days int `query:"days" minimum:"1" maximum:"90" default:"30"`
	}) (*body[ProviderUse], error) {
		p, err := rules.Provider(ctx, in.Days)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(ProviderUse{p.On, p.Left, each(p.Days, func(d *cartesia.Day) Everyday {
			return Everyday{Day: d.Start.UTC().Format(time.DateOnly), Credits: d.Credits}
		})}), nil
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-customers", Method: http.MethodGet, Path: "/customers",
	}, func(ctx context.Context, in *struct {
		PageInput
		Plan  string `query:"plan" maxLength:"40"`
		State string `query:"state" enum:"paying,code,none,failing,suspended"`
	}) (*body[list[Customer]], error) {
		s, err := in.search("ws")
		s.Plan, s.State = in.Plan, in.State
		var found []dbgen.ListCustomersRow
		if err == nil {
			found, err = rules.Customers(ctx, s)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return pageOf(each(found, func(r *dbgen.ListCustomersRow) Customer { return showCustomer(&r.Customer, r.Used) }), in.Limit, func(c *Customer) string { return c.ID }), nil
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-payments", Method: http.MethodGet, Path: "/payments",
	}, func(ctx context.Context, in *struct {
		PageInput
		Provider string `query:"provider" enum:"razorpay,telegram_stars"`
		Refunded bool   `query:"refunded"`
	}) (*body[list[Money]], error) {
		s, err := in.search("pay")
		s.Provider, s.Refunded = in.Provider, in.Refunded
		var found []dbgen.AllPaymentsRow
		if err == nil {
			found, err = rules.Payments(ctx, s)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return pageOf(each(found, showMoney), in.Limit, func(m *Money) string { return m.ID }), nil
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-notes", Method: http.MethodGet, Path: "/activity",
	}, func(ctx context.Context, in *struct {
		Cursor int64 `query:"cursor" minimum:"0"`
		Limit  int32 `query:"limit" minimum:"1" maximum:"100" default:"40"`
	}) (*body[list[Note]], error) {
		notes, err := rules.Notes(ctx, nil, in.Cursor, in.Limit+1)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return pageOf(each(notes, showNote), in.Limit, func(n *Note) string { return strconv.FormatInt(n.ID, 10) }), nil
	})

	type teammate struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email,omitempty"`
		Role  string `json:"role"`
	}
	huma.Register(staff, huma.Operation{
		OperationID: "staff-team", Method: http.MethodGet, Path: "/team",
	}, func(ctx context.Context, _ *struct{}) (*body[list[teammate]], error) {
		team, err := rules.Team(ctx)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(list[teammate]{Items: each(team, func(s *dbgen.ListStaffRow) teammate {
			return teammate{publicID("ws", s.WorkspaceID), s.Name, s.Email, s.Role}
		})}), nil
	})

	registerCodes(staff, rules)
	registerDossier(staff, rules)
	registerInbox(staff, rules)
}

// registerDossier shows one customer, and does things to them.
func registerDossier(staff huma.API, rules *core.Core) {
	huma.Register(staff, huma.Operation{
		OperationID: "staff-customer", Method: http.MethodGet, Path: "/customers/{id}",
	}, func(ctx context.Context, in *IDInput) (*body[Dossier], error) {
		id, err := parseID("ws", in.ID)
		var d *core.Dossier
		if err == nil {
			d, err = rules.Dossier(ctx, id)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		shown := Dossier{
			Customer: showCustomer(&d.Customer, 0), Keys: d.Keys.Keys, Webhooks: d.Keys.Webhooks,
			Payments: each(d.Payments, showMoney), Notes: each(d.Notes, showNote),
			Voices: each(d.Voices, func(v *dbgen.CustomerVoicesRow) OwnVoice {
				return OwnVoice{publicID("voice", v.ID), v.Name, v.Language, v.Speaker, v.SpeakerName, v.AcceptedAt, v.Guests, v.CreatedAt}
			}),
			Work: each(d.Jobs, func(j *dbgen.CustomerJobsRow) Work {
				return Work{publicID("job", j.ID), j.Kind, j.Source, j.Status, j.CreditsUsed, j.Error, j.CreatedAt}
			}),
			Moves: each(d.Credits, func(m *dbgen.CustomerCreditsRow) CreditsMove {
				return CreditsMove{m.ID, m.Delta, m.Reason, m.CreatedAt}
			}),
		}
		shown.Totals.Clips, shown.Totals.Characters, shown.Totals.Seconds = d.Totals.Clips, d.Totals.Characters, d.Totals.Seconds
		return answer(shown), nil
	})

	type nothing = struct{}
	finish := func(ctx context.Context, err error) (*nothing, error) {
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	}

	huma.Register(staff, huma.Operation{
		OperationID: "staff-suspend", Method: http.MethodPut, Path: "/customers/{id}/suspended", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			On     bool   `json:"on"`
			Reason string `json:"reason" minLength:"3" maxLength:"300"`
		}
	}) (*nothing, error) {
		id, err := parseID("ws", in.ID)
		if err == nil {
			err = rules.Suspend(ctx, staffOf(ctx), id, in.Body.On, in.Body.Reason)
		}
		return finish(ctx, err)
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-credits", Method: http.MethodPost, Path: "/customers/{id}/credits", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			Credits int64  `json:"credits" minimum:"-1000000" maximum:"1000000"`
			Reason  string `json:"reason" minLength:"3" maxLength:"300"`
			Key     string `json:"key" format:"uuid" doc:"The same key counts once."`
		}
	}) (*nothing, error) {
		id, err := parseID("ws", in.ID)
		if err == nil && in.Body.Credits == 0 {
			err = &core.Error{Code: core.InvalidRequest, Message: "Zero credits would change nothing."}
		}
		if err == nil {
			err = rules.AdjustCredits(ctx, staffOf(ctx), id, in.Body.Credits, in.Body.Reason, in.Body.Key)
		}
		return finish(ctx, err)
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-give-plan", Method: http.MethodPost, Path: "/customers/{id}/plan", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			Plan   string `json:"plan" enum:"starter,creator,studio"`
			Days   int32  `json:"days" minimum:"1" maximum:"366"`
			Reason string `json:"reason" minLength:"3" maxLength:"300"`
		}
	}) (*nothing, error) {
		id, err := parseID("ws", in.ID)
		if err == nil {
			err = rules.GivePlan(ctx, staffOf(ctx), id, in.Body.Plan, in.Body.Days, in.Body.Reason)
		}
		return finish(ctx, err)
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-end-plan", Method: http.MethodPost, Path: "/customers/{id}/plan/end", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			Reason string `json:"reason" minLength:"3" maxLength:"300"`
		}
	}) (*nothing, error) {
		id, err := parseID("ws", in.ID)
		if err == nil {
			err = rules.EndPlan(ctx, staffOf(ctx), id, in.Body.Reason)
		}
		return finish(ctx, err)
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-remove-voice", Method: http.MethodPost, Path: "/customers/{id}/voices/{voice}/remove", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		IDInput
		Voice string `path:"voice"`
		Body  struct {
			Reason string `json:"reason" minLength:"3" maxLength:"300"`
		}
	}) (*nothing, error) {
		id, err := parseID("ws", in.ID)
		var voice uuid.UUID
		if err == nil {
			voice, err = parseID("voice", in.Voice)
		}
		if err == nil {
			err = rules.TakeDownVoice(ctx, staffOf(ctx), id, voice, in.Body.Reason)
		}
		return finish(ctx, err)
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-tester", Method: http.MethodPut, Path: "/customers/{id}/tester", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			On bool `json:"on"`
		}
	}) (*nothing, error) {
		id, err := parseID("ws", in.ID)
		if err == nil {
			err = rules.MarkTester(ctx, staffOf(ctx), id, in.Body.On)
		}
		return finish(ctx, err)
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-erase", Method: http.MethodPost, Path: "/customers/{id}/erase", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			Reason string `json:"reason" minLength:"3" maxLength:"300"`
		}
	}) (*nothing, error) {
		id, err := parseID("ws", in.ID)
		if err == nil {
			err = rules.Erase(ctx, staffOf(ctx), id, in.Body.Reason)
		}
		return finish(ctx, err)
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-role", Method: http.MethodPut, Path: "/customers/{id}/role", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *roleInput) (*nothing, error) {
		id, err := parseID("ws", in.ID)
		if err == nil {
			err = rules.SetRole(ctx, staffOf(ctx), id, in.Body.Role)
		}
		return finish(ctx, err)
	})

	huma.Register(staff, huma.Operation{
		OperationID: "staff-refund", Method: http.MethodPost, Path: "/payments/{id}/refund", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			Amount int64  `json:"amount" minimum:"1" doc:"In paise, or in Stars."`
			Reason string `json:"reason" minLength:"3" maxLength:"300"`
			Key    string `json:"key" format:"uuid" doc:"The same key never returns money twice."`
		}
	}) (*nothing, error) {
		id, err := parseID("pay", in.ID)
		if err == nil {
			err = rules.Refund(ctx, staffOf(ctx), id, in.Body.Amount, in.Body.Reason, in.Body.Key)
		}
		return finish(ctx, err)
	})
}

type roleInput struct {
	IDInput
	Body struct {
		Role string `json:"role" enum:"customer,support,admin"`
	}
}
