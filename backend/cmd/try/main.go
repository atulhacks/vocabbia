// Try walks the whole path a customer takes, against a running Vocabbia: make an access code,
// unlock a workspace with it, create an API key, and save some speech to a file.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

func main() {
	text := flag.String("text", "Hello! I am Bia, and this is Vocabbia speaking.", "what to say")
	language := flag.String("language", "en", "the language of the voice, such as hi")
	file := flag.String("file", "../vocabbia.mp3", "where to save the audio")
	flag.Parse()
	t := &try{
		url:      setting("VOCABBIA_URL", "http://localhost:4000"),
		admin:    setting("ADMIN_KEY", "dev-admin"),
		internal: setting("INTERNAL_KEY", "dev-internal"),
	}
	if err := t.run(*text, *language, *file); err != nil {
		fmt.Fprintln(os.Stderr, "It did not work:", err)
		os.Exit(1)
	}
}

type try struct{ url, admin, internal string }

func (t *try) run(text, language, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	var code struct{ Code string }
	if err := t.call(ctx, "POST", "/admin/access-codes", t.admin, map[string]any{"plan": "creator", "days": 1, "note": "make try"}, &code); err != nil {
		return err
	}
	fmt.Println("1. Made the access code", code.Code)

	var workspace struct{ ID string }
	if err := t.call(ctx, "POST", "/internal/workspaces", t.internal, map[string]any{"name": "Trying Vocabbia"}, &workspace); err != nil {
		return err
	}
	if err := t.call(ctx, "POST", "/internal/workspaces/"+workspace.ID+"/redeem", t.internal, map[string]any{"code": code.Code}, nil); err != nil {
		return err
	}
	fmt.Println("2. Unlocked a new workspace with it")

	var key struct{ Secret string }
	if err := t.call(ctx, "POST", "/internal/workspaces/"+workspace.ID+"/keys", t.internal,
		map[string]any{"name": "make try", "expires_at": time.Now().Add(time.Hour)}, &key); err != nil {
		return err
	}
	fmt.Println("3. Created an API key that lasts an hour")

	var voices struct {
		Items []struct{ ID, Name, Description string }
	}
	if err := t.call(ctx, "GET", "/v1/voices?limit=1&language="+language, key.Secret, nil, &voices); err != nil {
		return err
	}
	if len(voices.Items) == 0 {
		return errors.New("there are no voices yet. Is CARTESIA_API_KEY set? Voices arrive a few seconds after the worker starts with it")
	}
	fmt.Println("4. Chose the voice", voices.Items[0].Name)

	answer, err := t.send(ctx, "POST", "/v1/speech", key.Secret, map[string]any{"voice_id": voices.Items[0].ID, "text": text, "language": language})
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	out, err := os.Create(file) //nolint:gosec // The person running this chose the file.
	if err != nil {
		return err
	}
	size, err := io.Copy(out, answer.Body)
	if err := errors.Join(err, out.Close()); err != nil {
		return err
	}
	fmt.Printf("5. Saved %d KB of speech to %s\n", size/1024, file)
	fmt.Printf("   It used %s credits, and %s are left\n", answer.Header.Get("X-Credits-Used"), answer.Header.Get("X-Credits-Remaining"))
	return nil
}

func (t *try) call(ctx context.Context, method, path, token string, body, into any) error {
	answer, err := t.send(ctx, method, path, token, body)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	if into == nil {
		return nil
	}
	return json.NewDecoder(answer.Body).Decode(into)
}

func (t *try) send(ctx context.Context, method, path, token string, body any) (*http.Response, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, method, t.url+path, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	if answer.StatusCode >= 300 {
		defer func() { _ = answer.Body.Close() }()
		var problem struct {
			Error struct{ Code, Message string }
		}
		_ = json.NewDecoder(io.LimitReader(answer.Body, 1<<16)).Decode(&problem)
		return nil, fmt.Errorf("%s %s: %d %s: %s", method, path, answer.StatusCode, problem.Error.Code, problem.Error.Message)
	}
	return answer, nil
}

func setting(name, otherwise string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return otherwise
}
