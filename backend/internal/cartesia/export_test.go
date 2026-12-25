package cartesia

import "time"

// WaitForAccents makes the pauses short enough for a test.
func WaitForAccents(d time.Duration) { accentWait = d }
