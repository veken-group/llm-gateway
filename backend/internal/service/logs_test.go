package service

import (
	"encoding/json"
	"fmt"
	. "github.com/closeai/backend/internal/domain"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"net/http/httptest"
	"net/url"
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
	logs := Logs{db, db}
	q := url.Values{}
	read := func(op string) M {
		v, e := logs.Read(t.Context(), op, q, httptest.NewRecorder())
		if e != nil {
			t.Fatal(e)
		}
		return v.(M)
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
	v := read("detail/x")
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
}
func TestDelay(t *testing.T) {
	for i, want := range []int{15, 30, 60, 120, 300, 300, 300, 300} {
		if delay(int64(i+1)) != time.Duration(want)*time.Second {
			t.Fatal(i)
		}
	}
}
