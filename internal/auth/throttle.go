package auth

import (
	"time"
)

const (
	MaxFailuresPerIP = 10
	freeFailures     = 5
	maxDelay         = 60 * time.Second
)

type Attempt struct {
	Success bool
	At      time.Time
}

// AccountDelay returns how long the caller must wait before another attempt on
// this account, based on consecutive failures (most recent first).
func AccountDelay(recent []Attempt, now time.Time) time.Duration {
	fails := 0
	for _, a := range recent {
		if a.Success {
			break
		}
		fails++
	}
	if fails < freeFailures || len(recent) == 0 {
		return 0
	}
	d := time.Second << min(fails-freeFailures, 6)
	if d > maxDelay {
		d = maxDelay
	}
	wait := recent[0].At.Add(d).Sub(now)
	if wait < 0 {
		return 0
	}
	return wait
}
