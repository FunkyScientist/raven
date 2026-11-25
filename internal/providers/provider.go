// Package providers defines the channel provider interface and error classes.
package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/FunkyScientist/raven/internal/core"
)

type Provider interface {
	Kind() core.Kind
	// ValidateConfig checks config/secret before saving a connection.
	ValidateConfig(cfg, secret json.RawMessage) error
	// ValidateTarget checks a destination target for this kind.
	ValidateTarget(target json.RawMessage) error
	HealthCheck(ctx context.Context, c *core.Connection) error
	Send(ctx context.Context, c *core.Connection, d *core.Destination, m *core.Message) (SendResult, error)
}

// TargetLister is implemented by providers that can list targets for the dashboard picker.
type TargetLister interface {
	ListTargets(ctx context.Context, c *core.Connection, refresh bool) ([]Target, error)
}

type Target struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"` // group, contact, chat
	Subtitle string `json:"subtitle,omitempty"`
}

type SendResult struct {
	ProviderMessageID string
	Note              string // e.g. attachments omitted
}

type ErrClass int

const (
	ErrTransient ErrClass = iota
	ErrRateLimited
	ErrConnectionDown
	ErrAuth
	ErrPermanent
)

func (c ErrClass) String() string {
	return [...]string{"transient", "rate_limited", "connection_down", "auth", "permanent"}[c]
}

type Error struct {
	Class      ErrClass
	RetryAfter time.Duration
	Err        error
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

func Wrap(class ErrClass, err error) error {
	if err == nil {
		return nil
	}
	return &Error{Class: class, Err: err}
}

func Errorf(class ErrClass, format string, a ...any) error {
	return &Error{Class: class, Err: fmt.Errorf(format, a...)}
}

func RateLimited(after time.Duration, err error) error {
	return &Error{Class: ErrRateLimited, RetryAfter: after, Err: err}
}

// Classify returns the class of err (transient if unknown).
func Classify(err error) (ErrClass, time.Duration) {
	var pe *Error
	if errors.As(err, &pe) {
		return pe.Class, pe.RetryAfter
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrTransient, 0
	}
	return ErrTransient, 0
}

// Registry maps kinds to providers.
type Registry map[core.Kind]Provider

func (r Registry) Get(k core.Kind) (Provider, error) {
	p, ok := r[k]
	if !ok {
		return nil, fmt.Errorf("no provider for %q", k)
	}
	return p, nil
}
