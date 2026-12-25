package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// WordInput is how to say something.
type WordInput struct {
	Text string `json:"text" minLength:"1" maxLength:"60" example:"Nguyen"`
	Say  string `json:"say" minLength:"1" maxLength:"120" example:"win" doc:"The way it sounds, or its sounds in the phonetic alphabet, such as <<ˈ|b|aɪ|u>>."`
}

func registerWords(v1 huma.API, rules *core.Core) {
	show := func(ctx context.Context, words []core.Word, err error) (*body[list[core.Word]], error) {
		if err != nil {
			return nil, explain(ctx, err)
		}
		if words == nil {
			words = []core.Word{}
		}
		return answer(list[core.Word]{Items: words}), nil
	}
	huma.Register(v1, huma.Operation{
		OperationID: "list-words", Method: http.MethodGet, Path: "/words", Tags: []string{"Pronunciation"}, Summary: "List your pronunciations", Metadata: needs(core.VoicesRead),
	}, func(ctx context.Context, _ *struct{}) (*body[list[core.Word]], error) {
		words, err := rules.Words(ctx, caller(ctx))
		return show(ctx, words, err)
	})
	huma.Register(v1, huma.Operation{
		OperationID: "save-words", Method: http.MethodPut, Path: "/words", Tags: []string{"Pronunciation"}, Summary: "Teach pronunciations",
		Description: "Adds words, or changes ones you already have. They are used in all your speech from then on. Up to 200, and free.", Metadata: needs(core.VoicesWrite),
	}, func(ctx context.Context, in *struct {
		Body struct {
			Words []WordInput `json:"words" minItems:"1" maxItems:"200" nullable:"false"`
		}
	}) (*body[list[core.Word]], error) {
		words, err := rules.SaveWords(ctx, caller(ctx), each(in.Body.Words, func(w *WordInput) core.Word { return core.Word(*w) }))
		return show(ctx, words, err)
	})
	huma.Register(v1, huma.Operation{
		OperationID: "remove-word", Method: http.MethodDelete, Path: "/words", Tags: []string{"Pronunciation"}, Summary: "Forget a pronunciation", DefaultStatus: http.StatusOK, Metadata: needs(core.VoicesWrite),
	}, func(ctx context.Context, in *struct {
		Text string `query:"text" required:"true"`
	}) (*body[list[core.Word]], error) {
		words, err := rules.RemoveWord(ctx, caller(ctx), in.Text)
		return show(ctx, words, err)
	})

	huma.Register(v1, huma.Operation{
		OperationID: "job-captions", Method: http.MethodGet, Path: "/jobs/{id}/captions", Tags: []string{"Transcription"}, Summary: "Get subtitles for a transcription", Metadata: needs(core.SpeechWrite),
		Responses: map[string]*huma.Response{"200": {Description: "The subtitles, as a text file.", Content: map[string]*huma.MediaType{"text/plain": {Schema: &huma.Schema{Type: "string"}}}}},
	}, func(ctx context.Context, in *struct {
		IDInput
		Format string `query:"format" enum:"srt,vtt" default:"srt"`
	}) (*huma.StreamResponse, error) {
		id, err := parseID("job", in.ID)
		if err != nil {
			return nil, explain(ctx, err)
		}
		text, err := rules.Captions(ctx, caller(ctx), id, in.Format)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			hc.SetHeader("Content-Type", map[string]string{"srt": "application/x-subrip", "vtt": "text/vtt"}[in.Format]+"; charset=utf-8")
			hc.SetHeader("Content-Disposition", `attachment; filename="subtitles.`+in.Format+`"`)
			_, _ = hc.BodyWriter().Write([]byte(text))
		}}, nil
	})
}

// Share is a link to a voice.
type Share struct {
	Code   string `json:"code,omitempty" doc:"Left out while the voice is not shared."`
	People int32  `json:"people" doc:"How many added it."`
}

// AccentOption is an accent that your own voice can learn.
type AccentOption struct {
	ID       string `json:"id" example:"british"`
	Name     string `json:"name" example:"British English"`
	Language string `json:"language"`
	Locale   string `json:"locale" example:"en-GB"`
}

func registerSharing(v1 huma.API, rules *core.Core) {
	huma.Register(v1, huma.Operation{
		OperationID: "list-accents", Method: http.MethodGet, Path: "/accents", Tags: []string{"Voices"}, Summary: "List accents your own voices can learn", Metadata: needs(core.VoicesRead),
	}, func(ctx context.Context, _ *struct{}) (*body[list[AccentOption]], error) {
		found, err := rules.AccentOptions(ctx)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(list[AccentOption]{Items: each(found, func(a *cartesia.AccentOption) AccentOption { return AccentOption(*a) })}), nil
	})
	huma.Register(v1, huma.Operation{
		OperationID: "teach-accent", Method: http.MethodPut, Path: "/voices/{id}/accents/{accent}", Tags: []string{"Voices"}, Summary: "Teach your own voice an accent",
		Description: "The same voice then also sounds native in that accent. Up to ten each.", Metadata: needs(core.VoicesWrite),
	}, func(ctx context.Context, in *struct {
		IDInput
		Accent string `path:"accent" maxLength:"60"`
	}) (*body[Voice], error) {
		return oneVoice(ctx, in.ID, func(id uuid.UUID) (*dbgen.Voice, error) { return rules.TeachAccent(ctx, caller(ctx), id, in.Accent) }, rules)
	})

	share := func(s *core.Share) *body[Share] { return answer(Share{s.Code, s.Guests}) }
	huma.Register(v1, huma.Operation{
		OperationID: "get-share", Method: http.MethodGet, Path: "/voices/{id}/share", Tags: []string{"Sharing"}, Summary: "See whether your voice is shared", Metadata: needs(core.VoicesRead),
	}, func(ctx context.Context, in *IDInput) (*body[Share], error) {
		id, err := parseID("voice", in.ID)
		if err != nil {
			return nil, explain(ctx, err)
		}
		s, err := rules.Shared(ctx, caller(ctx), id)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return share(s), nil
	})
	huma.Register(v1, huma.Operation{
		OperationID: "share-voice", Method: http.MethodPut, Path: "/voices/{id}/share", Tags: []string{"Sharing"}, Summary: "Share your own voice",
		Description: "Makes a code. Anyone with a plan who has it can speak with the voice, but can't change it.", Metadata: needs(core.VoicesWrite),
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			Agreed bool `json:"agreed" doc:"True once the speaker said yes to other people using their voice."`
		}
	}) (*body[Share], error) {
		id, err := parseID("voice", in.ID)
		if err != nil {
			return nil, explain(ctx, err)
		}
		s, err := rules.ShareVoice(ctx, caller(ctx), id, in.Body.Agreed)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return share(s), nil
	})
	huma.Register(v1, huma.Operation{
		OperationID: "stop-sharing", Method: http.MethodDelete, Path: "/voices/{id}/share", Tags: []string{"Sharing"}, Summary: "Stop sharing",
		Description: "Your own voice is taken back from everyone. A voice someone shared with you leaves your list.", Metadata: needs(core.VoicesWrite),
	}, func(ctx context.Context, in *IDInput) (*struct{}, error) {
		id, err := parseID("voice", in.ID)
		if err != nil {
			return nil, explain(ctx, err)
		}
		voice, err := rules.Voice(ctx, caller(ctx), id)
		if err == nil {
			if voice.WorkspaceID != nil && *voice.WorkspaceID == caller(ctx).Workspace {
				err = rules.StopSharing(ctx, caller(ctx), id)
			} else {
				err = rules.LeaveShare(ctx, caller(ctx), id)
			}
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})

	type offer struct {
		Name     string `json:"name"`
		Language string `json:"language"`
		By       string `json:"by" doc:"Who shares it."`
	}
	huma.Register(v1, huma.Operation{
		OperationID: "see-shared-voice", Method: http.MethodGet, Path: "/shared-voices/{code}", Tags: []string{"Sharing"}, Summary: "See what a code leads to", Metadata: needs(core.VoicesRead),
	}, func(ctx context.Context, in *struct {
		Code string `path:"code" maxLength:"40"`
	}) (*body[offer], error) {
		found, err := rules.FindShare(ctx, in.Code)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(offer{found.Voice.Name, found.Voice.Language, found.Owner}), nil
	})
	huma.Register(v1, huma.Operation{
		OperationID: "add-shared-voice", Method: http.MethodPost, Path: "/shared-voices/{code}", Tags: []string{"Sharing"}, Summary: "Add a shared voice to yours", Metadata: needs(core.VoicesRead),
	}, func(ctx context.Context, in *struct {
		Code string `path:"code" maxLength:"40"`
	}) (*body[Voice], error) {
		voice, err := rules.AcceptShare(ctx, caller(ctx), in.Code)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(showVoice(voice, false, caller(ctx).Workspace)), nil
	})
}
