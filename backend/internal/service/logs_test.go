package service

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"github.com/glebarez/sqlite"
	. "github.com/llm-gateway/backend/internal/domain"
	"gorm.io/gorm"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLogs(t *testing.T) {
	db, e := gorm.Open(sqlite.Open(":memory:"))
	if e != nil {
		t.Fatal(e)
	}
	pool, _ := db.DB()
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	exec := func(sql string, args ...any) {
		if e := db.Exec(sql, args...).Error; e != nil {
			t.Fatal(e)
		}
	}
	exec("CREATE TABLE virtual_key_node_bindings(external_vk_id,virtual_key_id); INSERT INTO virtual_key_node_bindings VALUES('ext',4); CREATE TABLE virtual_keys(id,alias,team_id,user_id); INSERT INTO virtual_keys VALUES(4,'alias',2,3); CREATE TABLE teams(id,name); INSERT INTO teams VALUES(2,'group'); CREATE TABLE users(id,username); INSERT INTO users VALUES(3,'alice'); CREATE TABLE gateway_nodes(id,is_active,health_status)")
	logs := Logs{Control: db, Store: db, Writer: db}
	q := url.Values{}
	read := func(op string) M {
		v, e := logs.Read(t.Context(), op, q, httptest.NewRecorder())
		if e != nil {
			t.Fatal(e)
		}
		return v.(M)
	}
	if n, err := logs.PruneLogBodies(t.Context(), 14); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	if read("logs")["total"] != int64(0) {
		t.Fatal("missing logs")
	}
	exec("CREATE TABLE logs(id text,timestamp datetime,provider text,model text,status text,virtual_key_id text,virtual_key_name text,team_name text,stream boolean,latency real,cost real,prompt_tokens integer,cached_read_tokens integer,completion_tokens integer,total_tokens integer,content_summary text,tool_call_names text)")
	exec("INSERT INTO logs VALUES('x',?,'up','m','error','ext','','',false,20,1.5,100,40,30,0,'sk-123456789','tool')", time.Now().Add(-time.Minute))
	q.Set("teamId", "2")
	q.Set("keyId", "4")
	row := read("logs")["items"].([]M)[0]
	if row["inputTokens"] != int64(60) || row["cachedTokens"] != int64(40) || row["outputTokens"] != int64(30) || row["cacheHitRate"] != 0.4 || row["totalTokens"] != int64(130) || row["userName"] != "alice" || row["teamName"] != "group" || strings.Contains(fmt.Sprint(row), "123456789") {
		t.Fatal(row)
	}
	for _, col := range strings.Fields("input_history responses_input_history output_message responses_output tools tool_calls error_details raw_request raw_response") {
		exec("ALTER TABLE logs ADD COLUMN " + col + " text")
	}
	exec("UPDATE logs SET input_history=?,raw_response=?,error_details=?", `[{"role":"system","content":"中文"},{"role":"user","content":"Bearer abcdefghijklm"}]`, `data: {"choices":[{"delta":{"content":"hi"}}]}`, "policy_rate_limited")
	summary := "sk-123456789 " + strings.Repeat("测🚀", 3000)
	exec("UPDATE logs SET content_summary=?", summary)
	if got := read("logs")["items"].([]M)[0]["contentSummary"]; got != short("[REDACTED] "+strings.Repeat("测🚀", 3000), 300) {
		t.Fatal(got)
	}
	v := read("detail/x")
	if v["contentSummary"] != "[REDACTED] "+strings.Repeat("测🚀", 3000) || len(v["messages"].([]any)) != 1 {
		t.Fatal("detail truncated")
	}
	if strings.Contains(fmt.Sprint(v), "abcdefghijklm") || v["systemBlocks"].([]M)[0]["charLength"] != 2 || v["responseMessage"].(M)["content"] != "hi" {
		t.Fatal(v)
	}
	q.Set("redact", "false")
	plain := read("detail/x")
	if !strings.Contains(fmt.Sprint(plain), "abcdefghijklm") || plain["messageFingerprint"] != v["messageFingerprint"] {
		t.Fatal(plain)
	}
	if m := read("overview")["summary"].(M); m["rateLimited429Requests"] != int64(1) || m["totalCostUsd"] != 1.5 {
		t.Fatal(m)
	}
	if len(read("timeseries")["points"].([]M)) != 1 || read("breakdown")["items"].([]M)[0]["label"] != "alias" {
		t.Fatal("aggregation")
	}
	for _, format := range []string{"ndjson", "csv"} {
		q.Set("format", format)
		w := httptest.NewRecorder()
		_, e := logs.Read(t.Context(), "export", q, w)
		if e != nil || !strings.Contains(w.Body.String(), v["messageFingerprint"].(string)) || !strings.Contains(w.Body.String(), "alias") || format == "ndjson" && !json.Valid(w.Body.Bytes()) {
			t.Fatal(w.Body.String(), e)
		}
	}

	t.Run("retention", func(t *testing.T) {
		now := time.Now().UTC()
		q.Set("startTime", now.AddDate(0, 0, -20).Format(time.RFC3339))
		q.Set("endTime", now.Format(time.RFC3339))
		defer q.Del("startTime")
		defer q.Del("endTime")
		exec("ALTER TABLE logs ADD COLUMN upstream_latency real; ALTER TABLE logs ADD COLUMN overhead_latency real")
		exec(`WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i<201)
 INSERT INTO logs SELECT CAST(i AS text),?,'up','m','error','ext','vk','team',true,20,1.5,100,40,30,130,?,'tool',
 'a','b','c','d','e','f','HTTP 429','g','h',18,2 FROM seq`, now.AddDate(0, 0, -15), strings.Repeat("测", 301))
		exec("UPDATE logs SET input_history=NULL,responses_input_history=NULL,output_message=NULL,responses_output=NULL,tools=NULL,tool_calls=NULL,raw_request=NULL,raw_response=NULL WHERE id='201'")
		snapshot := func() []any {
			var metadata []map[string]any
			if err := db.Table("logs").Select(light + ",upstream_latency,overhead_latency,tool_call_names,error_details").Order("id").Find(&metadata).Error; err != nil {
				t.Fatal(err)
			}
			return []any{metadata, read("overview"), read("timeseries"), read("breakdown"), read("detail/x")}
		}
		before := snapshot()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := logs.PruneLogBodies(ctx, 14); err != context.Canceled {
			t.Fatal(err)
		}
		if n, err := (Logs{Store: db}).PruneLogBodies(t.Context(), 14); n != 0 || err != nil {
			t.Fatal(n, err)
		}
		for _, tc := range []struct {
			days int
			want int64
		}{{0, 0}, {14, 201}, {14, 0}} {
			if n, err := logs.PruneLogBodies(t.Context(), tc.days); n != tc.want || err != nil {
				t.Fatal(tc, n, err)
			}
		}
		if !reflect.DeepEqual(before, snapshot()) {
			t.Fatal("metadata, analytics or recent detail changed")
		}
		var count int64
		err := db.Table("logs").Where(`id <> 'x' AND input_history='' AND responses_input_history='' AND output_message='' AND responses_output='' AND tools='' AND tool_calls='' AND raw_request='' AND raw_response='' AND content_summary=?`, strings.Repeat("测", 300)).Count(&count).Error
		if err != nil || count != 201 {
			t.Fatal(count, err)
		}
	})
	exec("CREATE TABLE providers(id integer,name text); INSERT INTO providers VALUES(1,'other'),(2,'UP')")
	exec(`CREATE TABLE models(id integer,provider_id integer,model_key text,upstream_model text,input_price_per_1m real,cached_price_per_1m real,output_price_per_1m real,is_active boolean);
 INSERT INTO models VALUES (1,1,'m','outside',10,0,0,true),(2,2,'alias','m',5,0,0,true),(3,2,'M','Real',2,0.04,8,true),(4,1,'real','unused',30,0,0,false)`)
	for _, tc := range []struct {
		provider, model string
		want            float64
	}{
		{"up", "m", 2}, {"Up", "REAL", 2}, {"other", "UP/m", 2}, {"", "up/REAL", 2}, {"unknown", "m", 10}, {"unknown", "outside", 10}, {"unknown", "missing", 0},
	} {
		x := record{Provider: tc.provider, Model: tc.model, PromptTokens: 1_000_000}
		if got := resolveCost(x, loadPrices(db)); got != tc.want {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
	for _, tc := range []struct {
		name   string
		stored any
		want   float64
	}{
		{"explicit", 1.5, 1.5}, {"zero", 0, 0.0003616}, {"null", nil, 0.0003616},
	} {
		exec("UPDATE logs SET cost=?", tc.stored)
		assertCost := func(path string, got any) {
			if got != tc.want {
				t.Errorf("%s %s: got %v, want %v", tc.name, path, got, tc.want)
			}
		}
		assertCost("logs", read("logs")["items"].([]M)[0]["costUsd"])
		assertCost("detail", read("detail/x")["costUsd"])
		overview := read("overview")
		assertCost("summary", overview["summary"].(M)["totalCostUsd"])
		for _, group := range []string{"topKeys", "modelDistribution", "teamDistribution"} {
			assertCost(group, overview[group].([]M)[0]["costUsd"])
		}
		assertCost("timeseries", read("timeseries")["points"].([]M)[0]["costUsd"])
		assertCost("breakdown", read("breakdown")["items"].([]M)[0]["costUsd"])
		for _, format := range []string{"ndjson", "csv"} {
			w := httptest.NewRecorder()
			q.Set("format", format)
			if _, err := logs.Read(t.Context(), "export", q, w); err != nil {
				t.Fatal(err)
			}
			if format == "csv" {
				rows, err := csv.NewReader(w.Body).ReadAll()
				if err != nil || len(rows) != 2 || rows[0][14] != "cost_usd" {
					t.Fatal(rows, err)
				}
				cost, err := strconv.ParseFloat(rows[1][14], 64)
				if err != nil {
					t.Fatal(err)
				}
				assertCost(format, cost)
			} else {
				var item M
				if err := json.Unmarshal(w.Body.Bytes(), &item); err != nil {
					t.Fatal(err)
				}
				assertCost(format, item["cost_usd"])
			}
		}
	}
}
func TestDelay(t *testing.T) {
	for i, want := range []int{15, 30, 60, 120, 300, 300, 300, 300} {
		if delay(int64(i+1)) != time.Duration(want)*time.Second {
			t.Fatal(i)
		}
	}
}
