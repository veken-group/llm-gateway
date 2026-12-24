package service

import (
	"encoding/json"
	"errors"
	"github.com/llm-gateway/logcas"
	"math"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/llm-gateway/backend/internal/crypto"
	. "github.com/llm-gateway/backend/internal/domain"
	"gorm.io/gorm"
)

func TestBudgetWindow(t *testing.T) {
	anchor := time.Date(2026, 1, 31, 1, 2, 3, 0, time.UTC)
	for reset, h := range map[string]time.Duration{"1s": time.Second, "2m": 2 * time.Minute, "3h": 3 * time.Hour, "1d": 24 * time.Hour, "2w": 336 * time.Hour, "1M": 720 * time.Hour, "": 720 * time.Hour, "1Y": 8760 * time.Hour} {
		start, next, e := budgetWindow(anchor, anchor.Add(2*h), reset)
		if e != nil || !start.Equal(anchor.Add(2*h)) || !next.Equal(anchor.Add(3*h)) {
			t.Fatal(reset, start, next, e)
		}
	}
	if _, _, e := budgetWindow(anchor, anchor, "0d"); e == nil {
		t.Fatal("zero duration")
	}
}

func TestSeriesGrid(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	if lbl, _, n := seriesGrid(now, now); lbl != "" || n != 0 {
		t.Fatal(lbl, n)
	}
	for _, tc := range []struct {
		span  time.Duration
		label string
		count int
	}{
		{10 * time.Minute, "1m", 10},
		{time.Hour, "5m", 12},
		{24 * time.Hour, "1h", 24},
		{48 * time.Hour, "3h", 16},
		{5 * 24 * time.Hour, "6h", 20},
		{30 * 24 * time.Hour, "1d", 30},
		{90 * 24 * time.Hour, "4d", 23},
	} {
		lbl, _, n := seriesGrid(now.Add(-tc.span), now)
		if lbl != tc.label || n != tc.count {
			t.Fatalf("span %v: got %s (%d), want %s (%d)", tc.span, lbl, n, tc.label, tc.count)
		}
	}
}

func TestSelfBudget(t *testing.T) {
	// Freeze the rolling windows so the entire budget response can be compared.
	synctest.Test(t, testSelfBudget)
}
func testSelfBudget(t *testing.T) {
	db, e := gorm.Open(sqlite.Open(":memory:"))
	if e != nil {
		t.Fatal(e)
	}
	pool, _ := db.DB()
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	exec := func(sql string, args ...any) {
		t.Helper()
		if e := db.Exec(sql, args...).Error; e != nil {
			t.Fatal(e)
		}
	}
	const raw = "sk-bf-secret-key-for-testing"
	logs := Logs{Control: db, Store: db, Writer: db}
	now := time.Now().UTC().Truncate(time.Second)
	anchor := now.Add(-48 * time.Hour)
	exec("CREATE TABLE users(id integer,username text,display_name text); INSERT INTO users VALUES(1,'alice','Alice'); CREATE TABLE gateway_nodes(id integer,is_primary boolean); INSERT INTO gateway_nodes VALUES(1,false),(2,true); CREATE TABLE virtual_key_node_bindings(virtual_key_id integer,gateway_node_id integer,external_vk_id text); INSERT INTO virtual_key_node_bindings VALUES(1,1,'backup'),(1,2,'ext'),(2,2,'other'),(3,2,'revoked')")
	exec("CREATE TABLE virtual_keys(id integer,user_id integer,team_id integer,alias text,key_hash text,key_enc text,is_active boolean,revoked_at datetime,budget_usd real,budget_reset_duration text,created_at datetime,tpm_limit integer,rpm_limit integer)")
	exec("INSERT INTO virtual_keys VALUES(1,1,NULL,'mine',?,'encrypted',true,NULL,10,'',?,NULL,NULL)", crypto.Hash(raw), anchor)
	exec("INSERT INTO virtual_keys VALUES(2,1,7,'other',?,'',false,NULL,NULL,'',?,NULL,NULL),(3,1,7,'revoked',?,'',true,?,NULL,'',?,NULL,NULL)", crypto.Hash("disabled"), anchor, crypto.Hash("revoked"), now, anchor)
	for _, v := range []string{" ", "wrong", "sk-bf-...abcd", "disabled", "revoked"} {
		if _, e := logs.SelfBudget(t.Context(), v); !errors.Is(e, ErrInvalidVirtualKey) {
			t.Fatal(v, e)
		}
	}
	read := func() M {
		t.Helper()
		v, e := logs.SelfBudget(t.Context(), " "+raw+" ")
		if e != nil {
			t.Fatal(e)
		}
		encoded, e := json.Marshal(v)
		if e != nil || strings.Contains(string(encoded), raw) || strings.Contains(string(encoded), crypto.Hash(raw)) || strings.Contains(string(encoded), "encrypted") {
			t.Fatal("unsafe response", e)
		}
		return v
	}
	expect := func(scope, source string, spent float64, remaining any) M {
		t.Helper()
		v := read()
		b := v["effective"].(M)
		if b["limitingScope"] != scope || b["source"] != source || b["spent"] != spent || b["remaining"] != remaining {
			t.Fatal(v)
		}
		return v
	}
	unavail := expect("key", "unavailable", 0, 10.)
	if unavail["team"] != nil {
		t.Fatal("unexpected team")
	}
	if len(unavail["usage"].(M)["last24h"].(M)["series"].([]M)) != 0 || len(unavail["usage"].(M)["period"].(M)["series"].([]M)) != 0 {
		t.Fatal("expected empty series when logs unavailable")
	}
	logs.Store = nil
	expect("key", "unavailable", 0, 10.)
	logs.Store = db
	exec("CREATE TABLE providers(id,name); INSERT INTO providers VALUES(1,'up'); CREATE TABLE models(id,provider_id,model_key,upstream_model,input_price_per_1m,cached_price_per_1m,output_price_per_1m,is_active); INSERT INTO models VALUES(1,1,'m','',2,1,4,true)")
	exec("CREATE TABLE logs(timestamp datetime,virtual_key_id text,provider text,model text,status text,latency real,prompt_tokens integer,cached_read_tokens integer,completion_tokens integer,total_tokens integer,cost real,error_details text)")
	exec("INSERT INTO logs VALUES(?,'ext','up','m','success',1200,1000000,500000,125000,0,0,''),(?,'backup','up','m','error',400,0,0,0,0,1,'HTTP 429 rate_limit'),(?,'other','','','success',0,0,0,0,0,4,''),(?,'revoked','','','success',0,0,0,0,0,99,''),(?,'ext','','','success',0,0,0,0,0,99,''),(?,'ext','','','success',0,0,0,0,0,99,'')", now.Add(-2*time.Hour), anchor, now.Add(-time.Hour), now.Add(-time.Hour), anchor.Add(-time.Second), now.Add(time.Hour))
	usage := expect("key", "logs", 3, 7.)["usage"].(M)
	recent := usage["last24h"].(M)
	if recent["requests"] != int64(1) || recent["successRequests"] != int64(1) || recent["errorRequests"] != int64(0) || recent["rateLimited429"] != int64(0) ||
		recent["inputTokens"] != int64(500000) || recent["cachedTokens"] != int64(500000) || recent["outputTokens"] != int64(125000) || recent["totalTokens"] != int64(1125000) ||
		recent["cost"] != 2. || recent["cacheHitRate"] != 0.5 || recent["avgLatencyMs"] != 1200. || recent["p95LatencyMs"] != 1200. || recent["interval"] != "1h" ||
		math.Abs(recent["avgRpm"].(float64)-1./1440.) > 1e-6 || math.Abs(recent["avgTpm"].(float64)-1125000./1440.) > 1e-3 {
		t.Fatal(recent)
	}
	recentSeries := recent["series"].([]M)
	if len(recentSeries) != 24 {
		t.Fatalf("expected 24 hourly buckets, got %d", len(recentSeries))
	}
	var sumReqs, sumToks int64
	var sumCost float64
	for _, pt := range recentSeries {
		sumReqs += pt["requests"].(int64)
		sumToks += pt["totalTokens"].(int64)
		sumCost += pt["cost"].(float64)
	}
	if sumReqs != 1 || sumToks != 1125000 || sumCost != 2. {
		t.Fatalf("last24h series mismatch: %d %d %f", sumReqs, sumToks, sumCost)
	}
	period := usage["period"].(M)
	if period["requests"] != int64(2) || period["successRequests"] != int64(1) || period["errorRequests"] != int64(1) || period["rateLimited429"] != int64(1) ||
		period["cost"] != 3. || period["avgLatencyMs"] != 800. || period["p95LatencyMs"] != 1200. || period["interval"] != "3h" {
		t.Fatal(period)
	}
	periodSeries := period["series"].([]M)
	if len(periodSeries) != 16 && len(periodSeries) != 17 {
		t.Fatalf("expected ~16 3h buckets for 48h span, got %d", len(periodSeries))
	}
	sumReqs, sumToks, sumCost = 0, 0, 0
	for _, pt := range periodSeries {
		sumReqs += pt["requests"].(int64)
		sumToks += pt["totalTokens"].(int64)
		sumCost += pt["cost"].(float64)
	}
	if sumReqs != 2 || sumToks != 1125000 || sumCost != 3. {
		t.Fatalf("period series mismatch: %d %d %f", sumReqs, sumToks, sumCost)
	}
	for _, col := range strings.Fields("id input_history responses_input_history output_message responses_output tools tool_calls raw_request raw_response content_summary") {
		exec("ALTER TABLE logs ADD COLUMN " + col + " text")
	}
	exec("UPDATE logs SET id=CAST(rowid AS text), raw_request='payload'")
	before := read()
	logs.CAS, e = logcas.NewFromConfig(logcas.Config{Dir: t.TempDir(), InlineThresholdBytes: 1})
	if e != nil {
		t.Fatal(e)
	}
	defer logs.CAS.Close()
	if stats, err := logs.BackfillCAS(t.Context(), 0); err != nil || stats.Rows == 0 || !reflect.DeepEqual(before, read()) {
		t.Fatal("SelfBudget changed during backfill", stats, err)
	}
	if n, err := logs.PruneLogBodies(t.Context(), 1); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if !reflect.DeepEqual(before, read()) {
		t.Fatal("SelfBudget changed after pruning")
	}
	exec("CREATE TABLE governance_budgets(virtual_key_id text,team_id text,max_limit real,reset_duration text,last_reset datetime,current_usage real,created_at datetime)")
	exec("INSERT INTO governance_budgets VALUES('backup',NULL,10,'1d',?,9,?),('ext',NULL,10,'1d',?,6,?)", now, now, anchor, anchor)
	b := expect("key", "bifrost", 0, 10.)["effective"].(M)
	if !b["windowStart"].(time.Time).Equal(now) || !b["nextResetAt"].(time.Time).Equal(now.Add(24*time.Hour)) {
		t.Fatal(b)
	}
	exec("UPDATE governance_budgets SET created_at=NULL,last_reset=? WHERE virtual_key_id='ext'", now.Add(-3*time.Hour))
	expect("key", "bifrost", 6, 4.)
	exec("UPDATE governance_budgets SET current_usage=0")
	expect("key", "logs", 2, 8.)
	exec("CREATE TABLE teams(id integer,name text,code text,budget_usd real,budget_reset_duration text,created_at datetime); CREATE TABLE team_node_bindings(team_id integer,gateway_node_id integer,external_team_id text); INSERT INTO team_node_bindings VALUES(7,2,'group'); UPDATE virtual_keys SET team_id=7")
	exec("INSERT INTO teams VALUES(7,'Team','rd',9,'1M',?)", anchor)
	expect("team", "logs", 7, 2.)
	exec("INSERT INTO governance_budgets VALUES(NULL,'group',9,'1M',?,1,?)", anchor, anchor)
	expect("key", "logs", 2, 8.)
	exec("UPDATE governance_budgets SET current_usage=12 WHERE virtual_key_id='ext'")
	b = expect("key", "bifrost", 12, 0.)["effective"].(M)
	if b["exceeded"] != true || b["utilization"] != 1.2 {
		t.Fatal(b)
	}
	exec("UPDATE virtual_keys SET budget_usd=NULL")
	expect("team", "bifrost", 1, 8.)
	exec("UPDATE teams SET budget_usd=NULL")
	b = expect("none", "bifrost", 12, nil)["effective"].(M)
	if b["unlimited"] != true || b["limit"] != nil || b["utilization"] != nil || b["exceeded"] != false {
		t.Fatal(b)
	}
	exec("UPDATE virtual_keys SET budget_usd=0")
	if expect("key", "bifrost", 12, 0.)["effective"].(M)["utilization"] != 1. {
		t.Fatal("zero limit")
	}
	exec("DELETE FROM logs; UPDATE governance_budgets SET current_usage=0")
	b = expect("key", "bifrost", 0, 0.)["effective"].(M)
	if b["utilization"] != 0. || b["exceeded"] != true {
		t.Fatal(b)
	}
}
