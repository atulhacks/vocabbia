package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
	"github.com/atulhacks/vocabbia/backend/internal/language"
)

const (
	// LiveLimit is the most text one live request may have. Longer scripts are jobs, which survive a
	// lost connection.
	LiveLimit = 5_000
	keepAudio = 90 * 24 * time.Hour
)

// Emotions we offer. They only work in English.
var Emotions = []string{
	"neutral", "happy", "excited", "enthusiastic", "elated", "euphoric", "triumphant", "amazed", "surprised", "flirtatious",
	"curious", "content", "peaceful", "serene", "calm", "grateful", "affectionate", "trust", "sympathetic", "anticipation",
	"mysterious", "angry", "mad", "outraged", "frustrated", "agitated", "threatened", "disgusted", "contempt", "envious",
	"sarcastic", "ironic", "sad", "dejected", "melancholic", "disappointed", "hurt", "guilty", "bored", "tired", "rejected",
	"nostalgic", "wistful", "apologetic", "hesitant", "insecure", "confused", "resigned", "anxious", "panicked", "alarmed",
	"scared", "proud", "confident", "distant", "skeptical", "contemplative", "determined",
}

// Speech is one thing to say. It is stored with the job, so its JSON names must not change.
type Speech struct {
	Voice    uuid.UUID `json:"voice_id"`
	Text     string    `json:"text"`
	Language string    `json:"language"`
	Format   string    `json:"format"`
	Speed    float64   `json:"speed"`
	Volume   float64   `json:"volume"`
	Emotion  string    `json:"emotion,omitempty"`
	Model    string    `json:"model,omitempty"`
	Plain    bool      `json:"plain,omitempty"`    // numbers and symbols as they are written
	AsIs     bool      `json:"no_words,omitempty"` // without the workspace's own pronunciations
}

// Cost counts characters the way people do: one letter, one credit, whatever the alphabet. A whole
// instruction, such as a pause, counts as one.
func Cost(text string) int64 {
	return int64(utf8.RuneCountInString(language.Tags.ReplaceAllString(text, "·")))
}

// ContentType is what a browser should be told about the audio.
func ContentType(format string) string {
	if format == "wav" {
		return "audio/wav"
	}
	return "audio/mpeg"
}

// check fills in what was left out and returns the voice.
func (c *Core) check(ctx context.Context, caller *Caller, s *Speech, limit int) (*dbgen.Voice, error) {
	if err := NeedPlan(caller); err != nil {
		return nil, err
	}
	s.Text = strings.TrimSpace(s.Text)
	length := Cost(s.Text)
	if length == 0 {
		return nil, fail(InvalidRequest, "There is no text to say.")
	}
	limit = min(limit, int(caller.Plan.MaxCharsPerRequest))
	if length > int64(limit) {
		return nil, &Error{
			Code: TextTooLong, Message: fmt.Sprintf("This has %d characters and the limit here is %d.", length, limit),
			Details: map[string]any{"length": length, "limit": limit},
		}
	}
	voice, err := c.queries.GetVoice(ctx, dbgen.GetVoiceParams{ID: s.Voice, WorkspaceID: &caller.Workspace})
	if missing(err) || err == nil && voice.Status != "ready" {
		return nil, fail(NotFound, "There is no such voice, or it is not ready yet.")
	}
	if err != nil {
		return nil, err
	}
	if s.Language == "" || s.Language == "auto" {
		s.Language = language.Guess(s.Text, voice.Language)
	}
	base, _, _ := strings.Cut(s.Language, "-")
	if s.Model != "" && s.Model != "3.6" && (base == "or" || base == "ur") {
		return nil, fail(InvalidRequest, "Only the newest model speaks this language. Leave model out, or choose 3.6.")
	}
	if s.Emotion != "" && base != "en" {
		return nil, fail(InvalidRequest, "Emotions only work in English for now. Leave emotion out for other languages.")
	}
	return &voice, nil
}

// work is a job about to start.
type work struct {
	kind  string
	title string
	voice *uuid.UUID
	input any
	cost  int64
}

func speech(s Speech) work {
	return work{kind: "speech", title: title(s.Text), voice: &s.Voice, input: s, cost: Cost(s.Text)}
}

// open saves a job and holds its credits in one step. It returns the earlier job when this
// idempotency key was used before.
func (c *Core) open(ctx context.Context, caller *Caller, w work, status, idempotency string, lasts time.Duration, also func(pgx.Tx, uuid.UUID) error) (uuid.UUID, *dbgen.Job, error) {
	input, err := json.Marshal(w.input)
	if err != nil {
		return uuid.Nil, nil, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, nil, err
	}
	job := dbgen.CreateJobParams{
		ID: id, WorkspaceID: caller.Workspace, ApiKeyID: caller.key, Kind: w.kind, Source: caller.Source,
		Status: status, VoiceID: w.voice, Title: w.title, Input: input,
	}
	if idempotency != "" {
		sum := sha256.Sum256(append([]byte(status+"\n"), input...))
		job.IdempotencyKey, job.RequestHash = &idempotency, sum[:]
	}
	var earlier *dbgen.Job
	err = c.inTx(ctx, func(tx pgx.Tx, q *dbgen.Queries) error {
		_, err := q.CreateJob(ctx, job)
		if missing(err) {
			found, err := q.GetJobByIdempotencyKey(ctx, dbgen.GetJobByIdempotencyKeyParams{WorkspaceID: caller.Workspace, IdempotencyKey: &idempotency})
			if missing(err) { // It failed a moment ago and gave up the key.
				return &Error{Code: IdempotencyConflict, Message: "Another request with this Idempotency-Key just finished. Please try again.", RetryAfter: time.Second}
			}
			if err != nil {
				return err
			}
			if !bytes.Equal(found.RequestHash, job.RequestHash) {
				return fail(IdempotencyConflict, "This Idempotency-Key was already used for a different request.")
			}
			earlier = &found
			return nil
		}
		if err != nil {
			return err
		}
		if err := c.hold(ctx, q, caller, id, w.cost, lasts); err != nil {
			return err
		}
		if also != nil {
			return also(tx, id)
		}
		return nil
	})
	return id, earlier, err
}

func (c *Core) hold(ctx context.Context, q *dbgen.Queries, caller *Caller, id uuid.UUID, cost int64, lasts time.Duration) error {
	ok, err := q.ReserveCredits(ctx, dbgen.ReserveCreditsParams{ID: id, WorkspaceID: caller.Workspace, Amount: cost, Lasts: lasts})
	if err != nil {
		return err
	}
	if !ok {
		balance, err := q.GetBalance(ctx, caller.Workspace)
		if err != nil && !missing(err) {
			return err
		}
		if balance.Available >= cost { // Enough credits, so the plan must have ended just now.
			return fail(NoActivePlan, "Your plan has ended. Renew it to keep going.")
		}
		return &Error{
			Code:    NotEnoughCredits,
			Message: fmt.Sprintf("This needs %d credits and you have %d. Shorten the text or upgrade your plan.", cost, balance.Available),
			Details: map[string]any{"needed": cost, "available": balance.Available},
		}
	}
	if caller.key != nil && caller.keyLimit != nil {
		// Holding credits locked the balance, so two requests with one key are counted in turn.
		used, err := q.KeyCreditsUsed(ctx, dbgen.KeyCreditsUsedParams{ApiKeyID: caller.key, CreatedAt: caller.Plan.PeriodStart})
		if err != nil {
			return err
		}
		if used > *caller.keyLimit { // This request is already part of what was used.
			return &Error{
				Code: NotEnoughCredits, Message: "This would pass the monthly limit set on this API key.",
				Details: map[string]any{"needed": cost, "key_limit": *caller.keyLimit, "available": max(0, *caller.keyLimit-(used-cost))},
			}
		}
	}
	return nil
}

// Audio is speech on its way to a customer.
type Audio struct {
	Job       uuid.UUID
	Format    string
	Credits   int64
	Remaining int64
	Replayed  bool // the first answer to an earlier, identical request
	body      io.ReadCloser
	send      func(ctx context.Context, to io.Writer) error
}

// Send copies the audio to the customer and settles the credits. After an error the connection must
// be broken, so nobody mistakes half a file for a whole one.
func (a *Audio) Send(ctx context.Context, to io.Writer) error {
	if a.send != nil {
		return a.send(ctx, to)
	}
	defer func() { _ = a.body.Close() }()
	_, err := io.Copy(to, a.body)
	return err
}

// settles is how long the provider may take to recognise a voice it has just made. It is usually a
// few seconds.
const settles = 30 * time.Second

// ask speaks through the provider, and waits for a brand new voice instead of calling it missing.
func (c *Core) ask(ctx context.Context, voiceMade time.Time, s cartesia.Speech) (io.ReadCloser, error) {
	for {
		body, err := c.provider.Speak(ctx, s)
		if !errors.Is(err, cartesia.ErrNotFound) || time.Since(voiceMade) > settles {
			return body, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(1500 * time.Millisecond):
		}
	}
}

// Speak starts live speech. It returns once audio is arriving, so every problem before that is an
// ordinary error and costs nothing.
func (c *Core) Speak(ctx context.Context, caller *Caller, s Speech, idempotency string) (*Audio, error) {
	voice, err := c.check(ctx, caller, &s, LiveLimit)
	if err != nil {
		return nil, err
	}
	id, earlier, err := c.open(ctx, caller, speech(s), "running", idempotency, 15*time.Minute, nil)
	if err != nil {
		return nil, err
	}
	if earlier != nil {
		return c.replay(ctx, caller, earlier, s.Format)
	}
	free, err := c.takeSlot(ctx, caller.Workspace, caller.Plan.MaxConcurrency, live, c.patience)
	if err != nil {
		return nil, c.giveBack(ctx, id, err)
	}
	// Always done before the slot expires, so a stuck connection cannot lead to one too many.
	limited, cancel := context.WithTimeout(ctx, slotLasts-30*time.Second)
	saying := said(s, *voice.ProviderVoiceID, s.Text, cartesia.Format(s.Format))
	saying.Dictionary = c.dictionary(ctx, caller.Workspace, s)
	body, err := c.ask(limited, voice.CreatedAt, saying)
	if err != nil {
		if limited.Err() != nil && ctx.Err() == nil {
			err = fmt.Errorf("%w: it took too long", cartesia.ErrUnavailable)
		}
		cancel()
		free()
		return nil, c.giveBack(ctx, id, err)
	}
	available, _, err := c.Balance(ctx, caller)
	if err != nil {
		_ = body.Close()
		cancel()
		free()
		return nil, c.giveBack(ctx, id, err)
	}
	cost := Cost(s.Text)
	return &Audio{
		Job: id, Format: s.Format, Credits: cost, Remaining: available,
		send: func(ctx context.Context, to io.Writer) error {
			defer free()
			defer cancel()
			defer func() { _ = body.Close() }()
			return c.deliver(ctx, caller, id, s.Format, cost, body, to)
		},
	}, nil
}

// deliver charges for speech that was made, even if the customer hung up while it played, because
// the provider charges us then too. Speech the provider failed to finish is free.
func (c *Core) deliver(ctx context.Context, caller *Caller, id uuid.UUID, format string, cost int64, from io.Reader, to io.Writer) error {
	copied := &bytes.Buffer{}
	buffer := make([]byte, 32<<10)
	var gone error
	for {
		n, err := from.Read(buffer)
		if n > 0 && gone == nil {
			if c.store != nil {
				copied.Write(buffer[:n])
			}
			_, gone = to.Write(buffer[:n])
		}
		if gone != nil || errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if ctx.Err() != nil { // Hanging up also stops the provider.
				gone = ctx.Err()
				break
			}
			return c.giveBack(ctx, id, fmt.Errorf("%w: the audio was cut off", cartesia.ErrUnavailable))
		}
	}
	ctx, cancel := finishing(ctx)
	defer cancel()
	if err := c.settle(ctx, id, cost, nil); err != nil {
		return err
	}
	if gone == nil && c.store != nil {
		if asset, err := c.save(ctx, caller.Workspace, id, format, copied); err != nil {
			c.log.Error("speech was delivered but not kept", "job", id, "problem", err.Error())
		} else if err := c.queries.AttachAudio(ctx, dbgen.AttachAudioParams{ID: id, OutputAssetID: asset}); err != nil {
			c.log.Error("speech was kept but not linked to its job", "job", id, "problem", err.Error())
		}
	}
	return gone
}

func (c *Core) replay(ctx context.Context, caller *Caller, job *dbgen.Job, format string) (*Audio, error) {
	if job.Status == "queued" || job.Status == "running" {
		return nil, &Error{Code: IdempotencyConflict, Message: "The first request with this Idempotency-Key is still being answered.", RetryAfter: 2 * time.Second}
	}
	if job.OutputAssetID == nil {
		return nil, fail(IdempotencyConflict, "This request was already answered and charged once, and its audio was not kept. Use a new Idempotency-Key to make it again.")
	}
	body, _, err := c.openAudio(ctx, caller, *job.OutputAssetID)
	if err != nil {
		return nil, err
	}
	available, _, err := c.Balance(ctx, caller)
	if err != nil {
		_ = body.Close()
		return nil, err
	}
	return &Audio{Job: job.ID, Format: format, Remaining: available, Replayed: true, body: body}, nil
}

// settle finishes a job and its credits in one step.
func (c *Core) settle(ctx context.Context, id uuid.UUID, cost int64, asset *uuid.UUID) error {
	return c.inTx(ctx, func(tx pgx.Tx, q *dbgen.Queries) error {
		if _, err := q.SettleCredits(ctx, dbgen.SettleCreditsParams{ID: id, Used: cost}); err != nil {
			return err
		}
		job, err := q.SucceedJob(ctx, dbgen.SucceedJobParams{ID: id, CreditsUsed: &cost, OutputAssetID: asset})
		if missing(err) {
			return nil // Finished before.
		}
		if err != nil {
			return err
		}
		if err := q.CountUsage(ctx, dbgen.CountUsageParams{WorkspaceID: job.WorkspaceID, Kind: job.Kind, Source: job.Source, Credits: cost}); err != nil {
			return err
		}
		return c.tell(ctx, tx, q, &job)
	})
}

// giveBack returns a failed job's credits and turns the reason into one a customer can read.
func (c *Core) giveBack(ctx context.Context, id uuid.UUID, reason error) error {
	if errors.Is(reason, cartesia.ErrQuota) || errors.Is(reason, cartesia.ErrNotSetUp) {
		c.log.Error("nobody can make speech until this is fixed", "problem", reason.Error())
	} else {
		c.log.Warn("speech failed", "job", id, "problem", reason.Error())
	}
	shown := providerError(reason)
	code := string(Internal)
	var known *Error
	if errors.As(shown, &known) {
		code = string(known.Code)
	}
	ctx, cancel := finishing(ctx)
	defer cancel()
	err := c.inTx(ctx, func(tx pgx.Tx, q *dbgen.Queries) error {
		if _, err := q.SettleCredits(ctx, dbgen.SettleCreditsParams{ID: id, Used: 0}); err != nil {
			return err
		}
		job, err := q.FailJob(ctx, dbgen.FailJobParams{ID: id, ErrorCode: &code})
		if missing(err) {
			return nil // Finished before.
		}
		if err != nil {
			return err
		}
		return c.tell(ctx, tx, q, &job)
	})
	if err != nil { // The minute check gives them back later.
		c.log.Error("credits were not returned yet", "job", id, "problem", err.Error())
	}
	return shown
}

func (c *Core) save(ctx context.Context, workspace, job uuid.UUID, format string, audio *bytes.Buffer) (*uuid.UUID, error) {
	key := fmt.Sprintf("speech/%s/%s.%s", workspace, job, format)
	size := int64(audio.Len())
	if err := c.store.Put(ctx, key, ContentType(format), audio, size); err != nil {
		return nil, err
	}
	until := time.Now().Add(keepAudio)
	id, err := c.queries.CreateAsset(ctx, dbgen.CreateAssetParams{
		WorkspaceID: workspace, Kind: "speech", StorageKey: key, ContentType: ContentType(format), Bytes: size, DeleteAfter: &until,
	})
	return &id, err
}

func said(s Speech, voice, text string, format cartesia.Format) cartesia.Speech {
	return cartesia.Speech{VoiceID: voice, Text: text, Language: s.Language, Format: format, Speed: s.Speed, Volume: s.Volume, Emotion: s.Emotion, Model: s.Model, Plain: s.Plain}
}

func title(text string) string {
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) > 80 {
		return string(runes[:79]) + "…"
	}
	return string(runes)
}

// ValidEmotion reports whether we offer this emotion.
func ValidEmotion(name string) bool { return name == "" || slices.Contains(Emotions, name) }
