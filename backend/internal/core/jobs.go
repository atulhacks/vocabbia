package core

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

const partLength = 1_500 // Long enough to sound natural, short enough to share the slots fairly.

// LongSpeech asks a worker to make a long script.
type LongSpeech struct {
	Job uuid.UUID `json:"job"`
}

// Kind names the job in the queue.
func (LongSpeech) Kind() string { return "long_speech" }

// InsertOpts says how often a failure is worth trying again.
func (LongSpeech) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 3} }

// Progress is how far a long script has come.
type Progress struct {
	Done  int `json:"parts_done"`
	Total int `json:"parts_total"`
}

var errNoStorage = fail(NotAvailableYet, "Long scripts are not available yet, because there is nowhere to keep the audio.")

// Queue accepts a long script for a worker to make.
func (c *Core) Queue(ctx context.Context, caller *Caller, s Speech, idempotency string) (*dbgen.Job, error) {
	if c.store == nil {
		return nil, errNoStorage
	}
	if _, err := c.check(ctx, caller, &s, int(^uint32(0)>>1)); err != nil {
		return nil, err
	}
	priority := min(4, max(1, int(caller.Plan.Priority)/10)) // River runs 1 first.
	id, earlier, err := c.open(ctx, caller, speech(s), "queued", idempotency, 24*time.Hour, func(tx pgx.Tx, id uuid.UUID) error {
		_, err := c.queue.InsertTx(ctx, tx, LongSpeech{id}, &river.InsertOpts{Priority: priority})
		return err
	})
	if err != nil {
		return nil, err
	}
	if earlier != nil {
		return earlier, nil
	}
	return c.Job(ctx, caller, id)
}

// Job returns one of the caller's jobs.
func (c *Core) Job(ctx context.Context, caller *Caller, id uuid.UUID) (*dbgen.Job, error) {
	job, err := c.queries.GetJob(ctx, dbgen.GetJobParams{ID: id, WorkspaceID: caller.Workspace})
	if missing(err) {
		return nil, fail(NotFound, "There is no such job.")
	}
	return &job, err
}

// JobFilter narrows the history.
type JobFilter struct {
	Search, Kind, Source string
	Before               *uuid.UUID
	Limit                int32
}

// Jobs lists the newest first. Pass the last id of one page to get the next.
func (c *Core) Jobs(ctx context.Context, caller *Caller, f JobFilter) ([]dbgen.Job, error) {
	return c.queries.ListJobs(ctx, dbgen.ListJobsParams{
		WorkspaceID: caller.Workspace, Before: f.Before, Limit: f.Limit, Kind: f.Kind, Source: f.Source, Search: strings.TrimSpace(f.Search),
	})
}

// Cancel stops a job that no worker has started, and returns its credits.
func (c *Core) Cancel(ctx context.Context, caller *Caller, id uuid.UUID) (*dbgen.Job, error) {
	if _, err := c.Job(ctx, caller, id); err != nil {
		return nil, err
	}
	err := c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		changed, err := q.CancelJob(ctx, dbgen.CancelJobParams{ID: id, WorkspaceID: caller.Workspace})
		if err != nil {
			return err
		}
		if changed == 0 {
			return fail(TooLate, "This job has already started, so it can no longer be cancelled.")
		}
		_, err = q.SettleCredits(ctx, dbgen.SettleCreditsParams{ID: id, Used: 0})
		return err
	})
	if err != nil {
		return nil, err
	}
	return c.Job(ctx, caller, id)
}

// RemoveJob takes finished work out of the library. It is wiped a day later.
func (c *Core) RemoveJob(ctx context.Context, caller *Caller, id uuid.UUID) error {
	if _, err := c.Job(ctx, caller, id); err != nil {
		return err
	}
	changed, err := c.queries.RemoveJob(ctx, dbgen.RemoveJobParams{ID: id, WorkspaceID: caller.Workspace})
	if err == nil && changed == 0 {
		return fail(TooLate, "This is still being made. Remove it when it has finished.")
	}
	return err
}

// RestoreJob undoes RemoveJob for a day.
func (c *Core) RestoreJob(ctx context.Context, caller *Caller, id uuid.UUID) (*dbgen.Job, error) {
	changed, err := c.queries.RestoreJob(ctx, dbgen.RestoreJobParams{ID: id, WorkspaceID: caller.Workspace})
	if err != nil {
		return nil, err
	}
	if changed == 0 {
		return nil, fail(NotFound, "This is gone and can no longer be brought back.")
	}
	return c.Job(ctx, caller, id)
}

// JobAudio opens the audio a job made. The caller must close it.
func (c *Core) JobAudio(ctx context.Context, caller *Caller, id uuid.UUID) (io.ReadSeekCloser, *dbgen.Asset, error) {
	job, err := c.Job(ctx, caller, id)
	if err != nil {
		return nil, nil, err
	}
	if job.OutputAssetID == nil {
		return nil, nil, fail(NotFound, "This job has no audio, or its audio was deleted after 90 days.")
	}
	return c.openAudio(ctx, caller, *job.OutputAssetID)
}

func (c *Core) openAudio(ctx context.Context, caller *Caller, asset uuid.UUID) (io.ReadSeekCloser, *dbgen.Asset, error) {
	if c.store == nil {
		return nil, nil, fail(NotFound, "This audio is not available.")
	}
	row, err := c.queries.GetAsset(ctx, dbgen.GetAssetParams{ID: asset, WorkspaceID: caller.Workspace})
	if missing(err) {
		return nil, nil, fail(NotFound, "This audio was deleted after 90 days.")
	}
	if err != nil {
		return nil, nil, err
	}
	body, err := c.store.Open(ctx, row.StorageKey)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, fail(NotFound, "This audio is not there any more. Please make it again.")
	}
	if err != nil {
		return nil, nil, c.shut(err)
	}
	return body, &row, nil
}

// shut says that our file storage does not answer, in words a customer can use.
func (c *Core) shut(reason error) error {
	c.log.Error("the file storage refused", "problem", reason.Error())
	return &Error{Code: ProviderUnavailable, Message: "Saved audio can’t be reached right now. Nothing is lost, and we are on it. Please try again later.", RetryAfter: time.Minute}
}

// MakeLongSpeech does the work of one long script. last means a failure now is final.
func (c *Core) MakeLongSpeech(ctx context.Context, id uuid.UUID, last bool) error {
	job, err := c.queries.GetJobForWork(ctx, id)
	if missing(err) {
		return nil
	}
	if err != nil {
		return err
	}
	started, err := c.queries.StartJob(ctx, id)
	if err != nil || started == 0 { // Cancelled or already finished.
		return err
	}
	err = c.makeLongSpeech(ctx, &job)
	if err == nil {
		return nil
	}
	// Some problems will not go away by themselves, so there is no point in trying again.
	hopeless := errors.Is(err, cartesia.ErrRejected) || errors.Is(err, cartesia.ErrNotFound)
	var known *Error
	hopeless = hopeless || errors.As(err, &known) && known.Code != QueueFull && known.Code != TooManyAtOnce && known.Code != ProviderUnavailable
	if last || hopeless {
		_ = c.giveBack(ctx, id, err)
		return river.JobCancel(err)
	}
	return err
}

func (c *Core) makeLongSpeech(ctx context.Context, job *dbgen.Job) error {
	var s Speech
	if err := json.Unmarshal(job.Input, &s); err != nil {
		return err
	}
	if c.store == nil {
		return fail(NotAvailableYet, "Long scripts are not available yet.")
	}
	if err := c.store.Check(ctx); err != nil { // Or we pay for speech that has nowhere to go.
		return c.shut(err)
	}
	voice, err := c.queries.GetVoice(ctx, dbgen.GetVoiceParams{ID: s.Voice, WorkspaceID: &job.WorkspaceID})
	if missing(err) || err == nil && voice.ProviderVoiceID == nil {
		return cartesia.ErrNotFound
	}
	if err != nil {
		return err
	}
	own := int32(1)
	if plan, err := c.queries.GetActivePlan(ctx, job.WorkspaceID); err == nil {
		own = plan.MaxConcurrency
	} else if !missing(err) { // Work that was paid for is finished even if the plan has just ended.
		return err
	}

	file, err := os.CreateTemp("", "vocabbia-*")
	if err != nil {
		return err
	}
	defer func() { _ = file.Close(); _ = os.Remove(file.Name()) }()
	format := cartesia.MP3
	if s.Format == "wav" { // Raw samples join without a click. The header is added at the end.
		format = cartesia.PCM
		if _, err := file.Write(make([]byte, wavHeader)); err != nil {
			return err
		}
	}
	words := c.dictionary(ctx, job.WorkspaceID, s)
	parts := split(s.Text, partLength)
	for i, part := range parts {
		saying := said(s, *voice.ProviderVoiceID, part, format)
		saying.Dictionary = words
		if err := c.part(ctx, job.WorkspaceID, own, file, voice.CreatedAt, saying); err != nil {
			return err
		}
		progress, err := json.Marshal(Progress{i + 1, len(parts)})
		if err != nil {
			return err
		}
		if err := c.queries.SetJobProgress(ctx, dbgen.SetJobProgressParams{ID: job.ID, Result: progress}); err != nil {
			return err
		}
	}
	size, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if s.Format == "wav" {
		if _, err := file.WriteAt(header(size-wavHeader), 0); err != nil {
			return err
		}
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	key := fmt.Sprintf("speech/%s/%s.%s", job.WorkspaceID, job.ID, s.Format)
	if err := c.store.Put(ctx, key, ContentType(s.Format), file, size); err != nil {
		return c.shut(err)
	}
	until := time.Now().Add(keepAudio)
	ctx, cancel := finishing(ctx)
	defer cancel()
	asset, err := c.queries.CreateAsset(ctx, dbgen.CreateAssetParams{
		WorkspaceID: job.WorkspaceID, Kind: "speech", StorageKey: key, ContentType: ContentType(s.Format), Bytes: size, DeleteAfter: &until,
	})
	if err != nil {
		return err
	}
	return c.settle(ctx, job.ID, Cost(s.Text), &asset)
}

// part makes one part and adds it to the file, or leaves the file as it was.
func (c *Core) part(ctx context.Context, workspace uuid.UUID, own int32, file *os.File, voiceMade time.Time, s cartesia.Speech) error {
	start, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	for attempt := 1; ; attempt++ {
		err := func() error {
			free, err := c.takeSlot(ctx, workspace, own, long, 10*time.Minute)
			if err != nil {
				return err
			}
			defer free()
			limited, cancel := context.WithTimeout(ctx, slotLasts-30*time.Second)
			defer cancel()
			body, err := c.ask(limited, voiceMade, s)
			if err != nil {
				return err
			}
			defer func() { _ = body.Close() }()
			if _, err := io.Copy(file, body); err != nil {
				return fmt.Errorf("%w: the audio was cut off", cartesia.ErrUnavailable)
			}
			return nil
		}()
		if err == nil || attempt == 3 || ctx.Err() != nil || !errors.Is(err, cartesia.ErrUnavailable) && !errors.Is(err, cartesia.ErrBusy) {
			return err
		}
		if _, err := file.Seek(start, io.SeekStart); err != nil {
			return err
		}
		if err := file.Truncate(start); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt) * time.Second):
		}
	}
}

// split cuts a script into parts, preferring the end of a paragraph, then a sentence, then a word.
func split(text string, limit int) (parts []string) {
	rest := []rune(text)
	for len(rest) > limit {
		cut := lastBreak(rest[:limit+1])
		if part := strings.TrimSpace(string(rest[:cut])); part != "" {
			parts = append(parts, part)
		}
		rest = rest[cut:]
	}
	if part := strings.TrimSpace(string(rest)); part != "" {
		parts = append(parts, part)
	}
	return parts
}

func lastBreak(text []rune) int {
	paragraph, sentence, word := 0, 0, 0
	inside := false // an instruction such as <break time="1s"/>, which has to stay in one piece
	for i := 1; i < len(text); i++ {
		before, next := text[i-1], text[i]
		if before == '<' && (unicode.IsLetter(next) || next == '/') {
			inside = true
		}
		if inside {
			inside = before != '>' && before != '\n'
			if inside {
				continue
			}
		}
		switch {
		case before == '\n':
			paragraph = i
		case strings.ContainsRune("。！？।॥", before), strings.ContainsRune(".!?…؟۔", before) && unicode.IsSpace(next):
			sentence = i
		case unicode.IsSpace(before):
			word = i
		}
	}
	// A very early break would make a tiny part, so a later, weaker one is better.
	for _, at := range []int{paragraph, sentence, word} {
		if at > len(text)/3 {
			return at
		}
	}
	if at := max(paragraph, sentence, word); at > 0 {
		return at
	}
	return len(text) - 1 // One enormous word, or a language written without spaces.
}

const wavHeader = 44

func header(size int64) []byte {
	data := uint32(min(size, int64(^uint32(0))-wavHeader)) //nolint:gosec // It is at most the largest uint32.
	h := []byte("RIFF")
	h = binary.LittleEndian.AppendUint32(h, data+wavHeader-8)
	h = append(h, "WAVEfmt "...)
	h = binary.LittleEndian.AppendUint32(h, 16)
	h = binary.LittleEndian.AppendUint16(h, 1) // PCM
	h = binary.LittleEndian.AppendUint16(h, 1) // mono
	h = binary.LittleEndian.AppendUint32(h, cartesia.SampleRate)
	h = binary.LittleEndian.AppendUint32(h, cartesia.SampleRate*2)
	h = binary.LittleEndian.AppendUint16(h, 2)
	h = binary.LittleEndian.AppendUint16(h, 16)
	h = append(h, "data"...)
	return binary.LittleEndian.AppendUint32(h, data)
}
