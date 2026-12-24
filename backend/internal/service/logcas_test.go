package service

import (
	"context"
	"encoding/base64"
	"fmt"
	"github.com/glebarez/sqlite"
	. "github.com/llm-gateway/backend/internal/domain"
	"github.com/llm-gateway/logcas"
	"gorm.io/gorm"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type noBlobReads struct {
	logcas.BlobStore
	t *testing.T
}

func (n noBlobReads) Get(context.Context, string) ([]byte, error) {
	n.t.Fatal("export attempted a blob read")
	return nil, logcas.ErrNotFound
}

func TestCASBackfill(t *testing.T) {
	ctx := t.Context()
	checkErr := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	db, e := gorm.Open(sqlite.Open(":memory:"))
	checkErr(e)
	pool, e := db.DB()
	checkErr(e)
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	checkErr(db.Exec("CREATE TABLE virtual_key_node_bindings(external_vk_id,virtual_key_id); CREATE TABLE virtual_keys(id,alias,team_id,user_id); CREATE TABLE teams(id,name); CREATE TABLE users(id,username); CREATE TABLE gateway_nodes(id,is_active,health_status)").Error)
	checkErr(db.Table("logs").AutoMigrate(&record{}))
	dir := t.TempDir()
	cas, e := logcas.NewFromConfig(logcas.Config{Dir: dir, InlineThresholdBytes: 8, ImageMinBytes: 8})
	checkErr(e)
	defer cas.Close()
	logs := Logs{Control: db, Store: db, Writer: db, CAS: cas}
	now := time.Now().UTC().Truncate(time.Second)
	msg := fmt.Sprintf(`[{"role":"user","content":"data:image/png;base64,%s"}]`, base64.StdEncoding.EncodeToString([]byte(strings.Repeat("image", 100))))
	x := record{ID: "a", Timestamp: now.Add(-time.Minute), Status: "success", Model: "test", Cost: 4, Latency: 123, PromptTokens: 15, CompletionTokens: 8, InputHistory: msg, Tools: `[{"name":"` + strings.Repeat("tool", 140) + `"}]`, OutputMessage: `{"content":"response"}`, ResponsesOutput: `[{"type":"text"}]`, ToolCalls: `[{"id":"tc"}]`, RawRequest: `{"input":["request"]}`, RawResponse: "raw response", ContentSummary: "summary"}
	checkErr(db.Table("logs").Create(&x).Error)
	x.ID = "b"
	x.InputHistory = "[]"
	x.ResponsesInputHistory = msg
	checkErr(db.Table("logs").Create(&x).Error)
	checkErr(db.Table("logs").Create(&record{ID: "old", Timestamp: now.Add(-48 * time.Hour), RawResponse: "expired response", ContentSummary: strings.Repeat("🚀", 301), Cost: 2, PromptTokens: 50}).Error)
	q := url.Values{"endTime": {now.Format(time.RFC3339)}, "redact": {"false"}}
	read := func(op string) any { v, e := logs.Read(ctx, op, q, httptest.NewRecorder()); checkErr(e); return v }
	snapshot := func() []any {
		return []any{read("detail/a"), read("detail/b"), read("overview"), read("timeseries"), read("breakdown")}
	}
	before := snapshot()
	fp := before[0].(M)["messageFingerprint"].(string)
	for _, want := range []int64{3, 0} {
		stats, e := logs.BackfillCAS(ctx, 1)
		checkErr(e)
		if stats.Rows != want || want == 0 && stats.BlobsWritten != 0 {
			t.Fatal(stats)
		}
	}
	if !reflect.DeepEqual(before, snapshot()) {
		t.Fatal("API changed after backfill")
	}
	var rows []record
	checkErr(db.Table("logs").Order("id").Find(&rows).Error)
	if !logcas.IsManifest(rows[1].ResponsesInputHistory) || len([]rune(rows[2].ContentSummary)) != 300 {
		t.Fatal("responses or summary")
	}
	for _, p := range rows[0].payloads() {
		if p.name != "responses_input_history" && !logcas.IsManifest(*p.value) {
			t.Fatal(p.name)
		}
	}
	files, e := filepath.Glob(filepath.Join(dir, "*", "*", "*.blob"))
	checkErr(e)
	aged := now.Add(-72 * time.Hour)
	for _, p := range files {
		b, e := os.ReadFile(p)
		checkErr(e)
		if string(b[1:]) == "expired response" {
			checkErr(os.Chtimes(p, aged, aged))
		}
	}
	n, e := logs.PruneLogBodies(ctx, 1)
	checkErr(e)
	if n != 1 || !reflect.DeepEqual(before, snapshot()) {
		t.Fatal("pruning", n)
	}
	got, e := cas.Hydrate(ctx, rows[2].RawResponse)
	checkErr(e)
	if !strings.Contains(got, "expired blob") {
		t.Fatal(got)
	}
	var old record
	checkErr(db.Table("logs").Where("id=?", "old").Take(&old).Error)
	if old.Cost != 2 || old.PromptTokens != 50 || old.RawResponse != "" {
		t.Fatal(old)
	}
	_, _, e = cas.SweepExpired(ctx, now.Add(time.Hour))
	checkErr(e)
	w := httptest.NewRecorder()
	exportLogs := logs
	exportLogs.CAS = logcas.NewCodec(logcas.Config{}, noBlobReads{t: t})
	_, e = exportLogs.Read(ctx, "export", q, w)
	checkErr(e)
	if strings.Count(w.Body.String(), fp) != 2 || read("detail/a").(M)["messageFingerprint"] != fp {
		t.Fatal(w.Body.String())
	}
}
