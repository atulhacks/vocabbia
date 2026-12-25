package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// client asks our API for everything. The bot has no other way to learn or change anything.
type client struct {
	address, key string
	http         *http.Client
}

// problem is an answer that says no, in the API's own words.
type problem struct {
	Status  int
	Code    string
	Message string
	Details map[string]any
	Wait    time.Duration
}

func (p *problem) Error() string { return fmt.Sprintf("the API answered %d %s", p.Status, p.Code) }

// detail is a number that came with the problem.
func (p *problem) detail(name string) int64 {
	n, _ := p.Details[name].(float64)
	return int64(n)
}

func says(err error, code string) bool {
	var p *problem
	return errors.As(err, &p) && p.Code == code
}

type plan struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Credits   int64     `json:"monthly_credits"`
	MaxVoices int       `json:"max_voices"`
	Until     time.Time `json:"period_ends_at"`
}

type visit struct {
	Again     bool   `json:"again"`
	Workspace string `json:"workspace_id"`
	Plan      *plan  `json:"plan"`
	Credits   int64  `json:"credits"`
	Memory    memory `json:"memory"`
}

type voice struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Tagline   string `json:"tagline"`
	Language  string `json:"language"`
	Owner     string `json:"owner"`
	Favourite bool   `json:"favourite"`

	Description string    `json:"description,omitempty"`
	Gender      string    `json:"gender,omitempty"`
	Country     string    `json:"country,omitempty"`
	Accents     []accent  `json:"accents,omitempty"`
	Created     time.Time `json:"created_at,omitzero"`
}

type accent struct {
	ID     string `json:"id"`
	Locale string `json:"locale"`
	Native bool   `json:"native"`
}

type job struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Status   string    `json:"status"`
	Title    string    `json:"title"`
	Text     string    `json:"text"`
	VoiceID  string    `json:"voice_id"`
	HasAudio bool      `json:"has_audio"`
	Captions bool      `json:"has_captions"`
	Error    string    `json:"error"`
	Created  time.Time `json:"created_at"`
	Credits  int64     `json:"credits_used"`
	Progress *struct {
		Done  int `json:"parts_done"`
		Total int `json:"parts_total"`
	} `json:"progress"`
}

type page[T any] struct {
	Items []T    `json:"items"`
	Next  string `json:"next_cursor"`
}

type speech struct {
	VoiceID  string  `json:"voice_id"`
	Text     string  `json:"text"`
	Language string  `json:"language,omitempty"`
	Speed    float64 `json:"speed,omitempty"`
	Volume   float64 `json:"volume,omitempty"`
	Emotion  string  `json:"emotion,omitempty"`
	Model    string  `json:"model,omitempty"`
}

type me struct {
	Since  time.Time `json:"since"`
	Totals struct {
		Clips      int64 `json:"clips"`
		Characters int64 `json:"characters"`
		Seconds    int64 `json:"transcribed_seconds"`
		Voices     int   `json:"voices"`
	} `json:"totals"`
}

type word struct {
	Text string `json:"text"`
	Say  string `json:"say"`
}

type shop struct {
	Open  bool `json:"open"`
	Plans []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Stars     int    `json:"stars"`
		Credits   int64  `json:"credits"`
		MaxVoices int    `json:"max_voices"`
		Room      bool   `json:"room"`
	} `json:"plans"`
	Current *struct {
		Plan      string    `json:"plan"`
		Provider  string    `json:"provider"`
		Until     time.Time `json:"until"`
		Cancelled bool      `json:"cancelled"`
		Bill      string    `json:"bill"`
		Charge    string    `json:"charge"`
		Refund    string    `json:"refund"`
	} `json:"current"`
}

type paid struct {
	Plan   string    `json:"plan"`
	Until  time.Time `json:"until"`
	Refund bool      `json:"refund"`
	Stop   []string  `json:"stop"`
}

// open sends a request and returns the answer with its body still to be read.
func (c *client) open(ctx context.Context, method, path, workspace string, body any, headers ...string) (*http.Response, error) {
	var from io.Reader
	kind := ""
	switch b := body.(type) {
	case nil:
	case *form:
		from, kind = &b.data, b.kind
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			return nil, err
		}
		from, kind = bytes.NewReader(raw), "application/json"
	}
	request, err := http.NewRequestWithContext(ctx, method, c.address+path, from)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+c.key)
	if kind != "" {
		request.Header.Set("Content-Type", kind)
	}
	if workspace != "" {
		request.Header.Set("X-Workspace-Id", workspace)
		request.Header.Set("X-Source", "telegram")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	answer, err := c.http.Do(request)
	if err != nil {
		return nil, err
	}
	if answer.StatusCode < 300 {
		return answer, nil
	}
	defer func() { _ = answer.Body.Close() }()
	var said struct {
		Error struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(answer.Body, 1<<20)).Decode(&said)
	wait, _ := strconv.Atoi(answer.Header.Get("Retry-After"))
	return nil, &problem{answer.StatusCode, said.Error.Code, said.Error.Message, said.Error.Details, time.Duration(wait) * time.Second}
}

func (c *client) call(ctx context.Context, method, path, workspace string, body, into any, headers ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	answer, err := c.open(ctx, method, path, workspace, body, headers...)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	if into == nil {
		return nil
	}
	return json.NewDecoder(answer.Body).Decode(into)
}

// sound reads a whole recording, as long as it fits in a Telegram message.
func (c *client) sound(ctx context.Context, method, path, workspace string, body any, headers ...string) (*sound, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	answer, err := c.open(ctx, method, path, workspace, body, headers...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.ContentLength > biggestFile {
		return nil, errTooBig
	}
	data, err := io.ReadAll(io.LimitReader(answer.Body, biggestFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > biggestFile {
		return nil, errTooBig
	}
	return &sound{data, answer.Header.Get("Content-Type"), answer.Header.Get("X-Job-Id")}, nil
}

type sound struct {
	data []byte
	kind string
	job  string
}

const biggestFile = 49 << 20 // Telegram takes 50 MB.

var errTooBig = errors.New("the audio is too big for Telegram")

func (c *client) visit(ctx context.Context, telegram, update int64, name string) (v visit, err error) {
	err = c.call(ctx, "POST", "/internal/telegram/visit", "", map[string]any{"telegram_id": telegram, "update_id": update, "name": cut(name, 100)}, &v)
	return v, err
}

func (c *client) voices(ctx context.Context, workspace string, filter url.Values) ([]voice, error) {
	filter.Set("limit", "100")
	var found page[voice]
	err := c.call(ctx, "GET", "/v1/voices?"+filter.Encode(), workspace, nil, &found)
	return found.Items, err
}

func (c *client) job(ctx context.Context, workspace, id string) (j job, err error) {
	err = c.call(ctx, "GET", "/v1/jobs/"+id, workspace, nil, &j)
	return j, err
}

// form is an upload.
type form struct {
	data bytes.Buffer
	kind string
}

func upload(field, name string, file []byte, fields map[string]string) (*form, error) {
	f := &form{}
	writer := multipart.NewWriter(&f.data)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			return nil, err
		}
	}
	part, err := writer.CreateFormFile(field, name)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(file); err != nil {
		return nil, err
	}
	f.kind = writer.FormDataContentType()
	return f, writer.Close()
}

// cut shortens text without breaking a letter.
func cut(text string, limit int) string {
	letters := []rune(strings.TrimSpace(text))
	if len(letters) <= limit {
		return string(letters)
	}
	return strings.TrimSpace(string(letters[:limit-1])) + "…"
}
