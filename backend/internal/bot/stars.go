package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

const starPeriod = 30 * 24 * 60 * 60 // The only one Telegram allows.

// money handles everything about payments. An error means Telegram should tell us again.
func (b *Bot) money(ctx context.Context, u *models.Update) (handled bool, err error) {
	switch {
	case u.PreCheckoutQuery != nil:
		return true, b.lastLook(ctx, u.PreCheckoutQuery)
	case u.Message != nil && u.Message.SuccessfulPayment != nil:
		return true, b.starsArrived(ctx, u)
	case u.Message != nil && u.Message.RefundedPayment != nil:
		return true, b.starsWentBack(ctx, u.Message.Chat.ID, u.Message.RefundedPayment.TelegramPaymentChargeID)
	case u.Subscription != nil:
		return true, b.renewalChanged(ctx, u.Subscription)
	}
	return false, nil
}

// person is a guest that did not press or write anything: something happened to their plan.
func (b *Bot) person(ctx context.Context, u *models.User) (*guest, error) {
	g := b.guest(&models.Update{Message: &models.Message{From: u, Chat: models.Chat{ID: u.ID, Type: models.ChatTypePrivate}}})
	if g == nil {
		return nil, errors.New("a payment without a person")
	}
	g.ctx = ctx
	v, err := b.api.visit(ctx, g.id, 0, g.name)
	if err != nil {
		return nil, err
	}
	g.enter(v)
	return g, nil
}

// lastLook answers Telegram just before it takes someone's Stars. It has ten seconds.
func (b *Bot) lastLook(ctx context.Context, q *models.PreCheckoutQuery) error {
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	answer := &bot.AnswerPreCheckoutQueryParams{PreCheckoutQueryID: q.ID, OK: true}
	err := b.api.call(ctx, "POST", "/internal/stars/check", "", map[string]any{"telegram_id": q.From.ID, "bill": q.InvoicePayload, "amount": q.TotalAmount}, nil)
	if err != nil {
		w := speaking["en"]
		if g, err := b.person(ctx, q.From); err == nil {
			w = g.w
		}
		answer.OK, answer.ErrorMessage = false, w.whyNot(err)
		var p *problem
		if !errors.As(err, &p) {
			b.report("check a bill", err)
		}
	}
	if _, err := b.telegram.AnswerPreCheckoutQuery(ctx, answer); err != nil {
		b.report("answer a payment", err) // Too late to try again: Telegram has given up on it.
	}
	return nil
}

// whyNot explains why a plan cannot be bought.
func (w *words) whyNot(err error) string {
	switch {
	case says(err, "sold_out"):
		return w.SoldOut
	case says(err, "not_available_yet"):
		return w.NotOnSale
	case says(err, "already_subscribed"):
		return w.HavePlan
	case says(err, "too_late"), says(err, "not_found"):
		return w.OldBill
	}
	return w.Broken
}

func (b *Bot) starsArrived(ctx context.Context, u *models.Update) error {
	p := u.Message.SuccessfulPayment
	first := !p.IsRecurring || p.IsFirstRecurring
	var done paid
	if err := b.api.call(ctx, "POST", "/internal/stars/paid", "", map[string]any{
		"telegram_id": u.Message.From.ID, "bill": p.InvoicePayload, "charge": p.TelegramPaymentChargeID,
		"amount": p.TotalAmount, "until": p.SubscriptionExpirationDate, "first": first,
	}, &done); err != nil {
		return err
	}
	for _, charge := range done.Stop {
		if err := b.stopRenewal(ctx, u.Message.From.ID, charge); err != nil {
			return err
		}
	}
	if done.Refund {
		if first {
			if err := b.stopRenewal(ctx, u.Message.From.ID, p.TelegramPaymentChargeID); err != nil {
				return err
			}
		}
		if err := b.giveBack(ctx, u.Message.From.ID, p.TelegramPaymentChargeID); err != nil {
			return err
		}
	}
	g, err := b.person(ctx, u.Message.From)
	if err != nil {
		return err
	}
	switch {
	case done.Refund:
		g.say(g.w.PaidTwice, row(g.w.home()))
	case g.plan == nil:
		g.say(g.w.Broken, row(press(g.w.PlanButton, "plan")))
	case first:
		g.stopWaiting()
		g.say(fmt.Sprintf(g.w.PlanOpen, g.plan.Name, number(g.credits)), row(main(press(g.w.Voices, "list:a..0")), press(g.w.Clone, "clone")), row(g.w.home()))
	default:
		g.say(fmt.Sprintf(g.w.Renewed, g.plan.Name, number(g.credits)), row(g.w.home()))
	}
	return nil
}

// worthAgain keeps an error only when asking Telegram once more could help.
func worthAgain(err error) error {
	if errors.Is(err, bot.ErrorBadRequest) || errors.Is(err, bot.ErrorForbidden) || errors.Is(err, bot.ErrorNotFound) {
		return nil
	}
	return err
}

func (b *Bot) stopRenewal(ctx context.Context, person int64, charge string) error {
	_, err := b.telegram.EditUserStarSubscription(ctx, &bot.EditUserStarSubscriptionParams{UserID: person, TelegramPaymentChargeID: charge, IsCanceled: true})
	if err != nil {
		b.report("stop a renewal", err)
		if worthAgain(err) != nil {
			return err
		}
	}
	return b.api.call(ctx, "POST", "/internal/stars/stopped", "", map[string]any{"charge": charge}, nil)
}

// giveBack returns Stars and closes what they opened.
func (b *Bot) giveBack(ctx context.Context, person int64, charge string) error {
	_, err := b.telegram.RefundStarPayment(ctx, &bot.RefundStarPaymentParams{UserID: person, TelegramPaymentChargeID: charge})
	if err != nil && !strings.Contains(err.Error(), "ALREADY_REFUNDED") {
		return err
	}
	return b.starsWentBack(ctx, person, charge)
}

func (b *Bot) starsWentBack(ctx context.Context, person int64, charge string) error {
	var left struct {
		Stop string `json:"stop"`
	}
	if err := b.api.call(ctx, "POST", "/internal/stars/refunded", "", map[string]any{"charge": charge}, &left); err != nil || left.Stop == "" {
		return err
	}
	return b.stopRenewal(ctx, person, left.Stop)
}

// renewalChanged hears about plans that were stopped or restarted in Telegram's own settings, and
// about payments that did not work.
func (b *Bot) renewalChanged(ctx context.Context, s *models.BotSubscriptionUpdated) error {
	if s.State == models.BotSubscriptionStateFailed {
		g, err := b.person(ctx, &s.User)
		if err == nil {
			g.say(g.w.NoStars, row(press(g.w.PlanButton, "plan")))
		}
		return err
	}
	err := b.api.call(ctx, "POST", "/internal/stars/renewal", "", map[string]any{"bill": s.InvoicePayload, "goes_on": s.State == models.BotSubscriptionStateActive}, nil)
	if says(err, "not_found") {
		return nil
	}
	return err
}

// ───────────────────────── The plan screen ─────────────────────────

func (g *guest) shop() (s shop, ok bool) {
	if err := g.api.call(g.ctx, "GET", "/internal/workspaces/"+g.place+"/stars", "", nil, &s); err != nil {
		g.failed(err)
		return s, false
	}
	return s, true
}

func (g *guest) myPlan() {
	s, ok := g.shop()
	if !ok {
		return
	}
	var rows [][]button
	text, offer := g.w.PlansIntro, s.Open
	if g.plan == nil {
		if !s.Open {
			text = g.w.NotOnSale
		}
	} else {
		ends := g.w.Ends
		if s.Current != nil && !s.Current.Cancelled && s.Current.Provider != "access_code" {
			ends = g.w.Renews
		}
		text = fmt.Sprintf(g.w.Plan, g.plan.Name, bar(g.credits, g.plan.Credits), number(g.credits), fmt.Sprintf(ends, g.w.day(g.plan.Until)))
		if s.Current != nil {
			switch s.Current.Provider {
			case "razorpay":
				text += "\n" + g.w.OnWebsite
				offer = offer && s.Current.Cancelled
			case "telegram_stars":
				if s.Current.Cancelled {
					rows = append(rows, row(main(press(g.w.GoOn, "goon"))))
				} else {
					rows = append(rows, row(press(g.w.Stop, "stop")))
				}
				if s.Current.Refund != "" {
					rows = append(rows, row(press(g.w.RefundTest, "refund")))
				}
			}
		}
		if offer {
			text += "\n\n" + g.w.ChangePlan
		}
	}
	if offer {
		var offers [][]button
		for _, p := range s.Plans {
			if s.Current != nil && s.Current.Provider == "telegram_stars" && s.Current.Plan == p.ID && !s.Current.Cancelled {
				continue
			}
			line := fmt.Sprintf(g.w.Offer, p.Name, number(p.Credits), p.MaxVoices)
			if !p.Room {
				line += " " + g.w.Full
			} else {
				offers = append(offers, row(press(fmt.Sprintf("%s ⭐ %s", p.Name, number(int64(p.Stars))), "buy:"+p.ID)))
			}
			text += "\n" + line
		}
		rows = append(offers, rows...)
	}
	if g.plan == nil {
		rows = append(rows, row(press(g.w.HaveCode, "code"), press(g.w.Examples, "examples")))
	}
	g.show(text, append(rows, row(g.w.home()))...)
}

func (g *guest) buy(plan string) {
	var made struct {
		Bill  string `json:"bill"`
		Name  string `json:"name"`
		Stars int    `json:"stars"`
	}
	if err := g.api.call(g.ctx, "POST", "/internal/workspaces/"+g.place+"/stars", "", map[string]any{"plan": plan}, &made); err != nil {
		g.show(g.w.whyNot(err), row(press(g.w.Back, "plan"), g.w.home()))
		return
	}
	link, err := g.telegram.CreateInvoiceLink(g.ctx, &bot.CreateInvoiceLinkParams{
		Title: "Vocabbia " + made.Name, Description: g.w.BillAbout, Payload: made.Bill, Currency: "XTR",
		Prices: []models.LabeledPrice{{Label: made.Name, Amount: made.Stars}}, SubscriptionPeriod: starPeriod,
	})
	if err != nil {
		g.failed(err)
		return
	}
	g.show(fmt.Sprintf(g.w.Bill, made.Name, number(int64(made.Stars))),
		row(button{Text: fmt.Sprintf(g.w.Pay, number(int64(made.Stars))), URL: link, Style: "primary"}),
		row(press(g.w.Back, "plan"), g.w.home()))
}

func (g *guest) askStop() {
	if g.plan == nil {
		g.home()
		return
	}
	g.show(fmt.Sprintf(g.w.AskStop, g.w.day(g.plan.Until)),
		row(button{Text: g.w.YesStop, CallbackData: "stopped", Style: "danger"}, press(g.w.KeepIt, "plan")))
}

func (g *guest) renewal(goesOn bool) {
	s, ok := g.shop()
	if !ok || s.Current == nil || s.Current.Charge == "" {
		g.home()
		return
	}
	_, err := g.telegram.EditUserStarSubscription(g.ctx, &bot.EditUserStarSubscriptionParams{UserID: g.id, TelegramPaymentChargeID: s.Current.Charge, IsCanceled: !goesOn})
	if err != nil && !strings.Contains(err.Error(), "NOT_MODIFIED") {
		g.failed(err)
		return
	}
	if err := g.api.call(g.ctx, "POST", "/internal/stars/renewal", "", map[string]any{"bill": s.Current.Bill, "goes_on": goesOn}, nil); err != nil {
		g.failed(err)
		return
	}
	g.myPlan()
}

// refundTest lets a tester take back the real Stars that a test cost them.
func (g *guest) refundTest() {
	s, ok := g.shop()
	if !ok || s.Current == nil || s.Current.Refund == "" {
		g.home()
		return
	}
	if err := g.giveBack(g.ctx, g.id, s.Current.Refund); err != nil {
		g.failed(err)
		return
	}
	g.show(g.w.Refunded, row(press(g.w.PlanButton, "plan"), g.w.home()))
}

func (g *guest) redeem(code string) {
	g.forget(g.message.ID) // So the code does not stay in the chat for others to see.
	err := g.api.call(g.ctx, "POST", "/internal/workspaces/"+g.place+"/redeem", "", map[string]any{"code": cut(code, 60)}, nil)
	switch {
	case err == nil:
	case says(err, "not_found"):
		g.wait("code")
		g.say(g.w.WrongCode, row(g.w.cancel()))
		return
	case says(err, "already_subscribed"):
		g.stopWaiting()
		g.say(g.w.KeepCode, row(press(g.w.PlanButton, "plan"), g.w.home()))
		return
	default:
		g.failed(err)
		return
	}
	v, err := g.api.visit(g.ctx, g.id, 0, g.name)
	if err != nil || v.Plan == nil {
		g.failed(errors.Join(err, errors.New("a code was accepted but opened nothing")))
		return
	}
	g.enter(v)
	g.stopWaiting()
	g.say(fmt.Sprintf(g.w.PlanOpen, g.plan.Name, number(g.credits)), row(main(press(g.w.Voices, "list:a..0")), press(g.w.Clone, "clone")), row(g.w.home()))
}

func (g *guest) payHelp() {
	text := g.w.PayHelp
	if g.settings.Support != "" {
		text += "\n" + fmt.Sprintf(g.w.PayHelpWho, safeHTML(g.settings.Support))
	}
	g.show(text, row(press(g.w.PlanButton, "plan"), g.w.home()))
}
