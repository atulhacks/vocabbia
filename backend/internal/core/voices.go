package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/atulhacks/vocabbia/backend/internal/audio"
	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

const (
	shortestClip = 10 * time.Second
	longestClip  = 60 * time.Second
	keepSamples  = 30 * 24 * time.Hour

	consentVersion = "2026-12-24"
)

// ConsentStatement is what someone agrees to before their voice is cloned. Change consentVersion
// whenever these words change: every clone records which words were agreed to.
const ConsentStatement = "I am the person speaking in this recording, or I have their clear permission. " +
	"I agree to Vocabbia making a copy of this voice, and I will not use it to deceive or harm anyone."

// Languages the speech model can speak.
var Languages = []string{
	"ar", "bg", "bn", "cs", "da", "de", "el", "en", "es", "fi", "fr", "gu", "he", "hi", "hr", "hu", "id", "it", "ja", "ka",
	"kn", "ko", "ml", "mr", "ms", "nl", "no", "or", "pa", "pl", "pt", "ro", "ru", "sk", "sv", "ta", "te", "th", "tl", "tr",
	"uk", "ur", "vi", "zh",
}

// Heard is every language a recording can be turned into text from.
var Heard = append(slices.DeleteFunc(slices.Clone(Languages), func(l string) bool { return l == "or" }), "as", "ne", "si", "sw", "yue")

// VoiceFilter narrows a list of voices.
type VoiceFilter struct {
	Owner, Language, Gender, Search string
	Country, Accent                 string // such as IN, and en-GB
	Favourites                      bool
	Cursor                          string
	Size                            int32
}

// Voices lists the library and the caller's own voices by name. next is empty on the last page.
func (c *Core) Voices(ctx context.Context, caller *Caller, f VoiceFilter) (page []dbgen.ListVoicesRow, next string, err error) {
	params := dbgen.ListVoicesParams{
		WorkspaceID: caller.Workspace, Owner: f.Owner, Favourites: f.Favourites, Language: f.Language, Gender: f.Gender, Country: f.Country, Accent: f.Accent,
		Search: strings.TrimSpace(f.Search), PageSize: f.Size + 1,
	}
	if f.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(f.Cursor)
		id, name, found := strings.Cut(string(raw), " ")
		after, parseErr := uuid.Parse(id)
		if err != nil || !found || parseErr != nil {
			return nil, "", fail(InvalidRequest, "This cursor is not valid. Start again from the first page.")
		}
		params.AfterID, params.AfterName = after, name
	}
	page, err = c.queries.ListVoices(ctx, params)
	if err != nil {
		return nil, "", err
	}
	if len(page) > int(f.Size) {
		page = page[:f.Size]
		last := page[len(page)-1].Voice
		next = base64.RawURLEncoding.EncodeToString([]byte(last.ID.String() + " " + strings.ToLower(last.Name)))
	}
	return page, next, nil
}

// Voice returns one voice the caller may use.
func (c *Core) Voice(ctx context.Context, caller *Caller, id uuid.UUID) (*dbgen.Voice, error) {
	voice, err := c.queries.GetVoice(ctx, dbgen.GetVoiceParams{ID: id, WorkspaceID: &caller.Workspace})
	if missing(err) {
		return nil, fail(NotFound, "There is no such voice.")
	}
	return &voice, err
}

// Favourite marks a voice, or removes the mark.
func (c *Core) Favourite(ctx context.Context, caller *Caller, id uuid.UUID, on bool) error {
	if _, err := c.Voice(ctx, caller, id); err != nil {
		return err
	}
	if on {
		return c.queries.AddFavourite(ctx, dbgen.AddFavouriteParams{WorkspaceID: caller.Workspace, VoiceID: id})
	}
	return c.queries.DropFavourite(ctx, dbgen.DropFavouriteParams{WorkspaceID: caller.Workspace, VoiceID: id})
}

// IsFavourite reports whether a voice is marked.
func (c *Core) IsFavourite(ctx context.Context, caller *Caller, id uuid.UUID) (bool, error) {
	return c.queries.IsFavourite(ctx, dbgen.IsFavouriteParams{WorkspaceID: caller.Workspace, VoiceID: id})
}

// Preview opens a short sample of a voice, which costs nothing. For someone's own voice it is the
// latest thing they made with it. The caller must close it.
func (c *Core) Preview(ctx context.Context, caller *Caller, id uuid.UUID) (io.ReadCloser, string, error) {
	voice, err := c.Voice(ctx, caller, id)
	if err != nil {
		return nil, "", err
	}
	if voice.WorkspaceID != nil { // A shared voice plays what this workspace made with it, never what its owner did.
		asset, err := c.queries.LatestVoiceAudio(ctx, dbgen.LatestVoiceAudioParams{WorkspaceID: caller.Workspace, VoiceID: &id})
		if missing(err) {
			return nil, "", silent
		}
		if err != nil {
			return nil, "", err
		}
		body, kept, err := c.openAudio(ctx, caller, asset)
		if err != nil {
			return nil, "", err
		}
		return body, kept.ContentType, nil
	}
	return c.sample(ctx, voice)
}

var silent = fail(NotFound, "There is no sample of this voice yet.")

func (c *Core) sample(ctx context.Context, voice *dbgen.Voice) (io.ReadCloser, string, error) {
	body, kind, err := c.provider.Preview(ctx, *voice.ProviderVoiceID)
	if errors.Is(err, cartesia.ErrNotFound) {
		return nil, "", silent
	}
	if err != nil {
		return nil, "", providerError(err)
	}
	return body, kind, nil
}

// NewVoice is a voice to copy from a recording.
type NewVoice struct {
	Name, Description, Language string
	Look                        string // the colours its owner chose
	Speaker                     string // self or other_with_permission
	SpeakerName                 string
	Agreed                      bool
	Clip                        []byte
	Consent                     []byte // a recording of the speaker agreeing, if there is one
	Address                     *netip.Addr
}

// Clone makes a private copy of a voice. It cannot happen without recorded consent.
func (c *Core) Clone(ctx context.Context, caller *Caller, n NewVoice) (*dbgen.Voice, error) {
	if err := NeedPlan(caller); err != nil {
		return nil, err
	}
	if !n.Agreed {
		return nil, &Error{
			Code: ConsentRequired, Message: "A voice can only be copied if its owner agrees. Send consent=true once they have agreed to the statement.",
			Details: map[string]any{"statement": ConsentStatement},
		}
	}
	clip, err := audio.Inspect(n.Clip)
	if err != nil {
		return nil, fail(UnsupportedAudio, "This recording could not be read. Send a WAV, MP3, FLAC or OGG file.")
	}
	if clip.Duration < shortestClip || clip.Duration > longestClip+time.Second {
		return nil, &Error{
			Code: UnsupportedAudio, Message: fmt.Sprintf("This recording is %.0f seconds long. It must be between 10 and 60 seconds.", clip.Duration.Seconds()),
			Details: map[string]any{"seconds": clip.Duration.Seconds()},
		}
	}
	var consent *audio.Info
	if len(n.Consent) > 0 {
		info, err := audio.Inspect(n.Consent)
		if err != nil {
			return nil, fail(UnsupportedAudio, "The consent recording could not be read. Send a WAV, MP3, FLAC or OGG file.")
		}
		consent = &info
	}

	var voice dbgen.Voice
	err = c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		// The lock makes two clones at once count each other.
		if err := q.LockWorkspace(ctx, caller.Workspace); err != nil {
			return err
		}
		have, err := q.CountOwnVoices(ctx, &caller.Workspace)
		if err != nil {
			return err
		}
		if have >= caller.Plan.MaxVoices {
			return &Error{
				Code: VoiceLimitReached, Message: fmt.Sprintf("Your plan has room for %d voices. Delete one, or upgrade your plan.", caller.Plan.MaxVoices),
				Details: map[string]any{"limit": caller.Plan.MaxVoices},
			}
		}
		voice, err = q.CreateVoice(ctx, dbgen.CreateVoiceParams{WorkspaceID: &caller.Workspace, Name: n.Name, Description: n.Description, Language: n.Language, Look: n.Look})
		return err
	})
	if err != nil {
		return nil, err
	}
	provided := ""
	undo := func(reason error) (*dbgen.Voice, error) {
		ctx, cancel := finishing(ctx)
		defer cancel()
		if provided != "" {
			if err := c.provider.DeleteVoice(ctx, provided); err != nil {
				c.log.Error("a voice was left behind at the provider", "provider_voice", provided, "problem", err.Error())
			}
		}
		if err := c.queries.VoiceFailed(ctx, voice.ID); err != nil {
			c.log.Error("a failed voice was not marked", "voice", voice.ID, "problem", err.Error())
		}
		c.log.Warn("clone failed", "voice", voice.ID, "problem", reason.Error())
		return nil, providerError(reason)
	}

	var consentAsset *uuid.UUID
	if c.store != nil {
		if _, err := c.keep(ctx, caller.Workspace, voice.ID, "voice_sample", n.Clip, clip); err != nil {
			return undo(err)
		}
		if consent != nil {
			if consentAsset, err = c.keep(ctx, caller.Workspace, voice.ID, "consent", n.Consent, *consent); err != nil {
				return undo(err)
			}
		}
	}
	err = c.queries.RecordConsent(ctx, dbgen.RecordConsentParams{
		VoiceID: voice.ID, Speaker: n.Speaker, SpeakerName: n.SpeakerName, StatementVersion: consentVersion,
		StatementText: ConsentStatement, ConsentAssetID: consentAsset, AcceptedVia: caller.Source, AcceptedIp: n.Address,
	})
	if err != nil {
		return undo(err)
	}
	// Our id is the name at the provider, so customers' names stay with us and strays can be traced.
	provided, err = c.provider.Clone(ctx, "vocabbia-"+voice.ID.String(), n.Language, "clip."+clip.Extension, n.Clip)
	if err != nil {
		return undo(err)
	}
	saving, cancel := finishing(ctx)
	defer cancel()
	voice2, err := c.queries.VoiceReady(saving, dbgen.VoiceReadyParams{ID: voice.ID, ProviderVoiceID: &provided})
	if err != nil {
		return undo(err)
	}
	return &voice2, nil
}

func (c *Core) keep(ctx context.Context, workspace, voice uuid.UUID, kind string, data []byte, info audio.Info) (*uuid.UUID, error) {
	key := fmt.Sprintf("%s/%s/%s.%s", kind, workspace, voice, info.Extension)
	if err := c.store.Put(ctx, key, info.ContentType, bytes.NewReader(data), int64(len(data))); err != nil {
		return nil, c.shut(err)
	}
	length := int32(info.Duration.Milliseconds()) //nolint:gosec // Uploads are at most 16 MB.
	asset := dbgen.CreateAssetParams{WorkspaceID: workspace, Kind: kind, StorageKey: key, ContentType: info.ContentType, Bytes: int64(len(data)), DurationMs: &length}
	if kind == "voice_sample" { // Consent is kept for as long as the voice exists.
		until := time.Now().Add(keepSamples)
		asset.DeleteAfter = &until
	}
	id, err := c.queries.CreateAsset(ctx, asset)
	return &id, err
}

// VoiceEdit is what to change about a voice. Nil leaves something as it is.
type VoiceEdit struct{ Name, Description, Look, Gender, Tagline *string }

// EditVoice changes one of the caller's voices.
func (c *Core) EditVoice(ctx context.Context, caller *Caller, id uuid.UUID, e VoiceEdit) (*dbgen.Voice, error) {
	voice, err := c.queries.UpdateVoice(ctx, dbgen.UpdateVoiceParams{
		ID: id, WorkspaceID: &caller.Workspace, Name: e.Name, Description: e.Description, Look: e.Look, Gender: e.Gender, Tagline: e.Tagline,
	})
	if missing(err) {
		return nil, fail(NotFound, "There is no such voice among your own voices.")
	}
	return &voice, err
}

// RemoveVoice asks a worker to delete a voice at the provider.
type RemoveVoice struct {
	ProviderVoice string `json:"provider_voice"`
}

// Kind names the job in the queue.
func (RemoveVoice) Kind() string { return "remove_voice" }

// DeleteVoice hides a voice at once and queues its deletion at the provider, which is retried until
// it works.
func (c *Core) DeleteVoice(ctx context.Context, caller *Caller, id uuid.UUID) error {
	return c.inTx(ctx, func(tx pgx.Tx, q *dbgen.Queries) error {
		provided, err := q.StartDeletingVoice(ctx, dbgen.StartDeletingVoiceParams{ID: id, WorkspaceID: &caller.Workspace})
		if missing(err) {
			return fail(NotFound, "There is no such voice among your own voices.")
		}
		if err != nil {
			return err
		}
		if provided == nil {
			return errors.New("a ready voice has no provider id")
		}
		_, err = c.queue.InsertTx(ctx, tx, RemoveVoice{*provided}, &river.InsertOpts{MaxAttempts: 25})
		return err
	})
}

// FinishDeletingVoice does the provider's half.
func (c *Core) FinishDeletingVoice(ctx context.Context, provided string) error {
	if err := c.provider.DeleteVoice(ctx, provided); err != nil {
		return err
	}
	return c.queries.VoiceDeleted(ctx, provided)
}

// RefreshLibrary copies the provider's public voices into our database, so browsing is instant.
func (c *Core) RefreshLibrary(ctx context.Context) error {
	voices, err := c.provider.Library(ctx)
	if errors.Is(err, cartesia.ErrNotSetUp) {
		c.log.Warn("the voice library was not refreshed", "problem", err.Error())
		return nil
	}
	if err != nil {
		return err
	}
	if len(voices) == 0 { // More likely a mistake than a library that vanished.
		return errors.New("the provider listed no voices")
	}
	return c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		listed := make([]string, 0, len(voices))
		for _, v := range voices {
			language, _, _ := strings.Cut(strings.ReplaceAll(v.Language, "_", "-"), "-")
			accents, err := keptAccents(v.Accents)
			if err != nil {
				return err
			}
			if err := q.SaveLibraryVoice(ctx, dbgen.SaveLibraryVoiceParams{
				ProviderVoiceID: v.ID, Name: v.Name, Tagline: v.Tagline, Description: v.Description, Language: language, Gender: v.Gender,
				Accents: accents, Country: v.Country,
			}); err != nil {
				return err
			}
			listed = append(listed, v.ID)
		}
		retired, err := q.RetireLibraryVoices(ctx, listed)
		c.log.Info("voice library refreshed", "voices", len(voices), "retired", retired)
		return err
	})
}
