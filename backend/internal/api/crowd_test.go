package api

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"
)

// Fifty people press Generate at the same moment, three times each, while the provider makes five
// clips at once. Everyone has to be served, in a fair time, and charged exactly once for each clip.
func TestFiftyPeopleAtOnce(t *testing.T) {
	const people, clips = 50, 3
	w := newWorld(t)
	w.provider.Slow(80 * time.Millisecond)
	type person struct {
		session, workspace string
		took               time.Duration
	}
	crowd := make([]person, people)
	for i := range crowd {
		plan := []string{"starter", "creator", "studio"}[i%3]
		crowd[i].session = w.person(fmt.Sprintf("p%d@example.com", i), plan)
		crowd[i].workspace = w.who(crowd[i].session).WorkspaceID
	}
	voice := w.voiceAs(crowd[0].session, "asha")
	text := "Fifty of us, together." // 22 credits

	var group sync.WaitGroup
	for i := range crowd {
		group.Go(func() {
			started := time.Now()
			for n := range clips {
				key := fmt.Sprintf("clip-%d", n)
				for {
					r := w.send("POST", "/v1/speech", "internal", map[string]any{"voice_id": voice, "text": text}, "X-Session", crowd[i].session, "Idempotency-Key", key)
					if r.status == 200 {
						break
					}
					if r.header.Get("Retry-After") == "" || time.Since(started) > time.Minute { // "Busy" is fine. Anything else is not.
						t.Errorf("person %d: %d %s", i, r.status, r.body)
						return
					}
					time.Sleep(200 * time.Millisecond)
				}
				// Pressing again with the same key is free.
				if r := w.send("POST", "/v1/speech", "internal", map[string]any{"voice_id": voice, "text": text}, "X-Session", crowd[i].session, "Idempotency-Key", key); r.status != 200 || r.header.Get("Idempotent-Replayed") != "true" {
					t.Errorf("person %d: the second press got %d %s", i, r.status, r.header.Get("Idempotent-Replayed"))
				}
			}
			crowd[i].took = time.Since(started)
		})
	}
	group.Wait()

	if w.provider.Busiest > 5 {
		t.Errorf("%d at once at the provider, which allows 5", w.provider.Busiest)
	}
	if n := len(w.provider.Said()); n != people*clips {
		t.Errorf("%d clips were made, want %d", n, people*clips)
	}
	for i, p := range crowd {
		var me Me
		r := w.as(p.session, "GET", "/v1/me", nil)
		if json.Unmarshal(r.body, &me) != nil || me.Credits.Available != me.Plan.MonthlyCredits-clips*22 || me.Credits.Held != 0 {
			t.Errorf("person %d has %+v", i, me.Credits)
		}
		w.balanced(p.workspace)
	}
	times := make([]time.Duration, people)
	for i, p := range crowd {
		times[i] = p.took
	}
	slices.Sort(times)
	fastest, middle, slowest := times[0], times[people/2], times[people-1]
	t.Logf("fastest %v, middle %v, slowest %v, %d at once", fastest.Round(time.Millisecond), middle.Round(time.Millisecond), slowest.Round(time.Millisecond), w.provider.Busiest)
	if slowest > 3*middle {
		t.Errorf("someone waited %v while most waited %v", slowest, middle)
	}
}
