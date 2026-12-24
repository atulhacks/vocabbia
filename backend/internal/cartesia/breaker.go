package cartesia

import (
	"sync"
	"time"
)

const (
	breakAfter = 5
	breakFor   = 30 * time.Second
)

// breaker stops us from piling requests onto a provider that is down. After a pause it lets
// requests through again, and the next answer decides.
type breaker struct {
	mutex    sync.Mutex
	failures int
	until    time.Time
}

func (b *breaker) allows() bool {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return time.Now().After(b.until)
}

func (b *breaker) worked() {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	b.failures = 0
}

func (b *breaker) failed() {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if b.failures++; b.failures >= breakAfter {
		b.until = time.Now().Add(breakFor)
	}
}
