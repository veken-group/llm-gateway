package worker

import (
	"context"
	"github.com/llm-gateway/backend/internal/service"
	"github.com/ronannnn/infra/components/cron"
	"go.uber.org/zap"
)

func Start(c context.Context, s *service.Service, l *zap.SugaredLogger, logs service.Logs, retentionDays int) (func(), error) {
	return cron.Start(c, cron.Config{Enabled: true, Tasks: map[string]cron.TaskConfig{
		"prune_logs": {Enabled: retentionDays > 0 && logs.Writer != nil, Schedule: "@every 1h", TimeoutSeconds: 180},
		"retry":      {Enabled: true, Schedule: "@every 15s", TimeoutSeconds: 90},
		"reconcile":  {Enabled: true, Schedule: "@every 5m", TimeoutSeconds: 295},
	}}, map[string]cron.Task{
		"prune_logs": func(ctx context.Context) error {
			n, err := logs.PruneLogBodies(ctx, retentionDays)
			if n > 0 {
				l.Infow("pruned expired log bodies", "rows", n, "retentionDays", retentionDays)
			}
			return err
		},
		"retry":     s.Retry,
		"reconcile": func(ctx context.Context) error { _, e := s.Reconcile(ctx, 0); return e },
	}, l)
}
