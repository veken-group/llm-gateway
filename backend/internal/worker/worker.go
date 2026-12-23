package worker

import (
	"context"
	"github.com/llm-gateway/backend/internal/service"
	"github.com/ronannnn/infra/components/cron"
	"go.uber.org/zap"
)

func Start(c context.Context, s *service.Service, l *zap.SugaredLogger) (func(), error) {
	return cron.Start(c, cron.Config{Enabled: true, Tasks: map[string]cron.TaskConfig{
		"retry":     {Enabled: true, Schedule: "@every 15s", TimeoutSeconds: 90},
		"reconcile": {Enabled: true, Schedule: "@every 5m", TimeoutSeconds: 295},
	}}, map[string]cron.Task{"retry": s.Retry, "reconcile": func(ctx context.Context) error { _, e := s.Reconcile(ctx, 0); return e }}, l)
}
