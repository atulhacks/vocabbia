package api

import (
	"strings"
	"testing"
	"time"

	"github.com/atulhacks/vocabbia/backend/internal/audio/audiotest"
	"github.com/atulhacks/vocabbia/backend/internal/core"
)

func TestEveryWayToShapeSpeech(t *testing.T) {
	w := newWorld(t)
	workspace, key := w.customer("creator")
	asha, dev := w.voice(key, "Asha"), w.voice(key, "Dev")
	say := func(more map[string]any) map[string]any {
		t.Helper()
		body := map[string]any{"voice_id": dev, "text": "Hello there"}
		for k, v := range more {
			body[k] = v
		}
		if r := w.send("POST", "/v1/speech", key, body); r.status != 200 {
			t.Fatalf("%v: %d %s", more, r.status, r.body)
		}
		return w.provider.Asked()
	}
	asked := say(nil)
	if asked["model_id"] != "sonic-3.6" || asked["language"] != "en" || asked["pronunciation_dict_id"] != nil || asked["normalization"] != nil {
		t.Errorf("ordinary speech: %v", asked)
	}
	asked = say(map[string]any{"model": "3.5", "emotion": "sarcastic", "language": "en-GB", "normalize": false, "speed": 1.4, "volume": 0.5})
	how := asked["generation_config"].(map[string]any)
	if asked["model_id"] != "sonic-3.5" || asked["language"] != "en-GB" || asked["normalization"] != "off" || how["emotion"] != "sarcastic" || how["speed"] != 1.4 || how["volume"] != 0.5 {
		t.Errorf("shaped speech: %v", asked)
	}

	for _, c := range []struct{ voice, text, want string }{
		{asha, "Hello there, how are you?", "en"}, {asha, "aap kaise ho yaar, sab theek hai?", "hi"}, {dev, "नमस्ते", "hi"}, {dev, "வணக்கம்", "ta"},
		{asha, "Namaste", "hi"}, {dev, "Please come to me", "en"}, {asha, "123", "hi"}, {dev, `<break time="1s"/> کیسے ہیں`, "ur"},
	} {
		if got := say(map[string]any{"voice_id": c.voice, "text": c.text})["language"]; got != c.want {
			t.Errorf("%q was taken for %v, want %s", c.text, got, c.want)
		}
	}
	for _, bad := range []map[string]any{{"language": "xx"}, {"language": "en-toolong"}, {"model": "9"}, {"emotion": "hungry"}, {"text": "کیسے ہیں", "model": "3"}, {"text": "नमस्ते", "emotion": "happy"}} {
		body := map[string]any{"voice_id": dev, "text": "Hello"}
		for k, v := range bad {
			body[k] = v
		}
		w.want(w.send("POST", "/v1/speech", key, body), 400, "invalid_request")
	}
	// A pause is one credit, not nineteen.
	if r := w.send("POST", "/v1/speech", key, map[string]any{"voice_id": dev, "text": `Hi <break time="1s"/> you`}); r.header.Get("X-Credits-Used") != "8" {
		t.Errorf("a pause cost %s", r.header.Get("X-Credits-Used"))
	}
	w.balanced(workspace)
}

func TestPronunciations(t *testing.T) {
	w := newWorld(t)
	w.work()
	_, key := w.customer("creator")
	_, stranger := w.customer("creator")
	save := func(words ...string) (now list[core.Word]) {
		t.Helper()
		var sent []map[string]string
		for i := 0; i < len(words); i += 2 {
			sent = append(sent, map[string]string{"text": words[i], "say": words[i+1]})
		}
		w.get(w.send("PUT", "/v1/words", key, map[string]any{"words": sent}), 200, &now)
		return now
	}
	save("Vocabbia", "voh-KAB-ee-uh", " Nguyen ", "win")
	if now := save("vocabbia", "vo-CAB-ia"); len(now.Items) != 2 || now.Items[0].Text != "Nguyen" || now.Items[1].Say != "vo-CAB-ia" {
		t.Errorf("words: %+v", now)
	}
	if got := w.provider.Words["pdict-1"]; len(got) != 2 || got[0].Say != "win" || len(w.provider.Words) != 1 {
		t.Errorf("the provider has %+v", w.provider.Words)
	}
	speak := func(key string, more map[string]any) any {
		body := map[string]any{"voice_id": w.voice(key, "Dev"), "text": "Hi Nguyen"}
		for k, v := range more {
			body[k] = v
		}
		w.send("POST", "/v1/speech", key, body)
		return w.provider.Asked()["pronunciation_dict_id"]
	}
	if got := speak(key, nil); got != "pdict-1" {
		t.Errorf("spoken with %v", got)
	}
	if got := speak(key, map[string]any{"use_words": false}); got != nil {
		t.Errorf("spoken with %v when told not to", got)
	}
	if got := speak(stranger, nil); got != nil {
		t.Errorf("a stranger's speech used someone's words: %v", got)
	}
	var job Job
	w.get(w.send("POST", "/v1/speech/jobs", key, map[string]any{"voice_id": w.voice(key, "Dev"), "text": strings.Repeat("Hi Nguyen. ", 200)}), 202, &job)
	w.finished(key, job.ID)
	if got := w.provider.Asked()["pronunciation_dict_id"]; got != "pdict-1" {
		t.Errorf("a long script was spoken with %v", got)
	}
	w.provider.FailNext(400)
	w.want(w.send("PUT", "/v1/words", key, map[string]any{"words": []any{map[string]any{"text": "x", "say": "<<bad>>"}}}), 400, "invalid_request")
	var now list[core.Word]
	w.get(w.send("DELETE", "/v1/words?text=NGUYEN", key, nil), 200, &now)
	if len(now.Items) != 1 { // The refused one was not kept either.
		t.Errorf("words after removing: %+v", now)
	}
	w.get(w.send("DELETE", "/v1/words?text=vocabbia", key, nil), 200, &now)
	if got := speak(key, nil); got != nil {
		t.Errorf("an empty list is used: %v", got)
	}
}

// clone makes a voice of someone's own.
func (w *world) clone(key, name string) string {
	w.t.Helper()
	var made Voice
	w.get(w.send("POST", "/v1/voices/clone", key, newForm(w.t, map[string]string{
		"name": name, "language": "en", "speaker": "self", "speaker_name": "Me", "consent": "true",
	}, map[string][]byte{"audio": audiotest.WAV(12 * time.Second)})), 201, &made)
	return made.ID
}

func TestVoicesInDetailAndShared(t *testing.T) {
	w := newWorld(t)
	owner, key := w.customer("creator")
	_, friend := w.customer("creator")
	var voice Voice
	w.get(w.send("GET", "/v1/voices/"+w.voice(key, "Asha"), key, nil), 200, &voice)
	if voice.Country != "IN" || len(voice.Accents) != 2 || !voice.Accents[0].Native || voice.Accents[1].Locale != "en-IN" {
		t.Errorf("details: %+v", voice)
	}
	for query, want := range map[string]int{"country=in": 1, "accent=en-GB": 1, "accent=en-IN": 1, "gender=masculine": 1, "country=US": 0} {
		var found list[Voice]
		w.get(w.send("GET", "/v1/voices?"+query, key, nil), 200, &found)
		if len(found.Items) != want {
			t.Errorf("%s found %d, want %d", query, len(found.Items), want)
		}
	}

	mine := w.clone(key, "My voice")
	w.get(w.send("PUT", "/v1/voices/"+mine+"/accents/parisian", key, nil), 200, &voice)
	if len(voice.Accents) != 2 || !voice.Accents[0].Native || voice.Accents[0].ID != "indian-english" || voice.Accents[1].ID != "parisian" {
		t.Errorf("accents: %+v", voice.Accents)
	}
	w.want(w.send("PUT", "/v1/voices/"+mine+"/accents/klingon", key, nil), 400, "invalid_request")
	w.want(w.send("PUT", "/v1/voices/"+w.voice(key, "Asha")+"/accents/british", key, nil), 404, "not_found")

	path := "/v1/voices/" + mine + "/share"
	w.want(w.send("PUT", path, key, map[string]any{"agreed": false}), 403, "consent_required")
	w.want(w.send("PUT", path, friend, map[string]any{"agreed": true}), 404, "not_found")
	var share, again Share
	w.get(w.send("PUT", path, key, map[string]any{"agreed": true}), 200, &share)
	w.get(w.send("PUT", path, key, map[string]any{"agreed": true}), 200, &again)
	if share.Code == "" || again.Code != share.Code {
		t.Errorf("codes %q and %q", share.Code, again.Code)
	}
	speak := map[string]any{"voice_id": mine, "text": "Hello"}
	w.want(w.send("POST", "/v1/speech", friend, speak), 404, "not_found") // A code has to be used first.
	w.want(w.send("POST", "/v1/shared-voices/WRONG", friend, nil), 404, "not_found")
	w.get(w.send("POST", "/v1/shared-voices/"+share.Code, friend, nil), 200, &voice)
	if voice.Owner != "shared" {
		t.Errorf("for a friend it is %s", voice.Owner)
	}
	if r := w.send("POST", "/v1/speech", friend, speak); r.status != 200 {
		t.Errorf("a friend cannot speak with it: %s", r.body)
	}
	w.want(w.send("DELETE", "/v1/voices/"+mine, friend, nil), 404, "not_found")
	w.want(w.send("PATCH", "/v1/voices/"+mine, friend, map[string]any{"name": "Stolen"}), 404, "not_found")
	w.want(w.send("GET", path, friend, nil), 404, "not_found")
	w.send("POST", "/v1/speech", key, map[string]any{"voice_id": mine, "text": "The owner's private words"})
	if r := w.send("GET", "/v1/voices/"+mine+"/sample", friend, nil); strings.Contains(string(r.body), "private") {
		t.Error("a friend heard what the owner made")
	}
	var shared list[Voice]
	w.get(w.send("GET", "/v1/voices?owner=shared", friend, nil), 200, &shared)
	if len(shared.Items) != 1 {
		t.Errorf("%d shared voices", len(shared.Items))
	}
	w.get(w.send("GET", path, key, nil), 200, &share)
	if share.People != 1 {
		t.Errorf("%d people", share.People)
	}
	if r := w.send("DELETE", path, key, nil); r.status != 204 {
		t.Errorf("stop: %d", r.status)
	}
	w.want(w.send("POST", "/v1/speech", friend, speak), 404, "not_found")
	w.balanced(owner)
}

func TestSubtitlesAndTotals(t *testing.T) {
	w := newWorld(t)
	_, key := w.customer("creator")
	var job Job
	w.get(w.send("POST", "/v1/transcriptions", key, newForm(t, map[string]string{"language": "en"}, map[string][]byte{"audio": audiotest.WAV(4 * time.Second)})), 201, &job)
	if !job.HasCaptions {
		t.Error("no subtitles")
	}
	r := w.send("GET", "/v1/jobs/"+job.ID+"/captions", key, nil)
	if want := "1\n00:00:00,100 --> 00:00:01,250\nHeard in en.\n\n2\n00:00:03,000 --> 00:00:03,500\nBye\n\n"; string(r.body) != want {
		t.Errorf("srt: %q", r.body)
	}
	if r := w.send("GET", "/v1/jobs/"+job.ID+"/captions?format=vtt", key, nil); !strings.HasPrefix(string(r.body), "WEBVTT\n\n1\n00:00:00.100 --> ") {
		t.Errorf("vtt: %q", r.body)
	}
	w.send("POST", "/v1/speech", key, map[string]any{"voice_id": w.voice(key, "Dev"), "text": "Hello"})
	var me Me
	w.get(w.send("GET", "/v1/me", key, nil), 200, &me)
	if me.Totals.Clips != 1 || me.Totals.Characters != 5 || me.Totals.Seconds == 0 || me.Since.IsZero() {
		t.Errorf("totals: %+v", me)
	}
}
