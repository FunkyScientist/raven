// Package jobs defines River job arguments.
package jobs

import (
	"github.com/google/uuid"
	"github.com/riverqueue/river"
)

const QueueDeliver = "deliver"

type Deliver struct {
	DeliveryID uuid.UUID `json:"delivery_id"`
}

func (Deliver) Kind() string { return "deliver" }
func (Deliver) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueDeliver, MaxAttempts: 8}
}

type ReleaseHeld struct {
	ConnectionID uuid.UUID `json:"connection_id"`
}

func (ReleaseHeld) Kind() string { return "release_held" }
func (ReleaseHeld) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 5, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

type Healthcheck struct {
	ConnectionID uuid.UUID `json:"connection_id"`
}

func (Healthcheck) Kind() string { return "healthcheck" }
func (Healthcheck) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 1, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// HealthSweep runs every minute and enqueues due health checks.
type HealthSweep struct{}

func (HealthSweep) Kind() string { return "health_sweep" }

type ExpireSweep struct{}

func (ExpireSweep) Kind() string { return "expire_sweep" }

type CredentialExpiryCheck struct{}

func (CredentialExpiryCheck) Kind() string { return "credential_expiry_check" }

type RetentionCleanup struct{}

func (RetentionCleanup) Kind() string { return "retention_cleanup" }

type Heartbeat struct{}

func (Heartbeat) Kind() string { return "heartbeat" }

// NotifyStatus sends a system alert if a connection is still in Status when it runs.
type NotifyStatus struct {
	ConnectionID uuid.UUID `json:"connection_id"`
	Status       string    `json:"status"`
}

func (NotifyStatus) Kind() string { return "notify_status" }
