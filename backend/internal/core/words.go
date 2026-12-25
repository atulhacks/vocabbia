package core

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

const maxWords = 200

// Word is how to say something, such as a name or a brand.
type Word struct {
	Text string `json:"text"`
	Say  string `json:"say"`
}

func (c *Core) words(ctx context.Context, q *dbgen.Queries, workspace uuid.UUID) (words []Word, provided string, err error) {
	row, err := q.GetWords(ctx, workspace)
	if missing(err) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	if row.ProviderDictID != nil {
		provided = *row.ProviderDictID
	}
	return words, provided, json.Unmarshal(row.Items, &words)
}

// Words lists a workspace's own pronunciations by name.
func (c *Core) Words(ctx context.Context, caller *Caller) ([]Word, error) {
	words, _, err := c.words(ctx, c.queries, caller.Workspace)
	return words, err
}

// dictionary is the provider's copy of the words, when there are any and they are wanted.
func (c *Core) dictionary(ctx context.Context, workspace uuid.UUID, s Speech) string {
	if s.AsIs {
		return ""
	}
	words, provided, err := c.words(ctx, c.queries, workspace)
	if err != nil { // Saying it the ordinary way is better than not saying it.
		c.log.Error("pronunciations were left out", "problem", err.Error())
		return ""
	}
	if len(words) == 0 {
		return ""
	}
	return provided
}

// SaveWords adds pronunciations, or changes the ones that were there. Capital letters don't matter.
func (c *Core) SaveWords(ctx context.Context, caller *Caller, added []Word) ([]Word, error) {
	for i := range added {
		added[i].Text, added[i].Say = strings.Join(strings.Fields(added[i].Text), " "), strings.TrimSpace(added[i].Say)
		if added[i].Text == "" || added[i].Say == "" || utf8.RuneCountInString(added[i].Text) > 60 || utf8.RuneCountInString(added[i].Say) > 120 {
			return nil, fail(InvalidRequest, "Each word needs up to 60 letters, and up to 120 for how to say it.")
		}
	}
	return c.changeWords(ctx, caller, func(words []Word) ([]Word, error) {
		for _, w := range added {
			at := slices.IndexFunc(words, func(old Word) bool { return strings.EqualFold(old.Text, w.Text) })
			if at < 0 {
				words = append(words, w)
			} else {
				words[at] = w
			}
		}
		if len(words) > maxWords {
			return nil, fail(TooLate, fmt.Sprintf("There is room for %d words. Remove some first.", maxWords))
		}
		return words, nil
	})
}

// RemoveWord goes back to the ordinary way of saying something.
func (c *Core) RemoveWord(ctx context.Context, caller *Caller, text string) ([]Word, error) {
	return c.changeWords(ctx, caller, func(words []Word) ([]Word, error) {
		return slices.DeleteFunc(words, func(w Word) bool { return strings.EqualFold(w.Text, text) }), nil
	})
}

func (c *Core) changeWords(ctx context.Context, caller *Caller, change func([]Word) ([]Word, error)) (words []Word, err error) {
	if err := NeedPlan(caller); err != nil {
		return nil, err
	}
	err = c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		if err := q.LockWorkspace(ctx, caller.Workspace); err != nil {
			return err
		}
		var provided string
		if words, provided, err = c.words(ctx, q, caller.Workspace); err != nil {
			return err
		}
		before := slices.Clone(words)
		if words, err = change(words); err != nil {
			return err
		}
		slices.SortFunc(words, func(a, b Word) int { return strings.Compare(strings.ToLower(a.Text), strings.ToLower(b.Text)) })
		if slices.Equal(before, words) {
			return nil
		}
		sent := make([]cartesia.Word, len(words))
		for i, w := range words {
			sent[i] = cartesia.Word(w)
		}
		if provided, err = c.provider.SaveWords(ctx, provided, "vocabbia-"+caller.Workspace.String(), sent); err != nil {
			if errors.Is(err, cartesia.ErrRejected) {
				return fail(InvalidRequest, "One of these can't be said. Write it the way it sounds, such as kaar-TEE-zhuh.")
			}
			return providerError(err)
		}
		items, err := json.Marshal(words)
		if err != nil {
			return err
		}
		return q.SaveWords(ctx, dbgen.SaveWordsParams{WorkspaceID: caller.Workspace, ProviderDictID: provided, Items: items})
	})
	return words, err
}

// ───────────────────────── Accents ─────────────────────────

// Accent is one way a voice can speak.
type Accent struct {
	ID     string `json:"id"`
	Locale string `json:"locale"`
	Native bool   `json:"native"`
}

func keptAccents(from []cartesia.Accent) ([]byte, error) {
	kept := make([]Accent, len(from))
	for i, a := range from {
		kept[i] = Accent{a.ID, strings.ReplaceAll(a.Locale, "_", "-"), a.Native}
	}
	return json.Marshal(kept)
}

// AccentOptions lists the accents that someone's own voice can learn.
func (c *Core) AccentOptions(ctx context.Context) ([]cartesia.AccentOption, error) {
	found, err := c.provider.AccentOptions(ctx)
	if err != nil {
		return nil, providerError(err)
	}
	return found, nil
}

// TeachAccent makes one of the caller's own voices sound native in one more accent.
func (c *Core) TeachAccent(ctx context.Context, caller *Caller, id uuid.UUID, accent string) (*dbgen.Voice, error) {
	voice, err := c.ownVoice(ctx, caller, id)
	if err != nil {
		return nil, err
	}
	options, err := c.AccentOptions(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(options, func(o cartesia.AccentOption) bool { return o.ID == accent }) {
		return nil, fail(InvalidRequest, "There is no such accent.")
	}
	var has []Accent
	if err := json.Unmarshal(voice.Accents, &has); err != nil {
		return nil, err
	}
	if slices.ContainsFunc(has, func(a Accent) bool { return a.ID == accent }) {
		return voice, nil
	}
	if len(has) >= 10 {
		return nil, fail(TooLate, "A voice can have ten accents. This one has them all.")
	}
	own, best := "", 0 // What it was most likely recorded in: the Indian accent of its language, if there is one.
	for _, o := range options {
		likely := 1
		switch o.Locale {
		case voice.Language + "-IN":
			likely = 3
		case "en-US":
			likely = 2
		}
		if o.Language == voice.Language && likely > best {
			own, best = o.ID, likely
		}
	}
	taught, err := c.provider.TeachAccent(ctx, *voice.ProviderVoiceID, own, accent)
	if err != nil {
		c.log.Warn("accent refused", "voice", id, "accent", accent, "problem", err.Error())
		if errors.Is(err, cartesia.ErrRejected) {
			return nil, fail(InvalidRequest, "This voice could not learn that accent. Please try another one.")
		}
		return nil, providerError(err)
	}
	kept, err := keptAccents(taught.Accents)
	if err != nil {
		return nil, err
	}
	saving, cancel := finishing(ctx)
	defer cancel()
	after, err := c.queries.SetAccents(saving, dbgen.SetAccentsParams{ID: id, Accents: kept})
	return &after, err
}

func (c *Core) ownVoice(ctx context.Context, caller *Caller, id uuid.UUID) (*dbgen.Voice, error) {
	if err := NeedPlan(caller); err != nil {
		return nil, err
	}
	voice, err := c.Voice(ctx, caller, id)
	if err != nil {
		return nil, err
	}
	if voice.WorkspaceID == nil || *voice.WorkspaceID != caller.Workspace || voice.Status != "ready" {
		return nil, fail(NotFound, "There is no such voice among your own voices.")
	}
	return voice, nil
}

// ───────────────────────── Sharing ─────────────────────────

// Share is a link to one of someone's own voices.
type Share struct {
	Code   string // empty while it is not shared
	Guests int32  // how many people added it
}

// Shared says whether a voice is shared.
func (c *Core) Shared(ctx context.Context, caller *Caller, id uuid.UUID) (*Share, error) {
	if _, err := c.ownVoice(ctx, caller, id); err != nil {
		return nil, err
	}
	row, err := c.queries.GetShare(ctx, id)
	if missing(err) {
		return &Share{}, nil
	}
	return &Share{row.Code, row.Guests}, err
}

// ShareVoice makes a link. Whoever opens it can speak with the voice, but not change it.
func (c *Core) ShareVoice(ctx context.Context, caller *Caller, id uuid.UUID, agreed bool) (*Share, error) {
	if _, err := c.ownVoice(ctx, caller, id); err != nil {
		return nil, err
	}
	if !agreed {
		return nil, fail(ConsentRequired, "Only share a voice when its speaker said yes to other people using it. Send agreed=true once they have.")
	}
	if _, err := c.queries.ShareVoice(ctx, dbgen.ShareVoiceParams{VoiceID: id, Code: rand.Text()[:16]}); err != nil {
		return nil, err
	}
	return c.Shared(ctx, caller, id)
}

// StopSharing takes the voice back from everyone.
func (c *Core) StopSharing(ctx context.Context, caller *Caller, id uuid.UUID) error {
	if _, err := c.ownVoice(ctx, caller, id); err != nil {
		return err
	}
	return c.queries.StopSharing(ctx, id)
}

// FindShare shows what a link leads to, and who made it.
func (c *Core) FindShare(ctx context.Context, code string) (*dbgen.FindShareRow, error) {
	found, err := c.queries.FindShare(ctx, code)
	if missing(err) {
		return nil, fail(NotFound, "This link does not work any more. Ask for a new one.")
	}
	found.Owner, _, _ = strings.Cut(found.Owner, " ") // A first name is enough to know who it came from.
	return &found, err
}

// AcceptShare adds a shared voice to the caller's voices.
func (c *Core) AcceptShare(ctx context.Context, caller *Caller, code string) (*dbgen.Voice, error) {
	if err := NeedPlan(caller); err != nil {
		return nil, err
	}
	found, err := c.FindShare(ctx, code)
	if err != nil {
		return nil, err
	}
	if *found.Voice.WorkspaceID != caller.Workspace {
		err = c.queries.AddGuest(ctx, dbgen.AddGuestParams{WorkspaceID: caller.Workspace, VoiceID: found.Voice.ID})
	}
	return &found.Voice, err
}

// LeaveShare removes a shared voice from the caller's voices.
func (c *Core) LeaveShare(ctx context.Context, caller *Caller, id uuid.UUID) error {
	changed, err := c.queries.RemoveGuest(ctx, dbgen.RemoveGuestParams{WorkspaceID: caller.Workspace, VoiceID: id})
	if err == nil && changed == 0 {
		return fail(NotFound, "This voice was not shared with you.")
	}
	return err
}

// ───────────────────────── Subtitles and totals ─────────────────────────

// Captions turns a transcript into subtitles, as srt or vtt.
func (c *Core) Captions(ctx context.Context, caller *Caller, id uuid.UUID, format string) (string, error) {
	job, err := c.Job(ctx, caller, id)
	if err != nil {
		return "", err
	}
	var heard Transcript
	if job.Kind != "transcription" || json.Unmarshal(job.Result, &heard) != nil || len(heard.Words) == 0 {
		return "", fail(NotFound, "There are no subtitles for this one.")
	}
	return captions(heard.Words, format), nil
}

func captions(words []cartesia.Heard, format string) string {
	const longest, widest, gap = 6.0, 42, 0.8 // seconds, letters, seconds of silence
	var out strings.Builder
	comma := ","
	if format == "vtt" {
		comma = "."
		out.WriteString("WEBVTT\n\n")
	}
	stamp := func(seconds float64) string {
		d := time.Duration(max(0, seconds) * float64(time.Second)).Round(time.Millisecond)
		return fmt.Sprintf("%02d:%02d:%02d%s%03d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60, comma, d.Milliseconds()%1000)
	}
	number, line, from := 0, "", 0.0
	for i, w := range words {
		text := strings.TrimSpace(w.Word)
		if line == "" {
			from = w.Start
		} else {
			line += " "
		}
		line += text
		last := i == len(words)-1
		if last || utf8.RuneCountInString(line)+utf8.RuneCountInString(words[i+1].Word) > widest || words[i+1].Start-w.End > gap ||
			words[i+1].End-from > longest || strings.ContainsAny(text, ".!?।؟。") {
			number++
			_, _ = fmt.Fprintf(&out, "%d\n%s --> %s\n%s\n\n", number, stamp(from), stamp(w.End), strings.TrimSpace(line))
			line = ""
		}
	}
	return out.String()
}

// Totals is everything a workspace ever made.
func (c *Core) Totals(ctx context.Context, caller *Caller) (dbgen.TotalsRow, error) {
	return c.queries.Totals(ctx, caller.Workspace)
}
