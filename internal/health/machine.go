// Package health implements the connection status machine.
package health

import "github.com/FunkyScientist/raven/internal/providers"

type Status string

const (
	Unknown      Status = "unknown"
	PendingLink  Status = "pending_link"
	Healthy      Status = "healthy"
	Degraded     Status = "degraded"
	Disconnected Status = "disconnected"
	NeedsAction  Status = "needs_action"
	Disabled     Status = "disabled"
)

// IsDown reports whether deliveries on this status should be held.
func (s Status) IsDown() bool {
	return s == Disconnected || s == NeedsAction || s == PendingLink
}

// Next computes the status after a health check.
// failures is the count of consecutive failures before this check.
//
//	ok                         → healthy, 0
//	auth / permanent error     → needs_action
//	transient, 1st failure     → degraded
//	transient, 2nd+ failure    → disconnected
func Next(err error, failures int) (Status, int) {
	if err == nil {
		return Healthy, 0
	}
	failures++
	cls, _ := providers.Classify(err)
	switch cls {
	case providers.ErrAuth, providers.ErrPermanent:
		return NeedsAction, failures
	}
	if failures >= 2 {
		return Disconnected, failures
	}
	return Degraded, failures
}
