// Package cartesia is the only code that talks to Cartesia. Its errors are ours, not theirs, so
// another provider could stand in without anything else noticing.
package cartesia

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultURL = "https://api.cartesia.ai"
	version    = "2026-08-14"
	listener   = "ink-whisper"

	// MaxClip is the largest recording Cartesia accepts for a clone.
	MaxClip = 16 << 20
)

// What went wrong, in terms the rest of the program can act on.
var (
	ErrNotSetUp    = errors.New("the speech provider is not set up")
	ErrUnavailable = errors.New("the speech provider is not answering")
	ErrBusy        = errors.New("the speech provider is at its limit")
	ErrQuota       = errors.New("our credits with the speech provider have run out")
	ErrAudio       = errors.New("the speech provider could not use this recording")
	ErrRejected    = errors.New("the speech provider refused the request")
	ErrNotFound    = errors.New("the speech provider does not know this voice")
)

// Client is safe for use by many goroutines.
type Client struct {
	key     string
	url     string
	http    *http.Client
	breaker breaker
}

// New returns a client. An empty key gives one that always answers ErrNotSetUp. The address is
// only changed by tests.
func New(key, address string) *Client {
	if address == "" {
		address = defaultURL
	}
	return &Client{key: key, url: address, http: &http.Client{Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 2 * time.Minute,
		MaxIdleConnsPerHost:   20,
		IdleConnTimeout:       90 * time.Second,
		ForceAttemptHTTP2:     true,
	}}}
}

// Format is how the audio is packed.
type Format string

// The formats we offer. PCM is raw samples, used to join the parts of a long script.
const (
	MP3 Format = "mp3"
	WAV Format = "wav"
	PCM Format = "pcm"
)

// SampleRate is the same for every format.
const SampleRate = 44_100

func (f Format) body() map[string]any {
	switch f {
	case WAV:
		return map[string]any{"container": "wav", "encoding": "pcm_s16le", "sample_rate": SampleRate}
	case PCM:
		return map[string]any{"container": "raw", "encoding": "pcm_s16le", "sample_rate": SampleRate}
	default:
		return map[string]any{"container": "mp3", "sample_rate": SampleRate, "bit_rate": 128_000}
	}
}

// Models by the names we give them.
var Models = map[string]string{"3.6": "sonic-3.6", "3.5": "sonic-3.5", "3": "sonic-3"}

// Speech is one thing to say.
type Speech struct {
	VoiceID    string
	Text       string
	Language   string // such as en, or en-GB
	Format     Format
	Speed      float64
	Volume     float64
	Emotion    string
	Model      string // a key of Models
	Dictionary string // how to say some words, or empty
	Plain      bool   // leave numbers and symbols as they are
}

// Speak returns once audio has started to arrive. Reading to io.EOF means all of it came; any other
// error means it was cut off. The caller must close it.
func (c *Client) Speak(ctx context.Context, s Speech) (io.ReadCloser, error) {
	settings := map[string]any{"speed": s.Speed, "volume": s.Volume}
	if s.Emotion != "" {
		settings["emotion"] = s.Emotion
	}
	model := Models[s.Model]
	if model == "" {
		model = Models["3.6"]
	}
	wanted := map[string]any{
		"model_id": model, "transcript": s.Text, "voice": map[string]string{"id": s.VoiceID},
		"language": s.Language, "output_format": s.Format.body(), "generation_config": settings,
	}
	if s.Dictionary != "" {
		wanted["pronunciation_dict_id"] = s.Dictionary
	}
	if s.Plain {
		wanted["normalization"] = "off"
	}
	body, err := json.Marshal(wanted)
	if err != nil {
		return nil, err
	}
	// Nothing has reached the customer yet, so one more try is safe.
	for attempt := 1; ; attempt++ {
		audio, err := c.startSpeaking(ctx, body)
		if err == nil || attempt == 2 || ctx.Err() != nil || !errors.Is(err, ErrUnavailable) {
			return audio, err
		}
	}
}

func (c *Client) startSpeaking(ctx context.Context, body []byte) (io.ReadCloser, error) {
	answer, err := c.do(ctx, http.MethodPost, "/tts/bytes", "application/json", body)
	if err != nil {
		return nil, err
	}
	reader := bufio.NewReaderSize(answer.Body, 32<<10)
	if _, err := reader.Peek(1); err != nil {
		_ = answer.Body.Close()
		c.breaker.failed()
		return nil, fmt.Errorf("%w: no audio came back", ErrUnavailable)
	}
	return struct {
		io.Reader
		io.Closer
	}{reader, answer.Body}, nil
}

// Voice is a voice as Cartesia describes it.
type Voice struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Tagline     string `json:"tagline"`
	Description string `json:"description"`
	Language    string `json:"language"`
	Gender      string `json:"gender"`
	Status      string `json:"status"`
	Access      string `json:"access"`
	IsOwner     bool   `json:"is_owner"`

	Accents []Accent `json:"accents"`
	Country string   `json:"country"`
}

// Accent is one way a voice can speak. A native one is how the voice sounds by itself.
type Accent struct {
	ID     string `json:"accent"`
	Locale string `json:"locale"`
	Native bool   `json:"is_native"`
}

// Clone makes a private voice from a recording and returns its id.
func (c *Client) Clone(ctx context.Context, name, language, filename string, clip []byte) (string, error) {
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	for field, value := range map[string]string{"name": name, "language": language, "access": "private"} {
		if err := w.WriteField(field, value); err != nil {
			return "", err
		}
	}
	part, err := w.CreateFormFile("clip", filename)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(clip); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	var voice Voice
	// Never retried: a clone that seemed to fail may still have been made.
	if err := c.json(ctx, http.MethodPost, "/voices/clone", w.FormDataContentType(), form.Bytes(), &voice); err != nil {
		return "", err
	}
	if voice.ID == "" {
		return "", fmt.Errorf("%w: the clone has no id", ErrUnavailable)
	}
	return voice.ID, nil
}

// AccentOption is an accent that a copied voice can learn.
type AccentOption struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Language string `json:"language"`
	Locale   string `json:"locale"`
}

// AccentOptions lists every accent that a copied voice can learn.
func (c *Client) AccentOptions(ctx context.Context) ([]AccentOption, error) {
	var found struct {
		Accents []AccentOption `json:"accents"`
	}
	err := c.json(ctx, http.MethodGet, "/accents?is_localizable=true", "", nil, &found)
	return found.Accents, err
}

// GetVoice returns one voice as Cartesia has it now.
func (c *Client) GetVoice(ctx context.Context, id string) (*Voice, error) {
	var voice Voice
	return &voice, c.json(ctx, http.MethodGet, "/voices/"+url.PathEscape(id), "", nil, &voice)
}

// accentWait is the first pause while Cartesia takes in a voice's own accent. Each next one is twice as long.
var accentWait = time.Second

// TeachAccent makes a copied voice native in one more accent. own is the accent it was made in,
// which Cartesia needs to know first and does not always work out by itself.
//
// Cartesia can say the accent is not set for some seconds after it was, so it is set again and tried again.
func (c *Client) TeachAccent(ctx context.Context, id, own, accent string) (*Voice, error) {
	path := "/voices/" + url.PathEscape(id)
	voice, err := c.GetVoice(ctx, id)
	if err != nil {
		return nil, err
	}
	set := len(voice.Accents) > 0
	for _, a := range voice.Accents {
		if a.Native {
			own = a.ID
		}
	}
	mark, _ := json.Marshal(map[string]string{"accent": own})
	teach, _ := json.Marshal(map[string][]string{"accents": {accent}})
	wait := accentWait
	for try := 1; ; try++ {
		if !set && own != "" {
			if err := c.json(ctx, http.MethodPatch, path, "application/json", mark, voice); err != nil {
				return nil, fmt.Errorf("setting its own accent %s: %w", own, err)
			}
		}
		err := c.json(ctx, http.MethodPatch, path+"/accents", "application/json", teach, voice)
		if err == nil {
			return voice, nil
		}
		if try == 5 || own == "" || !errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), "Set the voice's accent") {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
		set, wait = false, wait*2
	}
}

// Word is how to say something.
type Word struct {
	Text string `json:"text"`
	Say  string `json:"pronunciation"`
}

// SaveWords replaces a list of words, and makes the list the first time. It returns the list's id.
func (c *Client) SaveWords(ctx context.Context, id, name string, words []Word) (string, error) {
	method, path := http.MethodPost, "/pronunciation-dicts/"
	if id != "" {
		method, path = http.MethodPatch, path+url.PathEscape(id)
	}
	body, err := json.Marshal(map[string]any{"name": name, "items": words})
	if err != nil {
		return "", err
	}
	var saved struct {
		ID string `json:"id"`
	}
	err = c.json(ctx, method, path, "application/json", body, &saved)
	if errors.Is(err, ErrNotFound) && id != "" { // Someone removed it by hand.
		return c.SaveWords(ctx, "", name, words)
	}
	if err == nil && saved.ID == "" {
		err = fmt.Errorf("%w: the list of words has no id", ErrUnavailable)
	}
	return saved.ID, err
}

// Heard is a word in a recording, and when it was said, in seconds.
type Heard struct {
	Word  string  `json:"word"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Transcribe returns the words in a recording. The language matters: without the right one the
// words can come back translated.
func (c *Client) Transcribe(ctx context.Context, filename, language string, recording []byte) (string, []Heard, error) {
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	for field, value := range map[string]string{"model": listener, "language": language, "timestamp_granularities[]": "word"} {
		if err := w.WriteField(field, value); err != nil {
			return "", nil, err
		}
	}
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		return "", nil, err
	}
	if _, err := part.Write(recording); err != nil {
		return "", nil, err
	}
	if err := w.Close(); err != nil {
		return "", nil, err
	}
	var heard struct {
		Text  string  `json:"text"`
		Words []Heard `json:"words"`
	}
	err = c.json(ctx, http.MethodPost, "/stt", w.FormDataContentType(), form.Bytes(), &heard)
	return heard.Text, heard.Words, err
}

// Preview opens Cartesia's own sample of a library voice, which uses no credits. The caller must
// close it.
func (c *Client) Preview(ctx context.Context, id string) (io.ReadCloser, string, error) {
	var voice struct {
		Preview string `json:"preview_file_url"`
	}
	path := "/voices/" + url.PathEscape(id)
	if err := c.json(ctx, http.MethodGet, path+"?"+url.Values{"expand[]": {"preview_file_url"}}.Encode(), "", nil, &voice); err != nil {
		return nil, "", err
	}
	address, err := url.Parse(voice.Preview)
	if err != nil || voice.Preview == "" {
		return nil, "", ErrNotFound
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, voice.Preview, nil)
	if err != nil {
		return nil, "", err
	}
	// Our key goes to Cartesia and nowhere else, whatever address they send.
	if ours, _ := url.Parse(c.url); address.Host == ours.Host || address.Scheme == "https" && strings.HasSuffix(address.Hostname(), ".cartesia.ai") {
		request.Header.Set("Authorization", "Bearer "+c.key)
		request.Header.Set("Cartesia-Version", version)
	}
	answer, err := c.http.Do(request)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if answer.StatusCode != http.StatusOK {
		_ = answer.Body.Close()
		return nil, "", fmt.Errorf("%w: the sample answered %d", ErrNotFound, answer.StatusCode)
	}
	return answer.Body, answer.Header.Get("Content-Type"), nil
}

// DeleteVoice succeeds if the voice is already gone.
func (c *Client) DeleteVoice(ctx context.Context, id string) error {
	err := c.json(ctx, http.MethodDelete, "/voices/"+url.PathEscape(id), "", nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// Library returns every public voice.
func (c *Client) Library(ctx context.Context) ([]Voice, error) {
	var all []Voice
	after := ""
	for range 100 { // Far more pages than exist, so a repeating cursor cannot loop for ever.
		query := url.Values{"limit": {"100"}, "is_owner": {"false"}}
		if after != "" {
			query.Set("starting_after", after)
		}
		var page struct {
			Data     []Voice `json:"data"`
			HasMore  bool    `json:"has_more"`
			NextPage string  `json:"next_page"`
		}
		if err := c.json(ctx, http.MethodGet, "/voices?"+query.Encode(), "", nil, &page); err != nil {
			return nil, err
		}
		for _, voice := range page.Data {
			if !voice.IsOwner && voice.Status != "archived" && voice.Access != "private" {
				all = append(all, voice)
			}
		}
		if !page.HasMore || page.NextPage == "" || page.NextPage == after {
			return all, nil
		}
		after = page.NextPage
	}
	return all, nil
}

func (c *Client) json(ctx context.Context, method, path, contentType string, body []byte, into any) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	answer, err := c.do(ctx, method, path, contentType, body)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	if into == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(answer.Body, 20<<20)).Decode(into); err != nil {
		return fmt.Errorf("%w: unreadable answer", ErrUnavailable)
	}
	return nil
}

func (c *Client) do(ctx context.Context, method, path, contentType string, body []byte) (*http.Response, error) {
	if c.key == "" {
		return nil, ErrNotSetUp
	}
	if !c.breaker.allows() {
		return nil, fmt.Errorf("%w: pausing after repeated failures", ErrUnavailable)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.url+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+c.key)
	request.Header.Set("Cartesia-Version", version)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	answer, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err() // The caller gave up. That says nothing about Cartesia.
		}
		c.breaker.failed()
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if answer.StatusCode < 300 {
		c.breaker.worked()
		return answer, nil
	}
	defer func() { _ = answer.Body.Close() }()
	return nil, c.failure(answer, strings.HasPrefix(path, "/voices/") && method == http.MethodPatch)
}

// failure says what went wrong. Their message can quote the script, so it is kept only where there is none.
func (c *Client) failure(answer *http.Response, quotable bool) error {
	var details struct {
		Code    string `json:"error_code"`
		Request string `json:"request_id"`
		Message string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(answer.Body, 64<<10)).Decode(&details)
	kind := ErrRejected
	switch {
	case details.Code == "quota_exceeded" || answer.StatusCode == http.StatusPaymentRequired:
		kind = ErrQuota
	case answer.StatusCode == http.StatusTooManyRequests:
		kind = ErrBusy
	case details.Code == "unsupported_audio_format" || details.Code == "file_too_large":
		kind = ErrAudio
	case details.Code == "voice_not_found" || answer.StatusCode == http.StatusNotFound:
		kind = ErrNotFound
	case answer.StatusCode == http.StatusUnauthorized || answer.StatusCode == http.StatusForbidden:
		kind = ErrNotSetUp
	case answer.StatusCode >= 500:
		c.breaker.failed()
		kind = ErrUnavailable
	}
	if quotable {
		return fmt.Errorf("%w: status %d, code %q, request %s: %.300s", kind, answer.StatusCode, details.Code, details.Request, details.Message)
	}
	return fmt.Errorf("%w: status %d, code %q, request %s", kind, answer.StatusCode, details.Code, details.Request)
}
