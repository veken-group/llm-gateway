package casstore

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/llm-gateway/logcas"
	"github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/logstore"
)

type CASLogStore struct {
	logstore.LogStore
	codec  *logcas.Codec
	logger schemas.Logger
}

var _ logstore.LogRetentionManager = (*CASLogStore)(nil)

func New(inner logstore.LogStore, codec *logcas.Codec, logger schemas.Logger) *CASLogStore {
	return &CASLogStore{inner, codec, logger}
}

func WrapFromEnv(_ context.Context, inner logstore.LogStore, logger schemas.Logger) (logstore.LogStore, error) {
	cfg, err := logcas.ConfigFromEnv()
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled() {
		return inner, nil
	}
	codec, err := logcas.NewFromConfig(cfg)
	if err != nil {
		return nil, err
	}
	if logger != nil {
		logger.Info("CAS log store enabled: backend=%s", cfg.Backend)
	}
	return New(inner, codec, logger), nil
}

func (s *CASLogStore) DeleteLogsBatch(ctx context.Context, cutoff time.Time, size int) (int64, error) {
	if r, ok := s.LogStore.(logstore.LogRetentionManager); ok {
		return r.DeleteLogsBatch(ctx, cutoff, size)
	}
	return 0, nil
}

func (s *CASLogStore) Close(ctx context.Context) error {
	err := s.LogStore.Close(ctx)
	return errors.Join(err, s.codec.Close())
}

var columns = [...]string{"input_history", "responses_input_history", "tools", "output_message", "responses_output", "tool_calls", "raw_request", "raw_response"}

func payload(l *logstore.Log) [len(columns)]*string {
	return [len(columns)]*string{&l.InputHistory, &l.ResponsesInputHistory, &l.Tools, &l.OutputMessage, &l.ResponsesOutput, &l.ToolCalls, &l.RawRequest, &l.RawResponse}
}

func (s *CASLogStore) compact(ctx context.Context, name, value string) string {
	if value == "" {
		return value
	}
	var out string
	var err error
	switch name {
	case "input_history", "responses_input_history":
		out, _, err = s.codec.CompactArray(ctx, value)
	case "tools":
		out, _, err = s.codec.CompactBlob(ctx, value, 512)
	case "content_summary":
		return logcas.TruncateRunes(value, 300)
	default:
		out, _, err = s.codec.CompactBlob(ctx, value, s.codec.InlineThresholdBytes())
	}
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("CAS write failed for %s, keeping inline: %v", name, err)
		}
		return value
	}
	return out
}

func clearParsed(l *logstore.Log) {
	l.InputHistoryParsed = nil
	l.ResponsesInputHistoryParsed = nil
	l.ToolsParsed = nil
	l.OutputMessageParsed = nil
	l.ResponsesOutputParsed = nil
	l.ToolCallsParsed = nil
}

func (s *CASLogStore) prepare(ctx context.Context, src *logstore.Log) *logstore.Log {
	if src == nil {
		return nil
	}
	l := *src
	if l.ContentSummary == "" {
		l.ContentSummary = l.BuildContentSummary()
	}
	l.ContentSummary = logcas.TruncateRunes(l.ContentSummary, 300)
	// RDB BatchUpdate writes this correction directly, bypassing ContentSummary.
	if l.RealtimeInputCorrection != nil {
		correction := *l.RealtimeInputCorrection
		correction.Summary = logcas.TruncateRunes(correction.Summary, 300)
		l.RealtimeInputCorrection = &correction
	}
	// Isolate Bifrost's serialization side effects on metadata and analytics.
	fields := logstore.Log{
		ContentSummary:              l.ContentSummary,
		InputHistoryParsed:          l.InputHistoryParsed,
		ResponsesInputHistoryParsed: l.ResponsesInputHistoryParsed,
		ToolsParsed:                 l.ToolsParsed,
		OutputMessageParsed:         l.OutputMessageParsed,
		ResponsesOutputParsed:       l.ResponsesOutputParsed,
		ToolCallsParsed:             l.ToolCallsParsed,
	}
	if err := fields.SerializeFields(); err != nil {
		if s.logger != nil {
			s.logger.Warn("CAS serialization failed, delegating to log store: %v", err)
		}
		return &l
	}
	serialized := payload(&fields)
	for i, p := range payload(&l) {
		if v := *serialized[i]; v != "" {
			*p = v
		}
		*p = s.compact(ctx, columns[i], *p)
	}
	// BeforeCreate and RDB updates serialize again. Keep manifests authoritative.
	clearParsed(&l)
	return &l
}

func (s *CASLogStore) batch(ctx context.Context, rows []*logstore.Log) []*logstore.Log {
	out := make([]*logstore.Log, len(rows))
	for i, l := range rows {
		out[i] = s.prepare(ctx, l)
	}
	return out
}

func (s *CASLogStore) Create(ctx context.Context, l *logstore.Log) error {
	return s.LogStore.Create(ctx, s.prepare(ctx, l))
}

func (s *CASLogStore) CreateIfNotExists(ctx context.Context, l *logstore.Log) error {
	return s.LogStore.CreateIfNotExists(ctx, s.prepare(ctx, l))
}

func (s *CASLogStore) BatchCreateIfNotExists(ctx context.Context, rows []*logstore.Log) error {
	return s.LogStore.BatchCreateIfNotExists(ctx, s.batch(ctx, rows))
}

func (s *CASLogStore) BatchUpdate(ctx context.Context, rows []*logstore.Log) error {
	return s.LogStore.BatchUpdate(ctx, s.batch(ctx, rows))
}

func (s *CASLogStore) Update(ctx context.Context, id string, entry any) error {
	switch v := entry.(type) {
	case *logstore.Log:
		entry = s.prepare(ctx, v)
	case logstore.Log:
		entry = *s.prepare(ctx, &v)
	case map[string]any:
		m := maps.Clone(v)
		for _, key := range append(columns[:], "content_summary") {
			switch value := m[key].(type) {
			case string:
				m[key] = s.compact(ctx, key, value)
			case []byte:
				if value != nil {
					m[key] = []byte(s.compact(ctx, key, string(value)))
				}
			case *string:
				if value != nil {
					x := s.compact(ctx, key, *value)
					m[key] = &x
				}
			}
		}
		entry = m
	}
	return s.LogStore.Update(ctx, id, entry)
}

func (s *CASLogStore) FindByID(ctx context.Context, id string) (*logstore.Log, error) {
	row, err := s.LogStore.FindByID(ctx, id)
	if err != nil || row == nil {
		return row, err
	}
	l := *row
	changed := false
	for i, p := range payload(&l) {
		if !logcas.IsManifest(*p) {
			continue
		}
		value, err := s.codec.Hydrate(ctx, *p)
		if err != nil {
			return nil, fmt.Errorf("hydrate %s: %w", columns[i], err)
		}
		*p = value
		changed = true
	}
	if !changed {
		return row, nil
	}
	clearParsed(&l)
	if err := l.DeserializeFields(); err != nil {
		return nil, err
	}
	return &l, nil
}
