package cartesia_test

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
	"github.com/atulhacks/vocabbia/backend/internal/cartesia/cartesiatest"
)

var hello = cartesia.Speech{VoiceID: "lib-dev", Text: "Hello", Language: "en", Format: cartesia.MP3, Speed: 1, Volume: 1}

func TestSpeakRetriesOnceBeforeAnyAudio(t *testing.T) {
	server, client := cartesiatest.New(t)
	server.FailNext(500)
	audio, err := client.Speak(t.Context(), hello)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = audio.Close() }()
	if got, err := io.ReadAll(audio); err != nil || string(got) != "[Hello]" {
		t.Errorf("got %q, %v", got, err)
	}

	server.FailNext(500, 500)
	if _, err := client.Speak(t.Context(), hello); !errors.Is(err, cartesia.ErrUnavailable) {
		t.Errorf("got %v", err)
	}
	server.FailNext(400, 200)
	if _, err := client.Speak(t.Context(), hello); !errors.Is(err, cartesia.ErrRejected) {
		t.Errorf("a refused request must not be tried again: %v", err)
	}
}

func TestCutOffAudioIsAnError(t *testing.T) {
	server, client := cartesiatest.New(t)
	server.CutOff(true)
	audio, err := client.Speak(t.Context(), hello)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = audio.Close() }()
	if _, err := io.ReadAll(audio); err == nil {
		t.Error("half a speech counted as a whole one")
	}
}

func TestBreakerPausesAfterRepeatedFailures(t *testing.T) {
	server, client := cartesiatest.New(t)
	server.FailNext(500, 500, 500, 500, 500, 500)
	for range 3 {
		_, _ = client.Speak(t.Context(), hello)
	}
	if _, err := client.Speak(t.Context(), hello); !errors.Is(err, cartesia.ErrUnavailable) {
		t.Errorf("got %v", err)
	}
	if said := server.Said(); len(said) != 0 {
		t.Errorf("the provider was still called: %v", said)
	}
}

func TestErrorsNeverQuoteTheScript(t *testing.T) {
	server, client := cartesiatest.New(t)
	for status, want := range map[int]error{402: cartesia.ErrQuota, 429: cartesia.ErrBusy, 401: cartesia.ErrNotSetUp, 404: cartesia.ErrNotFound} {
		server.FailNext(status)
		_, err := client.Speak(t.Context(), hello)
		if !errors.Is(err, want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("status %d gave %v", status, err)
		}
	}
	if _, err := cartesia.New("", "").Speak(t.Context(), hello); !errors.Is(err, cartesia.ErrNotSetUp) {
		t.Errorf("no key gave %v", err)
	}
}

func TestLibraryReadsEveryPage(t *testing.T) {
	_, client := cartesiatest.New(t)
	voices, err := client.Library(t.Context())
	if err != nil || len(voices) != 2 {
		t.Errorf("got %d voices, %v: want both that are not archived", len(voices), err)
	}
}

func TestAccentsWaitUntilTheVoiceHasItsOwn(t *testing.T) {
	cartesia.WaitForAccents(time.Millisecond)
	server, client := cartesiatest.New(t)
	server.ForgetAccents(3)
	voice, err := client.TeachAccent(t.Context(), "mine", "indian-english", "british")
	if err != nil {
		t.Fatal(err)
	}
	if len(voice.Accents) != 2 || voice.Accents[0].ID != "indian-english" || voice.Accents[1].ID != "british" {
		t.Errorf("got %+v", voice.Accents)
	}

	server.ForgetAccents(99)
	if _, err := client.TeachAccent(t.Context(), "other", "indian-english", "british"); !errors.Is(err, cartesia.ErrRejected) {
		t.Errorf("it must give up in the end: %v", err)
	}
}
