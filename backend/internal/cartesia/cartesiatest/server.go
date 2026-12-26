// Package cartesiatest is a pretend Cartesia, built from its published API reference.
package cartesiatest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
)

// Server records what it was asked and can be told to misbehave.
type Server struct {
	mutex    sync.Mutex
	Spoken   []string // every transcript, in order
	Cloned   int
	Deleted  []string
	Voices   []cartesia.Voice
	fail     []int
	cutOff   bool
	delay    time.Duration
	running  int
	Busiest  int // the most requests at the same moment
	language string
	asked    map[string]any             // the latest speech request
	Words    map[string][]cartesia.Word // every list of pronunciations
	accents  map[string][]cartesia.Accent
	forgets  int // how many more times it says a voice has no accent of its own
}

// Asked is the latest speech request, as it was sent.
func (s *Server) Asked() (asked map[string]any) {
	s.set(func() { asked = s.asked })
	return asked
}

// New returns the pretend server and a client that talks to it.
func New(t *testing.T) (*Server, *cartesia.Client) {
	t.Helper()
	s := &Server{Words: map[string][]cartesia.Word{}, accents: map[string][]cartesia.Accent{}, Voices: []cartesia.Voice{
		{
			ID: "lib-asha", Name: "Asha", Tagline: "Warm guide", Language: "hi", Gender: "feminine", Status: "active", Access: "public", Country: "IN",
			Accents: []cartesia.Accent{{ID: "standard-hindi", Locale: "hi-IN", Native: true}, {ID: "indian-english", Locale: "en-IN"}},
		},
		{
			ID: "lib-dev", Name: "Dev", Description: "Deep and calm", Language: "en", Gender: "masculine", Status: "active", Access: "public", Country: "GB",
			Accents: []cartesia.Accent{{ID: "british", Locale: "en-GB", Native: true}},
		},
		{ID: "lib-old", Name: "Old", Language: "en", Status: "archived", Access: "public"},
	}}
	server := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(server.Close)
	return s, cartesia.New("test-key", server.URL)
}

// FailNext answers the next requests with these statuses.
func (s *Server) FailNext(statuses ...int) { s.set(func() { s.fail = statuses }) }

// CutOff breaks the connection halfway through every speech.
func (s *Server) CutOff(on bool) { s.set(func() { s.cutOff = on }) }

// ForgetAccents makes it say, that many times, that a voice has no accent of its own, as Cartesia can just after it was set.
func (s *Server) ForgetAccents(times int) { s.set(func() { s.forgets = times }) }

// Slow makes every speech take this long.
func (s *Server) Slow(d time.Duration) { s.set(func() { s.delay = d }) }

// Said returns every transcript so far.
func (s *Server) Said() (all []string) {
	s.set(func() { all = append(all, s.Spoken...) })
	return all
}

// LastLanguage is the language of the latest speech.
func (s *Server) LastLanguage() (language string) {
	s.set(func() { language = s.language })
	return language
}

func (s *Server) set(change func()) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	change()
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer test-key" || r.Header.Get("Cartesia-Version") == "" {
		problem(w, http.StatusUnauthorized, "")
		return
	}
	var status int
	s.set(func() {
		if len(s.fail) > 0 {
			status, s.fail = s.fail[0], s.fail[1:]
		}
	})
	if status != 0 {
		problem(w, status, "")
		return
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/tts/bytes":
		s.speak(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/voices/clone":
		clip, _, err := r.FormFile("clip")
		if err != nil || r.FormValue("name") == "" || r.FormValue("language") == "" || r.FormValue("access") != "private" {
			problem(w, http.StatusBadRequest, "")
			return
		}
		_ = clip.Close()
		var id string
		s.set(func() { s.Cloned++; id = fmt.Sprintf("clone-%d", s.Cloned) })
		_ = json.NewEncoder(w).Encode(cartesia.Voice{ID: id, Name: r.FormValue("name"), IsOwner: true})
	case r.URL.Path == "/balance":
		_ = json.NewEncoder(w).Encode(map[string]any{"remaining_credits": 900_000, "remaining_agent_cents": 0, "as_of": time.Now()})
	case r.URL.Path == "/usage/credits":
		from, err := time.Parse(time.RFC3339, r.URL.Query().Get("start_ts"))
		if err != nil || r.URL.Query().Get("interval") != "day" {
			problem(w, http.StatusBadRequest, "")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"start_ts": from, "end_ts": from.AddDate(0, 0, 1), "credits": 120}}})
	case r.URL.Path == "/accents" && r.URL.Query().Get("is_localizable") == "true":
		_ = json.NewEncoder(w).Encode(map[string]any{"accents": []cartesia.AccentOption{
			{ID: "british", Name: "British English", Language: "en", Locale: "en-GB"},
			{ID: "indian-english", Name: "Indian English", Language: "en", Locale: "en-IN"},
			{ID: "parisian", Name: "Parisian French", Language: "fr", Locale: "fr-FR"},
		}})
	case strings.HasPrefix(r.URL.Path, "/pronunciation-dicts/") && (r.Method == http.MethodPost || r.Method == http.MethodPatch):
		id := strings.TrimPrefix(r.URL.Path, "/pronunciation-dicts/")
		var sent struct {
			Name  string          `json:"name"`
			Items []cartesia.Word `json:"items"`
		}
		_ = json.NewDecoder(r.Body).Decode(&sent)
		known := true
		s.set(func() {
			if id == "" {
				id = fmt.Sprintf("pdict-%d", len(s.Words)+1)
			} else {
				_, known = s.Words[id]
			}
			if known {
				s.Words[id] = sent.Items
			}
		})
		if !known || sent.Name == "" {
			problem(w, http.StatusNotFound, "")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "items": sent.Items})
	case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/voices/"):
		id, teach := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/voices/"), "/accents")
		var sent struct {
			Accent  string   `json:"accent"`
			Accents []string `json:"accents"`
		}
		_ = json.NewDecoder(r.Body).Decode(&sent)
		var now []cartesia.Accent
		s.set(func() {
			if !teach {
				s.accents[id] = []cartesia.Accent{{ID: sent.Accent, Locale: "xx-XX", Native: true}}
			} else if len(s.accents[id]) > 0 {
				for _, a := range sent.Accents {
					s.accents[id] = append(s.accents[id], cartesia.Accent{ID: a, Locale: a})
				}
			}
			now = s.accents[id]
			if teach && s.forgets > 0 {
				s.forgets, now = s.forgets-1, nil
				s.accents[id] = s.accents[id][:1]
			}
		})
		if len(now) == 0 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message":"Set the voice's accent with PATCH /voices/{id} before adding new accents."}`))
			return
		}
		_ = json.NewEncoder(w).Encode(cartesia.Voice{ID: id, Accents: now})
	case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/voices/"):
		s.set(func() { s.Deleted = append(s.Deleted, strings.TrimPrefix(r.URL.Path, "/voices/")) })
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && r.URL.Path == "/stt":
		file, _, err := r.FormFile("file")
		if err != nil || r.FormValue("model") != "ink-whisper" || r.FormValue("language") == "" {
			problem(w, http.StatusBadRequest, "")
			return
		}
		_ = file.Close()
		_ = json.NewEncoder(w).Encode(map[string]any{"type": "transcript", "text": " Heard in " + r.FormValue("language") + ". ", "words": []cartesia.Heard{
			{Word: "Heard", Start: 0.1, End: 0.5}, {Word: "in", Start: 0.5, End: 0.7}, {Word: r.FormValue("language") + ".", Start: 0.7, End: 1.25}, {Word: "Bye", Start: 3, End: 3.5},
		}})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/samples/"):
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(Audio(strings.TrimPrefix(r.URL.Path, "/samples/")))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/voices/"):
		id := strings.TrimPrefix(r.URL.Path, "/voices/")
		voice := map[string]any{"id": id}
		s.set(func() { voice["accents"] = append([]cartesia.Accent{}, s.accents[id]...) })
		if id == "lib-asha" && r.URL.Query().Get("expand[]") == "preview_file_url" { // The others have no sample.
			voice["preview_file_url"] = "http://" + r.Host + "/samples/" + id
		}
		_ = json.NewEncoder(w).Encode(voice)
	case r.Method == http.MethodGet && r.URL.Path == "/voices":
		s.list(w, r)
	default:
		problem(w, http.StatusNotFound, "")
	}
}

func (s *Server) speak(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Model      string            `json:"model_id"`
		Transcript string            `json:"transcript"`
		Voice      map[string]string `json:"voice"`
		Language   string            `json:"language"`
		Output     map[string]any    `json:"output_format"`
	}
	raw, _ := io.ReadAll(r.Body)
	asked := map[string]any{}
	_ = json.Unmarshal(raw, &asked)
	if err := json.Unmarshal(raw, &request); err != nil || request.Transcript == "" ||
		request.Model == "" || request.Voice["id"] == "" || request.Output["container"] == nil {
		problem(w, http.StatusBadRequest, "")
		return
	}
	var cut bool
	var delay time.Duration
	s.set(func() {
		s.Spoken = append(s.Spoken, request.Transcript)
		s.language, s.asked = request.Language, asked
		cut, delay = s.cutOff, s.delay
		s.running++
		s.Busiest = max(s.Busiest, s.running)
	})
	defer s.set(func() { s.running-- })

	audio := Audio(request.Transcript)
	_, _ = w.Write(audio[:len(audio)/2])
	_ = http.NewResponseController(w).Flush()
	if cut {
		panic(http.ErrAbortHandler)
	}
	time.Sleep(delay)
	_, _ = w.Write(audio[len(audio)/2:])
}

// Audio is what the server "says" for a transcript, so tests can check that every byte arrived.
func Audio(text string) []byte { return []byte("[" + text + "]") }

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	// One voice a page, to prove that paging works.
	at := 0
	for i, voice := range s.Voices {
		if voice.ID == r.URL.Query().Get("starting_after") {
			at = i + 1
		}
	}
	page := map[string]any{"data": s.Voices[at:min(at+1, len(s.Voices))], "has_more": at+1 < len(s.Voices)}
	if at < len(s.Voices) {
		page["next_page"] = s.Voices[at].ID
	}
	_ = json.NewEncoder(w).Encode(page)
}

func problem(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error_code": code, "title": "Pretend problem", "message": "secret script text", "request_id": "r1",
	})
}
