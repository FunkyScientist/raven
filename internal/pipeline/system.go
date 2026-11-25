package pipeline

import (
	"context"

	"github.com/FunkyScientist/raven/internal/db/gen"
)

// notifyStatus sends system alerts on connection status changes.
func (s *Service) notifyStatus(ctx context.Context, prev, now gen.Connection) {}
