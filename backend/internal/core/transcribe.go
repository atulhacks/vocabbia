package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/audio"
	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// LongestRecording is the most we turn into text in one go.
const LongestRecording = 15 * time.Minute

// Transcript is what was heard in a recording.
type Transcript struct {
	Text  string           `json:"text"`
	Words []cartesia.Heard `json:"words,omitempty"`
}

// Transcribe turns a recording into text. It costs one credit for each second that has begun. The
// recording itself is not kept.
func (c *Core) Transcribe(ctx context.Context, caller *Caller, recording []byte, language string) (*dbgen.Job, error) {
	if err := NeedPlan(caller); err != nil {
		return nil, err
	}
	info, err := audio.Inspect(recording)
	if err != nil {
		return nil, fail(UnsupportedAudio, "This recording could not be read. Send a WAV, MP3, FLAC or OGG file.")
	}
	if info.Duration > LongestRecording {
		return nil, &Error{
			Code: UnsupportedAudio, Message: fmt.Sprintf("This recording is %.0f minutes long. The longest we can write down at once is %.0f.", info.Duration.Minutes(), LongestRecording.Minutes()),
			Details: map[string]any{"seconds": info.Duration.Seconds()},
		}
	}
	cost := int64(math.Ceil(info.Duration.Seconds()))
	id, _, err := c.open(ctx, caller, work{
		kind: "transcription", cost: cost, input: map[string]any{"language": language, "seconds": info.Duration.Seconds()},
	}, "running", "", 15*time.Minute, nil)
	if err != nil {
		return nil, err
	}
	text, words, err := c.provider.Transcribe(ctx, "recording."+info.Extension, language, recording)
	if errors.Is(err, cartesia.ErrRejected) {
		err = cartesia.ErrAudio
	}
	if err != nil {
		return nil, c.giveBack(ctx, id, err)
	}
	return c.keepTranscript(ctx, caller, id, cost, Transcript{strings.TrimSpace(text), words})
}

func (c *Core) keepTranscript(ctx context.Context, caller *Caller, id uuid.UUID, cost int64, heard Transcript) (*dbgen.Job, error) {
	result, err := json.Marshal(heard)
	if err != nil {
		return nil, err
	}
	saving, cancel := finishing(ctx) // It was paid for, so it is saved even if they have gone.
	defer cancel()
	if err := c.queries.SetTranscript(saving, dbgen.SetTranscriptParams{ID: id, Title: title(heard.Text), Result: result}); err != nil {
		return nil, err
	}
	if err := c.settle(saving, id, cost, nil); err != nil {
		return nil, err
	}
	return c.Job(saving, caller, id)
}
