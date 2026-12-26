package api

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// Ids are prefixed, so a voice can never be passed where a job belongs without anyone noticing.
func publicID(kind string, id uuid.UUID) string { return kind + "_" + id.String() }

func parseID(kind, id string) (uuid.UUID, error) {
	rest, found := strings.CutPrefix(id, kind+"_")
	parsed, err := uuid.Parse(rest)
	if !found || err != nil {
		return uuid.Nil, &core.Error{Code: core.NotFound, Message: "This id is not valid here. It should start with " + kind + "_"}
	}
	return parsed, nil
}

// Voice is a voice as customers see it. The provider's own id is never shown.
type Voice struct {
	ID          string        `json:"id" example:"voice_0198c5b2-7f0e-7c11-9f4b-3a1f0a6b2c3d"`
	Name        string        `json:"name"`
	Tagline     string        `json:"tagline,omitempty" example:"Friendly guide"`
	Description string        `json:"description"`
	Language    string        `json:"language" example:"hi"`
	Gender      string        `json:"gender,omitempty"`
	Owner       string        `json:"owner" enum:"library,mine,shared" doc:"Shared is someone else's own voice, added from a link."`
	Country     string        `json:"country,omitempty" example:"IN"`
	Accents     []core.Accent `json:"accents" nullable:"false" doc:"How it can speak. A native accent is how the voice sounds by itself."`
	Favourite   bool          `json:"favourite"`
	Look        string        `json:"look,omitempty" doc:"The colours the owner chose in the studio."`
	CreatedAt   time.Time     `json:"created_at"`
}

func showVoice(v *dbgen.Voice, favourite bool, viewer uuid.UUID) Voice {
	owner := "library"
	if v.WorkspaceID != nil {
		if owner = "shared"; *v.WorkspaceID == viewer {
			owner = "mine"
		}
	}
	accents := []core.Accent{}
	_ = json.Unmarshal(v.Accents, &accents)
	return Voice{
		publicID("voice", v.ID), v.Name, v.Tagline, v.Description, v.Language, v.Gender, owner, v.Country, accents, favourite, v.Look, v.CreatedAt,
	}
}

// Job is one piece of work.
type Job struct {
	ID          string         `json:"id" example:"job_0198c5b2-7f0e-7c11-9f4b-3a1f0a6b2c3d"`
	Kind        string         `json:"kind"`
	Source      string         `json:"source" enum:"web,telegram,api" doc:"Where it was made."`
	Status      string         `json:"status" enum:"queued,running,succeeded,failed,cancelled"`
	Title       string         `json:"title" doc:"The first words of the text."`
	Text        string         `json:"text,omitempty" doc:"What was said, or what was heard. Left out of lists."`
	VoiceID     string         `json:"voice_id,omitempty"`
	Progress    *core.Progress `json:"progress,omitempty"`
	CreditsUsed *int64         `json:"credits_used,omitempty"`
	HasAudio    bool           `json:"has_audio"`
	HasCaptions bool           `json:"has_captions"`
	Error       string         `json:"error,omitempty" doc:"An error code, when the job failed."`
	CreatedAt   time.Time      `json:"created_at"`
	FinishedAt  *time.Time     `json:"finished_at,omitempty"`
}

func showJob(j *dbgen.Job, whole bool) Job {
	job := Job{
		ID: publicID("job", j.ID), Kind: j.Kind, Source: j.Source, Status: j.Status, Title: j.Title, CreditsUsed: j.CreditsUsed,
		HasAudio: j.OutputAssetID != nil, CreatedAt: j.CreatedAt, FinishedAt: j.FinishedAt,
	}
	if j.VoiceID != nil {
		job.VoiceID = publicID("voice", *j.VoiceID)
	}
	if j.ErrorCode != nil {
		job.Error = *j.ErrorCode
	}
	if whole {
		var said core.Speech
		if json.Unmarshal(j.Input, &said) == nil {
			job.Text = said.Text
		}
		var heard core.Transcript
		if j.Kind == "transcription" && json.Unmarshal(j.Result, &heard) == nil {
			job.Text = heard.Text
			job.HasCaptions = len(heard.Words) > 0
		}
	}
	if len(j.Result) > 0 {
		var progress core.Progress
		if json.Unmarshal(j.Result, &progress) == nil && progress.Total > 0 {
			job.Progress = &progress
		}
	}
	return job
}

type body[T any] struct {
	Body T
}

func answer[T any](value T) *body[T] { return &body[T]{value} }

type list[T any] struct {
	Items      []T    `json:"items" nullable:"false"`
	NextCursor string `json:"next_cursor,omitempty" doc:"Pass this as cursor to get the next page."`
}

func each[From, To any](from []From, show func(*From) To) []To {
	to := make([]To, len(from))
	for i := range from {
		to[i] = show(&from[i])
	}
	return to
}
