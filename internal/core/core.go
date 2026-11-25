// Package core holds the domain types shared by ingest, rendering and providers.
package core

import (
	"encoding/json"
	"os"
	"time"

	"github.com/google/uuid"
)

type Level string

const (
	Info     Level = "info"
	Warning  Level = "warning"
	Critical Level = "critical"
)

func (l Level) Rank() int {
	switch l {
	case Critical:
		return 2
	case Warning:
		return 1
	}
	return 0
}

func (l Level) Valid() bool { return l == Info || l == Warning || l == Critical }

type Format string

const (
	Text     Format = "text"
	Markdown Format = "markdown"
	HTML     Format = "html"
)

type Kind string

const (
	SMTP     Kind = "smtp"
	Graph    Kind = "graph"
	Discord  Kind = "discord"
	WhatsApp Kind = "whatsapp"
)

// Channel maps a kind to the channel name used by the API (email covers smtp + graph).
func (k Kind) Channel() string {
	if k == SMTP || k == Graph {
		return "email"
	}
	return string(k)
}

type Attachment struct {
	Filename    string
	ContentType string
	Size        int64
	Path        string // absolute path on disk; empty once purged
}

func (a Attachment) Read() ([]byte, error) { return os.ReadFile(a.Path) }

// Message is everything a provider needs to render and send one delivery.
type Message struct {
	AlertID     uuid.UUID
	Project     string // slug
	ProjectName string
	Level       Level
	Subject     string
	Body        string
	Format      Format
	Tags        []string
	Metadata    map[string]any
	CreatedAt   time.Time
	Attachments []Attachment
	IsTest      bool
	IsDigest    bool
}

// Connection as seen by providers, with its secret decrypted.
type Connection struct {
	ID     uuid.UUID
	Kind   Kind
	Name   string
	Config json.RawMessage
	Secret json.RawMessage
}

type Destination struct {
	ID     uuid.UUID
	Slug   string
	Name   string
	Target json.RawMessage
}
