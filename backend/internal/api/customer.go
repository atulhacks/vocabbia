package api

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// Speech is what to say and how.
type Speech struct {
	VoiceID   string   `json:"voice_id" example:"voice_0198c5b2-7f0e-7c11-9f4b-3a1f0a6b2c3d"`
	Text      string   `json:"text" minLength:"1" doc:"One credit per character."`
	Language  string   `json:"language,omitempty" doc:"Two letters, such as hi, or with a country, such as en-GB. Left out or auto, it is worked out from the text."`
	Format    string   `json:"format,omitempty" enum:"mp3,wav" default:"mp3"`
	Speed     *float64 `json:"speed,omitempty" minimum:"0.6" maximum:"1.5" doc:"1 is normal."`
	Volume    *float64 `json:"volume,omitempty" minimum:"0.5" maximum:"2" doc:"1 is normal."`
	Emotion   string   `json:"emotion,omitempty" enum:"neutral,happy,excited,enthusiastic,elated,euphoric,triumphant,amazed,surprised,flirtatious,curious,content,peaceful,serene,calm,grateful,affectionate,trust,sympathetic,anticipation,mysterious,angry,mad,outraged,frustrated,agitated,threatened,disgusted,contempt,envious,sarcastic,ironic,sad,dejected,melancholic,disappointed,hurt,guilty,bored,tired,rejected,nostalgic,wistful,apologetic,hesitant,insecure,confused,resigned,anxious,panicked,alarmed,scared,proud,confident,distant,skeptical,contemplative,determined" doc:"English only."`
	Model     string   `json:"model,omitempty" enum:"3.6,3.5,3" default:"3.6" doc:"3.6 is the newest and knows the most languages."`
	Normalize *bool    `json:"normalize,omitempty" doc:"True unless you say otherwise: numbers, dates and symbols are said as words."`
	Words     *bool    `json:"use_words,omitempty" doc:"True unless you say otherwise: your own pronunciations are used."`
}

type speechInput struct {
	IdempotencyKey string `header:"Idempotency-Key" maxLength:"200" doc:"Send the same key again to get the same result without paying twice."`
	Body           Speech
}

func (s *speechInput) read() (core.Speech, error) {
	voice, err := parseID("voice", s.Body.VoiceID)
	if err != nil {
		return core.Speech{}, err
	}
	base, country, _ := strings.Cut(s.Body.Language, "-")
	if base != "" && base != "auto" && (!slices.Contains(core.Languages, base) || len(country) > 4) {
		return core.Speech{}, &core.Error{Code: core.InvalidRequest, Message: "This language is not supported.", Details: map[string]any{"supported": core.Languages}}
	}
	speech := core.Speech{Voice: voice, Text: s.Body.Text, Language: s.Body.Language, Format: "mp3", Speed: 1, Volume: 1, Emotion: s.Body.Emotion, Model: s.Body.Model}
	speech.Plain = s.Body.Normalize != nil && !*s.Body.Normalize
	speech.AsIs = s.Body.Words != nil && !*s.Body.Words
	if s.Body.Format != "" {
		speech.Format = s.Body.Format
	}
	if s.Body.Speed != nil {
		speech.Speed = *s.Body.Speed
	}
	if s.Body.Volume != nil {
		speech.Volume = *s.Body.Volume
	}
	return speech, nil
}

// Me is the workspace behind a request.
type Me struct {
	WorkspaceID string `json:"workspace_id"`
	Plan        *Plan  `json:"plan" doc:"Null without an active plan."`
	Credits     struct {
		Available int64 `json:"available"`
		Held      int64 `json:"held" doc:"Set aside for work in progress."`
	} `json:"credits"`
	Since  time.Time `json:"since" doc:"When this workspace began."`
	Totals struct {
		Clips      int64 `json:"clips"`
		Characters int64 `json:"characters"`
		Seconds    int64 `json:"transcribed_seconds"`
		Voices     int32 `json:"voices" doc:"Your own, right now."`
	} `json:"totals"`
}

// Plan is what someone pays for.
type Plan struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	MonthlyCredits    int64     `json:"monthly_credits"`
	MaxVoices         int32     `json:"max_voices"`
	MaxCharacters     int32     `json:"max_characters_per_job"`
	AtOnce            int32     `json:"requests_at_once"`
	RequestsPerMinute int32     `json:"requests_per_minute"`
	API               bool      `json:"api"`
	RenewsAt          time.Time `json:"period_ends_at"`
}

func showPlan(p *dbgen.GetActivePlanRow) *Plan {
	if p == nil {
		return nil
	}
	return &Plan{p.ID, p.Name, p.MonthlyCredits, p.MaxVoices, p.MaxCharsPerRequest, p.MaxConcurrency, p.RequestsPerMinute, p.Api, p.PeriodEnd}
}

// UsageDay is one day's work.
type UsageDay struct {
	Day     string `json:"day" format:"date"`
	Jobs    int64  `json:"jobs"`
	Credits int64  `json:"credits"`
}

type cloneForm struct {
	Audio        huma.FormFile `form:"audio" required:"true" doc:"10 to 60 seconds of one person talking. WAV, MP3, FLAC or OGG, up to 16 MB."`
	ConsentAudio huma.FormFile `form:"consent_audio" required:"false" doc:"The speaker saying that they agree, if you have it."`
	Name         string        `form:"name" required:"true" minLength:"1" maxLength:"60"`
	Description  string        `form:"description" required:"false" maxLength:"300"`
	Language     string        `form:"language" required:"true" doc:"Two letters, such as hi."`
	Speaker      string        `form:"speaker" required:"true" enum:"self,other_with_permission"`
	SpeakerName  string        `form:"speaker_name" required:"true" minLength:"1" maxLength:"120"`
	Look         string        `form:"look" required:"false" maxLength:"20" pattern:"^[a-z0-9-]*$" doc:"The name of the colours to draw it in."`
	Consent      bool          `form:"consent" required:"false" doc:"True once the speaker has agreed to the consent statement."`
}

type transcribeForm struct {
	Audio    huma.FormFile `form:"audio" required:"true" doc:"WAV, MP3, FLAC or OGG, up to 16 MB and 15 minutes."`
	Language string        `form:"language" required:"true" doc:"The language being spoken, in two letters, such as hi."`
}

// IDInput is exported because the framework skips embedded fields that are not.
type IDInput struct {
	ID string `path:"id"`
}

func registerCustomer(api huma.API, rules *core.Core, secrets Secrets) {
	v1 := huma.NewGroup(api, "/v1")
	v1.UseMiddleware(asCustomer(rules, secrets))
	v1.UseSimpleModifier(func(op *huma.Operation) { op.Security = []map[string][]string{{"ApiKey": {}}} })

	audio := map[string]*huma.Response{"200": {
		Description: "The audio, sent as it is made. If the connection breaks, the speech failed.",
		Content:     map[string]*huma.MediaType{"audio/mpeg": {Schema: &huma.Schema{Type: "string", Format: "binary"}}, "audio/wav": {Schema: &huma.Schema{Type: "string", Format: "binary"}}},
	}}

	huma.Register(v1, huma.Operation{
		OperationID: "speak", Method: http.MethodPost, Path: "/speech", Tags: []string{"Speech"},
		Summary: "Say something", Description: "Up to 5,000 characters. The audio starts to arrive while the rest is still being made.",
		Metadata: needs(core.SpeechWrite), Responses: audio,
	}, func(ctx context.Context, in *speechInput) (*huma.StreamResponse, error) {
		speech, err := in.read()
		if err != nil {
			return nil, explain(ctx, err)
		}
		made, err := rules.Speak(ctx, caller(ctx), speech, in.IdempotencyKey)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			hc.SetHeader("Content-Type", core.ContentType(made.Format))
			hc.SetHeader("X-Job-Id", publicID("job", made.Job))
			hc.SetHeader("X-Credits-Used", strconv.FormatInt(made.Credits, 10))
			hc.SetHeader("X-Credits-Remaining", strconv.FormatInt(made.Remaining, 10))
			if made.Replayed {
				hc.SetHeader("Idempotent-Replayed", "true")
			}
			_, w := humago.Unwrap(hc)
			if err := made.Send(ctx, &flusher{w, http.NewResponseController(w)}); err != nil {
				panic(http.ErrAbortHandler) // Break the connection, so half a file never looks whole.
			}
		}}, nil
	})

	huma.Register(v1, huma.Operation{
		OperationID: "speak-long", Method: http.MethodPost, Path: "/speech/jobs", Tags: []string{"Speech"}, DefaultStatus: http.StatusAccepted,
		Summary: "Say something long", Description: "For scripts up to your plan's limit. Returns a job at once; ask for the job to see when its audio is ready.",
		Metadata: needs(core.SpeechWrite),
	}, func(ctx context.Context, in *speechInput) (*body[Job], error) {
		speech, err := in.read()
		if err != nil {
			return nil, explain(ctx, err)
		}
		job, err := rules.Queue(ctx, caller(ctx), speech, in.IdempotencyKey)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(showJob(job, true)), nil
	})

	huma.Register(v1, huma.Operation{
		OperationID: "list-jobs", Method: http.MethodGet, Path: "/jobs", Tags: []string{"Jobs"}, Summary: "List your work, newest first", Metadata: needs(core.SpeechWrite),
	}, func(ctx context.Context, in *struct {
		Cursor string `query:"cursor"`
		Limit  int32  `query:"limit" minimum:"1" maximum:"100" default:"20"`
		Search string `query:"search" maxLength:"100" doc:"Words that were said or heard."`
		Kind   string `query:"kind" enum:"speech,transcription"`
		Source string `query:"source" enum:"web,telegram,api" doc:"Where it was made."`
	}) (*body[list[Job]], error) {
		var before *uuid.UUID
		if in.Cursor != "" {
			id, err := parseID("job", in.Cursor)
			if err != nil {
				return nil, explain(ctx, err)
			}
			before = &id
		}
		jobs, err := rules.Jobs(ctx, caller(ctx), core.JobFilter{Before: before, Limit: in.Limit, Search: in.Search, Kind: in.Kind, Source: in.Source})
		if err != nil {
			return nil, explain(ctx, err)
		}
		page := list[Job]{Items: each(jobs, func(j *dbgen.Job) Job { return showJob(j, false) })}
		if len(jobs) == int(in.Limit) {
			page.NextCursor = page.Items[len(jobs)-1].ID
		}
		return answer(page), nil
	})

	huma.Register(v1, huma.Operation{
		OperationID: "get-job", Method: http.MethodGet, Path: "/jobs/{id}", Tags: []string{"Jobs"}, Summary: "See one job", Metadata: needs(core.SpeechWrite),
	}, func(ctx context.Context, in *IDInput) (*body[Job], error) {
		return oneJob(ctx, in.ID, rules.Job)
	})
	huma.Register(v1, huma.Operation{
		OperationID: "cancel-job", Method: http.MethodPost, Path: "/jobs/{id}/cancel", Tags: []string{"Jobs"}, Summary: "Cancel a job that has not started", Metadata: needs(core.SpeechWrite),
	}, func(ctx context.Context, in *IDInput) (*body[Job], error) {
		return oneJob(ctx, in.ID, rules.Cancel)
	})

	huma.Register(v1, huma.Operation{
		OperationID: "remove-job", Method: http.MethodDelete, Path: "/jobs/{id}", Tags: []string{"Jobs"}, Summary: "Remove a finished job",
		Description: "Its text and audio are wiped a day later. Until then it can be restored.", Metadata: needs(core.SpeechWrite),
	}, func(ctx context.Context, in *IDInput) (*struct{}, error) {
		id, err := parseID("job", in.ID)
		if err == nil {
			err = rules.RemoveJob(ctx, caller(ctx), id)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})
	huma.Register(v1, huma.Operation{
		OperationID: "restore-job", Method: http.MethodPost, Path: "/jobs/{id}/restore", Tags: []string{"Jobs"}, Summary: "Bring back a removed job", Metadata: needs(core.SpeechWrite),
	}, func(ctx context.Context, in *IDInput) (*body[Job], error) {
		return oneJob(ctx, in.ID, rules.RestoreJob)
	})

	huma.Register(v1, huma.Operation{
		OperationID: "transcribe", Method: http.MethodPost, Path: "/transcriptions", Tags: []string{"Transcription"}, DefaultStatus: http.StatusCreated,
		Summary: "Turn a recording into text", Description: "Up to 15 minutes and 16 MB. Costs one credit a second. The recording is not kept.",
		Metadata: needs(core.SpeechWrite), MaxBodyBytes: cartesia.MaxClip + 1<<20, BodyReadTimeout: 5 * time.Minute,
	}, func(ctx context.Context, in *struct {
		RawBody huma.MultipartFormFiles[transcribeForm]
	}) (*body[Job], error) {
		form := in.RawBody.Data()
		if !slices.Contains(core.Heard, form.Language) {
			return nil, refuse(ctx, core.InvalidRequest, "This language is not supported.", map[string]any{"supported": core.Heard})
		}
		recording, err := readFile(form.Audio)
		if err != nil {
			return nil, explain(ctx, err)
		}
		job, err := rules.Transcribe(ctx, caller(ctx), recording, form.Language)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(showJob(job, true)), nil
	})

	huma.Register(v1, huma.Operation{
		OperationID: "get-job-audio", Method: http.MethodGet, Path: "/jobs/{id}/audio", Tags: []string{"Jobs"},
		Summary: "Download the audio of a job", Description: "Kept for 90 days. Supports Range, so players can jump ahead.",
		Metadata: needs(core.SpeechWrite), Responses: audio,
	}, func(ctx context.Context, in *IDInput) (*huma.StreamResponse, error) {
		id, err := parseID("job", in.ID)
		if err != nil {
			return nil, explain(ctx, err)
		}
		file, asset, err := rules.JobAudio(ctx, caller(ctx), id)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			defer func() { _ = file.Close() }()
			r, w := humago.Unwrap(hc)
			w.Header().Set("Content-Type", asset.ContentType)
			w.Header().Set("Cache-Control", "private, max-age=3600")
			http.ServeContent(w, r, "", asset.CreatedAt, file)
		}}, nil
	})

	registerVoices(v1, rules)
	registerWords(v1, rules)
	registerSharing(v1, rules)

	huma.Register(v1, huma.Operation{
		OperationID: "me", Method: http.MethodGet, Path: "/me", Tags: []string{"Account"}, Summary: "See your plan and credits", Metadata: open(core.UsageRead),
	}, func(ctx context.Context, _ *struct{}) (*body[Me], error) {
		who := caller(ctx)
		me := Me{WorkspaceID: publicID("ws", who.Workspace)}
		var err error
		if me.Credits.Available, me.Credits.Held, err = rules.Balance(ctx, who); err != nil {
			return nil, explain(ctx, err)
		}
		if me.Plan = showPlan(who.Plan); me.Plan == nil {
			me.Credits.Available = 0 // Credits only work together with a plan.
		}
		made, err := rules.Totals(ctx, who)
		if err != nil {
			return nil, explain(ctx, err)
		}
		me.Since = made.CreatedAt
		me.Totals.Clips, me.Totals.Characters, me.Totals.Seconds, me.Totals.Voices = made.Clips, made.Characters, made.Seconds, made.Voices
		return answer(me), nil
	})

	huma.Register(v1, huma.Operation{
		OperationID: "usage", Method: http.MethodGet, Path: "/usage", Tags: []string{"Account"}, Summary: "See what you used each day", Metadata: needs(core.UsageRead),
	}, func(ctx context.Context, in *struct {
		Days   int32  `query:"days" minimum:"1" maximum:"90" default:"30"`
		Source string `query:"source" enum:"web,telegram,api" doc:"Where it was made. Left out, everything counts."`
	}) (*body[list[UsageDay]], error) {
		days, err := rules.Usage(ctx, caller(ctx), in.Days, in.Source)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(list[UsageDay]{Items: each(days, func(d *dbgen.ListUsageRow) UsageDay {
			return UsageDay{d.Day.UTC().Format(time.DateOnly), d.Jobs, d.Credits}
		})}), nil
	})
}

func oneJob(ctx context.Context, public string, do func(context.Context, *core.Caller, uuid.UUID) (*dbgen.Job, error)) (*body[Job], error) {
	id, err := parseID("job", public)
	if err != nil {
		return nil, explain(ctx, err)
	}
	job, err := do(ctx, caller(ctx), id)
	if err != nil {
		return nil, explain(ctx, err)
	}
	return answer(showJob(job, true)), nil
}

func registerVoices(v1 huma.API, rules *core.Core) {
	huma.Register(v1, huma.Operation{
		OperationID: "list-voices", Method: http.MethodGet, Path: "/voices", Tags: []string{"Voices"}, Summary: "Find a voice", Metadata: needs(core.VoicesRead),
	}, func(ctx context.Context, in *struct {
		Search     string `query:"search" maxLength:"100"`
		Language   string `query:"language" maxLength:"5" example:"hi"`
		Gender     string `query:"gender" enum:"masculine,feminine,gender_neutral"`
		Owner      string `query:"owner" enum:"library,mine,shared" doc:"Left out, all are listed."`
		Country    string `query:"country" maxLength:"2" example:"IN" doc:"Where the voice is from."`
		Accent     string `query:"accent" maxLength:"12" example:"en-GB" doc:"Only voices that can speak like this."`
		Favourites bool   `query:"favourites" doc:"Only the voices you marked."`
		Cursor     string `query:"cursor" maxLength:"600"`
		Limit      int32  `query:"limit" minimum:"1" maximum:"100" default:"20"`
	}) (*body[list[Voice]], error) {
		voices, next, err := rules.Voices(ctx, caller(ctx), core.VoiceFilter{
			Owner: in.Owner, Language: in.Language, Gender: in.Gender, Search: in.Search, Favourites: in.Favourites, Country: strings.ToUpper(in.Country), Accent: in.Accent, Cursor: in.Cursor, Size: in.Limit,
		})
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(list[Voice]{each(voices, func(v *dbgen.ListVoicesRow) Voice { return showVoice(&v.Voice, v.Favourite, caller(ctx).Workspace) }), next}), nil
	})

	huma.Register(v1, huma.Operation{
		OperationID: "get-voice", Method: http.MethodGet, Path: "/voices/{id}", Tags: []string{"Voices"}, Summary: "See one voice", Metadata: needs(core.VoicesRead),
	}, func(ctx context.Context, in *IDInput) (*body[Voice], error) {
		return oneVoice(ctx, in.ID, func(id uuid.UUID) (*dbgen.Voice, error) { return rules.Voice(ctx, caller(ctx), id) }, rules)
	})

	huma.Register(v1, huma.Operation{
		OperationID: "voice-sample", Method: http.MethodGet, Path: "/voices/{id}/sample", Tags: []string{"Voices"}, Summary: "Hear a sample of a voice",
		Description: "Free. For your own voice it is the latest thing you made with it.", Metadata: needs(core.VoicesRead), Responses: map[string]*huma.Response{"200": {
			Description: "A short sample.", Content: map[string]*huma.MediaType{"audio/*": {Schema: &huma.Schema{Type: "string", Format: "binary"}}},
		}},
	}, func(ctx context.Context, in *IDInput) (*huma.StreamResponse, error) {
		id, err := parseID("voice", in.ID)
		if err != nil {
			return nil, explain(ctx, err)
		}
		sample, kind, err := rules.Preview(ctx, caller(ctx), id)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			defer func() { _ = sample.Close() }()
			hc.SetHeader("Content-Type", kind)
			hc.SetHeader("Cache-Control", "private, max-age=3600")
			if _, err := io.Copy(hc.BodyWriter(), sample); err != nil {
				panic(http.ErrAbortHandler)
			}
		}}, nil
	})

	for method, on := range map[string]bool{http.MethodPut: true, http.MethodDelete: false} {
		summary := map[bool]string{true: "Mark a voice as a favourite", false: "Remove the mark"}[on]
		huma.Register(v1, huma.Operation{
			OperationID: strings.ToLower(method) + "-favourite", Method: method, Path: "/voices/{id}/favourite", Tags: []string{"Voices"}, Summary: summary, Metadata: needs(core.VoicesWrite),
		}, func(ctx context.Context, in *IDInput) (*struct{}, error) {
			id, err := parseID("voice", in.ID)
			if err == nil {
				err = rules.Favourite(ctx, caller(ctx), id, on)
			}
			if err != nil {
				return nil, explain(ctx, err)
			}
			return nil, nil
		})
	}

	huma.Register(v1, huma.Operation{
		OperationID: "clone-voice", Method: http.MethodPost, Path: "/voices/clone", Tags: []string{"Voices"}, DefaultStatus: http.StatusCreated,
		Summary: "Copy a voice", Description: "The speaker must agree to this statement first: “" + core.ConsentStatement + "”",
		Metadata: needs(core.VoicesWrite), MaxBodyBytes: 2*cartesia.MaxClip + 1<<20, BodyReadTimeout: 2 * time.Minute,
	}, func(ctx context.Context, in *struct {
		RawBody huma.MultipartFormFiles[cloneForm]
		Address
	}) (*body[Voice], error) {
		form := in.RawBody.Data()
		if !slices.Contains(core.Languages, form.Language) {
			return nil, refuse(ctx, core.InvalidRequest, "This language is not supported.", map[string]any{"supported": core.Languages})
		}
		clip, err := readFile(form.Audio)
		if err != nil {
			return nil, explain(ctx, err)
		}
		consent, err := readFile(form.ConsentAudio)
		if err != nil {
			return nil, explain(ctx, err)
		}
		voice, err := rules.Clone(ctx, caller(ctx), core.NewVoice{
			Name: form.Name, Description: form.Description, Language: form.Language, Speaker: form.Speaker, SpeakerName: form.SpeakerName, Look: form.Look,
			Agreed: form.Consent, Clip: clip, Consent: consent, Address: in.ip,
		})
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(showVoice(voice, false, caller(ctx).Workspace)), nil
	})

	huma.Register(v1, huma.Operation{
		OperationID: "edit-voice", Method: http.MethodPatch, Path: "/voices/{id}", Tags: []string{"Voices"}, Summary: "Rename one of your voices", Metadata: needs(core.VoicesWrite),
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			Name        *string `json:"name,omitempty" minLength:"1" maxLength:"60"`
			Description *string `json:"description,omitempty" maxLength:"300"`
			Look        *string `json:"look,omitempty" maxLength:"20" pattern:"^[a-z0-9-]*$"`
			Gender      *string `json:"gender,omitempty" enum:"masculine,feminine,gender_neutral"`
			Tagline     *string `json:"tagline,omitempty" maxLength:"32" doc:"A few words, such as Friendly guide."`
		}
	}) (*body[Voice], error) {
		return oneVoice(ctx, in.ID, func(id uuid.UUID) (*dbgen.Voice, error) {
			return rules.EditVoice(ctx, caller(ctx), id, core.VoiceEdit(in.Body))
		}, rules)
	})

	huma.Register(v1, huma.Operation{
		OperationID: "delete-voice", Method: http.MethodDelete, Path: "/voices/{id}", Tags: []string{"Voices"}, Summary: "Delete one of your voices", Metadata: needs(core.VoicesWrite),
	}, func(ctx context.Context, in *IDInput) (*struct{}, error) {
		id, err := parseID("voice", in.ID)
		if err == nil {
			err = rules.DeleteVoice(ctx, caller(ctx), id)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})
}

func oneVoice(ctx context.Context, public string, do func(uuid.UUID) (*dbgen.Voice, error), rules *core.Core) (*body[Voice], error) {
	id, err := parseID("voice", public)
	if err != nil {
		return nil, explain(ctx, err)
	}
	voice, err := do(id)
	if err != nil {
		return nil, explain(ctx, err)
	}
	favourite, err := rules.IsFavourite(ctx, caller(ctx), id)
	if err != nil {
		return nil, explain(ctx, err)
	}
	return answer(showVoice(voice, favourite, caller(ctx).Workspace)), nil
}

func readFile(file huma.FormFile) ([]byte, error) {
	if !file.IsSet {
		return nil, nil
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, cartesia.MaxClip+1))
	if err == nil && len(data) > cartesia.MaxClip {
		return nil, &core.Error{Code: core.UnsupportedAudio, Message: "This recording is larger than 16 MB. A minute of speech is much smaller than that."}
	}
	return data, err
}

// Address is where a request came from, kept as part of a consent record.
type Address struct{ ip *netip.Addr }

// Resolve runs before the handler.
func (a *Address) Resolve(hc huma.Context) []error {
	// Behind Render everyone arrives through Cloudflare, which sets this and drops any forged copy.
	host := hc.Header("CF-Connecting-IP")
	if host == "" {
		host, _, _ = net.SplitHostPort(hc.RemoteAddr())
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		a.ip = &ip
	}
	return nil
}

// flusher passes audio on the moment it arrives.
type flusher struct {
	to      io.Writer
	control *http.ResponseController
}

func (f *flusher) Write(data []byte) (int, error) {
	n, err := f.to.Write(data)
	if err != nil {
		return n, err
	}
	return n, f.control.Flush()
}
