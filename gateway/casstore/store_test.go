package casstore

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/llm-gateway/logcas"
	"github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/logstore"
)

type capture struct {
	logstore.LogStore
	rows   []*logstore.Log
	update any
	closed bool
}

func (c *capture) Create(_ context.Context, l *logstore.Log) error {
	c.rows = []*logstore.Log{l}
	return nil
}

func (c *capture) CreateIfNotExists(ctx context.Context, l *logstore.Log) error {
	return c.Create(ctx, l)
}

func (c *capture) BatchCreateIfNotExists(_ context.Context, rows []*logstore.Log) error {
	c.rows = rows
	return nil
}

func (c *capture) BatchUpdate(ctx context.Context, rows []*logstore.Log) error {
	return c.BatchCreateIfNotExists(ctx, rows)
}

func (c *capture) Update(_ context.Context, id string, v any) error {
	if id != "id" {
		return errors.New("wrong id")
	}
	c.update = v
	return nil
}

func (c *capture) FindByID(_ context.Context, _ string) (*logstore.Log, error) {
	l := *c.rows[0]
	return &l, l.AfterFind(nil)
}

func (c *capture) Close(context.Context) error { c.closed = true; return nil }

type tracked struct {
	logcas.BlobStore
	raw   [][]byte
	fail  bool
	inner *capture
}

func (b *tracked) PutIfAbsent(ctx context.Context, h string, p []byte, raw bool) (bool, error) {
	if b.fail {
		return false, errors.New("disk full")
	}
	if raw {
		b.raw = append(b.raw, bytes.Clone(p))
	}
	return b.BlobStore.PutIfAbsent(ctx, h, p, raw)
}

func (b *tracked) Close() error {
	if !b.inner.closed {
		return errors.New("codec closed before inner")
	}
	return b.BlobStore.Close()
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) (*CASLogStore, *capture, *tracked) {
	inner := new(capture)
	fs, err := logcas.NewLocalFSStore(t.TempDir())
	must(t, err)
	blobs := &tracked{BlobStore: fs, inner: inner}
	s := New(inner, logcas.NewCodec(logcas.Config{LRUSize: 128}, blobs), nil)
	t.Cleanup(func() { must(t, s.Close(context.Background())) })
	return s, inner, blobs
}

func TestCreateAndHydrate(t *testing.T) {
	ctx := t.Context()
	s, db, blobs := setup(t)
	image := bytes.Repeat([]byte{0, 1, 2, 3}, 2048)
	url := "data:image/png;base64," + base64.StdEncoding.EncodeToString(image)
	text := strings.Repeat("界", 5000)
	cost := 1.25
	l := logstore.Log{
		InputHistory:          `[{"role":"user","content":"` + text + `"},{"role":"assistant","content":"reply"},{"role":"user","content":[{"type":"image_url","image_url":{"url":"` + url + `"}}]}]`,
		ResponsesInputHistory: `[{"type":"message","role":"user","content":"` + text + `"}]`,
		Tools:                 `[{"type":"function","function":{"name":"lookup","description":"` + text + `"}}]`,
		OutputMessage:         `{"role":"assistant","content":"` + text + `"}`,
		ResponsesOutput:       `[{"type":"message","role":"assistant","content":"` + text + `"}]`,
		ToolCalls:             `[{"type":"function","function":{"name":"lookup","arguments":"` + text + `"}}]`,
		RawRequest:            text, RawResponse: text, PromptTokens: 42, Cost: &cost, ToolCallNames: []string{"lookup"},
	}
	must(t, l.DeserializeFields())
	if l.InputHistoryParsed == nil || l.ResponsesInputHistoryParsed == nil || l.ToolsParsed == nil || l.OutputMessageParsed == nil || l.ResponsesOutputParsed == nil || l.ToolCallsParsed == nil {
		t.Fatal("fixture did not parse")
	}
	want := l
	must(t, want.SerializeFields())
	l.InputHistory = ""
	l.ResponsesInputHistory = ""
	l.Tools = ""
	l.OutputMessage = ""
	l.ResponsesOutput = ""
	l.ToolCalls = ""
	for _, write := range []func() error{
		func() error { return s.Create(ctx, &l) },
		func() error { return s.CreateIfNotExists(ctx, &l) },
		func() error { return s.BatchCreateIfNotExists(ctx, []*logstore.Log{&l, &l}) },
	} {
		db.rows = nil
		must(t, write())
		if len(db.rows) == 0 {
			t.Fatal("missing rows")
		}
		for _, row := range db.rows {
			if row == &l || row.InputHistoryParsed != nil || row.ResponsesInputHistoryParsed != nil || row.ToolsParsed != nil || row.OutputMessageParsed != nil || row.ResponsesOutputParsed != nil || row.ToolCallsParsed != nil {
				t.Fatal("parsed payload leaked")
			}
			if row.ContentSummary != strings.Repeat("界", 300) || row.Cost != &cost || row.PromptTokens != 42 {
				t.Fatal("summary or billing mismatch")
			}
			must(t, row.BeforeCreate(nil))
			for i, p := range payload(row) {
				if !logcas.IsManifest(*p) || len(*p) > 512 {
					t.Fatalf("%s persisted %d bytes", columns[i], len(*p))
				}
			}
		}
		got, err := s.FindByID(ctx, "id")
		must(t, err)
		for i, p := range payload(got) {
			expected := *payload(&want)[i]
			if i < 2 {
				var a, b any
				must(t, json.Unmarshal([]byte(*p), &a))
				must(t, json.Unmarshal([]byte(expected), &b))
				if !reflect.DeepEqual(a, b) {
					t.Fatalf("%s JSON differs", columns[i])
				}
			} else if *p != expected {
				t.Fatalf("%s differs", columns[i])
			}
		}
		if !reflect.DeepEqual(got.InputHistoryParsed, l.InputHistoryParsed) || len(got.InputHistoryParsed) != 3 {
			t.Fatal("chat history changed")
		}
	}
	if len(blobs.raw) != 1 || !bytes.Equal(blobs.raw[0], image) {
		t.Fatalf("expected one decoded image, got %d", len(blobs.raw))
	}
	if l.InputHistory != "" || l.ContentSummary != "" {
		t.Fatal("caller mutated")
	}
}

func TestUpdates(t *testing.T) {
	s, db, _ := setup(t)
	ctx := t.Context()
	text := strings.Repeat("大", 1800)
	l := logstore.Log{ID: "id", RawResponse: text, ContentSummary: text, RealtimeInputCorrection: &logstore.RealtimeInputCorrection{Summary: text}}
	check := func(row logstore.Log) {
		t.Helper()
		if !logcas.IsManifest(row.RawResponse) || len([]rune(row.ContentSummary)) != 300 || len([]rune(row.RealtimeInputCorrection.Summary)) != 300 {
			t.Fatal("uncompacted update")
		}
	}
	must(t, s.Update(ctx, "id", &l))
	check(*db.update.(*logstore.Log))
	must(t, s.Update(ctx, "id", l))
	check(db.update.(logstore.Log))
	must(t, s.BatchUpdate(ctx, []*logstore.Log{&l}))
	check(*db.rows[0])
	if l.RawResponse != text || l.RealtimeInputCorrection.Summary != text {
		t.Fatal("caller mutated")
	}
	m := map[string]any{"tools": strings.Repeat("x", 512), "raw_response": text, "input_history": "[1]", "content_summary": text, "total_tokens": 123, "raw_request": "small"}
	must(t, s.Update(ctx, "id", m))
	got := db.update.(map[string]any)
	for _, key := range []string{"tools", "raw_response", "input_history"} {
		if !logcas.IsManifest(got[key].(string)) {
			t.Fatal(key)
		}
	}
	if len(got) != len(m) || got["raw_request"] != "small" || got["total_tokens"] != 123 || got["content_summary"] != strings.Repeat("大", 300) || m["raw_response"] != text {
		t.Fatal("partial update changed")
	}
}

type warnings struct {
	schemas.Logger
	count int
}

func (w *warnings) Warn(string, ...any) { w.count++ }

func TestFailOpen(t *testing.T) {
	s, db, b := setup(t)
	b.fail = true
	w := new(warnings)
	s.logger = w
	l := logstore.Log{InputHistory: "[1]", RawRequest: strings.Repeat("x", 4096), PromptTokens: 17}
	must(t, s.Create(t.Context(), &l))
	if !reflect.DeepEqual(*db.rows[0], l) || w.count != 2 {
		t.Fatal("lost original or missing warnings")
	}
}

type retention struct{ *capture }

func (retention) DeleteLogsBatch(_ context.Context, _ time.Time, n int) (int64, error) {
	return int64(n), nil
}

func TestRetentionAndEnv(t *testing.T) {
	ctx := t.Context()
	inner := new(capture)
	t.Setenv("LLM_GATEWAY_CAS_BACKEND", "off")
	off, err := WrapFromEnv(ctx, inner, nil)
	must(t, err)
	if off != inner {
		t.Fatal("disabled wrapper")
	}
	t.Setenv("LLM_GATEWAY_CAS_BACKEND", "fs")
	t.Setenv("LLM_GATEWAY_CAS_DIR", t.TempDir())
	wrapped, err := WrapFromEnv(ctx, retention{inner}, nil)
	must(t, err)
	n, err := wrapped.(logstore.LogRetentionManager).DeleteLogsBatch(ctx, time.Time{}, 7)
	must(t, err)
	if n != 7 {
		t.Fatal("retention not forwarded")
	}
	must(t, wrapped.Close(ctx))
	n, err = New(nil, nil, nil).DeleteLogsBatch(ctx, time.Time{}, 7)
	must(t, err)
	if n != 0 {
		t.Fatal("unsupported retention")
	}
}
