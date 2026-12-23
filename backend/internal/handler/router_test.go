package handler

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/glebarez/sqlite"
	"github.com/llm-gateway/backend/internal/adapter"
	"github.com/llm-gateway/backend/internal/adapter/mock"
	"github.com/llm-gateway/backend/internal/config"
	. "github.com/llm-gateway/backend/internal/domain"
	"github.com/llm-gateway/backend/internal/service"
	"github.com/llm-gateway/backend/migrations"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type recoveryGateway struct {
	*mock.Gateway
	remote adapter.Remote
}

func (g recoveryGateway) ListVirtualKeys(context.Context) ([]adapter.Remote, error) {
	return []adapter.Remote{g.remote}, nil
}

type fakeLogs struct{ service.Logs }

func (fakeLogs) Ping(context.Context) error { return nil }
func (fakeLogs) Read(_ context.Context, op string, _ url.Values, _ http.ResponseWriter) (any, error) {
	return M{"op": op}, nil
}
func TestSQLite(t *testing.T) {
	d, e := gorm.Open(sqlite.Open(":memory:"))
	if e != nil {
		t.Fatal(e)
	}
	pool, _ := d.DB()
	pool.SetMaxOpenConns(1)
	defer pool.Close()
	files, _ := migrations.Files.ReadDir(".")
	replacer := strings.NewReplacer("BIGSERIAL", "INTEGER", "TIMESTAMPTZ", "DATETIME", "NOW()", "CURRENT_TIMESTAMP", "ADD COLUMN IF NOT EXISTS", "ADD COLUMN")
	if e = d.Exec("PRAGMA foreign_keys=ON;").Error; e != nil {
		t.Fatal(e)
	}
	for _, f := range files {
		b, _ := migrations.Files.ReadFile(f.Name())
		if e = d.Exec(replacer.Replace(string(b))).Error; e != nil {
			t.Fatal(f.Name(), e)
		}
	}
	exercise(t, d)
}
func TestPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_PG")
	if dsn == "" {
		t.Skip("TEST_PG not configured")
	}
	d, e := gorm.Open(postgres.Open(dsn))
	if e != nil {
		t.Fatal(e)
	}
	pool, _ := d.DB()
	pool.SetMaxOpenConns(1)
	defer pool.Close()
	schema := "test_" + strings.ToLower(rand.Text())
	if e = d.Exec("CREATE SCHEMA " + schema).Error; e != nil {
		t.Fatal(e)
	}
	defer d.Exec("DROP SCHEMA " + schema + " CASCADE")
	if e = d.Exec("SET search_path=" + schema).Error; e != nil {
		t.Fatal(e)
	}
	for range 2 {
		if e = migrations.Run(d); e != nil {
			t.Fatal(e)
		}
	}
	exercise(t, d)
}
func exercise(t *testing.T, d *gorm.DB) {
	for k, v := range map[string]string{"ADMIN_USERNAME": "tester", "ADMIN_PASSWORD": rand.Text(), "MASTER_KEY": fmt.Sprintf("%x", []byte(rand.Text() + rand.Text())[:32]), "JWT_ACCESS_SECRET": rand.Text() + rand.Text(), "JWT_REFRESH_SECRET": rand.Text() + rand.Text(), "DB_DSN": "test", "DEFAULT_NODE_NAME": "test", "DEFAULT_NODE_URL": "http://node"} {
		t.Setenv("LLM_GATEWAY_"+k, v)
	}
	c, e := config.Load()
	if e != nil {
		t.Fatal(e)
	}
	if id, e := service.Bootstrap(d, c); e != nil || id != 1 {
		t.Fatal(id, e)
	}
	g := new(mock.Gateway)
	s := &service.Service{DB: d, Box: c.Box, Factory: func(GatewayNode, string) adapter.GatewayAdapter { return g }}
	r, e := New(s, fakeLogs{service.Logs{Control: d, Store: d}}, c, zap.NewNop().Sugar())
	if e != nil {
		t.Fatal(e)
	}
	token := ""
	call := func(method, path, body string, status int) M {
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var v M
		if json.Unmarshal(rec.Body.Bytes(), &v) != nil || rec.Code != status {
			t.Errorf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
			return M{}
		}
		if status != 200 {
			return v["error"].(M)
		}
		data, _ := v["data"].(M)
		return data
	}
	if call("GET", "auth/me", "", 401)["reason"] != "auth.access_token_invalid" {
		t.Fatal("access")
	}
	post := func(p, b string) M { return call("POST", p, b, 200) }
	put := func(p, b string) M { return call("PUT", p, b, 200) }
	a := post("auth/login", fmt.Sprintf(`{"username":"tester","password":%q}`, c.Password))
	old := fmt.Sprintf(`{"refreshToken":%q}`, a["refreshToken"])
	a = post("auth/refresh", old)
	token = a["accessToken"].(string)
	if call("POST", "auth/refresh", old, 401)["reason"] != "auth.refresh_token_invalid" {
		t.Fatal("refresh")
	}
	call("GET", "auth/me", "", 200)
	post("providers", `{"name":"up","displayName":"Up","apiKey":"`+rand.Text()+`"}`)
	for _, m := range []string{"a", "b", "c"} {
		post("models", fmt.Sprintf(`{"providerId":1,"modelKey":%q,"displayName":%q}`, m, m))
	}
	aliasModel := post("models", `{"providerId":1,"modelKey":"auto","displayName":"auto","upstreamModel":"a"}`)
	if g.Aliases["up"]["auto"] != "a" {
		t.Fatalf("expected alias auto->a, got %#v", g.Aliases["up"])
	}
	aliasID := fmt.Sprintf("%.0f", aliasModel["id"].(float64))
	put("models/"+aliasID, `{"isActive":false}`)
	if len(g.Aliases["up"]) != 0 {
		t.Fatalf("expected disabled alias cleared, got %#v", g.Aliases["up"])
	}
	put("models/"+aliasID, `{"isActive":true,"upstreamModel":"b"}`)
	if g.Aliases["up"]["auto"] != "b" {
		t.Fatalf("expected updated alias auto->b, got %#v", g.Aliases["up"])
	}
	call("DELETE", "models/"+aliasID, "", 200)
	if len(g.Aliases["up"]) != 0 {
		t.Fatalf("expected deleted alias cleared, got %#v", g.Aliases["up"])
	}
	post("packages", `{"name":"p","code":"p","modelIds":[1,2]}`)
	post("packages", `{"name":"q","code":"q","modelIds":[3]}`)
	post("teams", `{"name":"t","code":"t","packageIds":[1]}`)
	post("teams", `{"name":"u","code":"u","packageIds":[2]}`)
	post("users", `{"username":"alice","displayName":"Alice","teamId":1}`)
	key := post("keys", `{"userId":1,"teamId":1,"alias":"test","extraModelIds":[2,3]}`)
	plain := key["plaintextKey"].(string)
	if plain == "" {
		t.Fatal(key)
	}
	post("keys", `{"userId":1,"teamId":1,"alias":"other"}`)
	expect := func(id, want string) {
		t.Helper()
		if got := strings.Join(g.Policies[id].Models, ","); got != want {
			t.Fatalf("key %s got %s want %s", id, got, want)
		}
	}
	expect("1", "up/a,up/b,up/c")
	expect("2", "up/a,up/b")
	if post("packages/1/preview-impact", `{"modelIds":[1]}`)["keysRetainingRemovedViaExtra"] != float64(1) {
		t.Fatal("preview")
	}
	put("packages/1/models", `{"modelIds":[1]}`)
	expect("1", "up/a,up/b,up/c")
	expect("2", "up/a")
	post("teams/1/preview-packages", `{"packageIds":[]}`)
	put("teams/1/packages", `{"packageIds":[]}`)
	expect("1", "up/b,up/c")
	expect("2", "")
	put("keys/1", `{"teamId":2}`)
	expect("1", "up/b,up/c")
	put("models/2", `{"isActive":false}`)
	expect("1", "up/c")
	put("providers/1", `{"isActive":false}`)
	expect("1", "")
	put("providers/1", `{"isActive":true}`)
	put("models/2", `{"isActive":true}`)
	expect("1", "up/b,up/c")
	put("keys/1/extra-models", `{"modelIds":[1]}`)
	expect("1", "up/a,up/c")
	post("keys/1/extra-models/2", "")
	call("DELETE", "keys/1/extra-models/1", "", 200)
	expect("1", "up/b,up/c")
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() { post("keys/1/sync", "") })
	}
	wg.Wait()
	expect("1", "up/b,up/c")
	g.Err = errors.New("offline")
	post("keys/1/sync", "")
	g.Err = nil
	d.Exec("UPDATE sync_tasks SET next_retry_at=? WHERE status='retrying'", time.Now().Add(-time.Minute))
	if e = s.Retry(t.Context()); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{"nodes", "providers", "models", "packages", "teams", "users", "keys", "sync-tasks", "logs", "logs/log", "usage/overview", "usage/timeseries", "usage/breakdown"} {
		v := call("GET", path, "", 200)
		if strings.Contains(fmt.Sprint(v), plain) {
			t.Fatal("secret leaked")
		}
	}
	post("nodes/1/health-check", "")
	localKey := g.Policies["1"].Key
	factory := s.Factory
	for _, meta := range []M{
		{"llm_gateway_key_id": "1", "llm_gateway_user_id": localKey.UserId, "closeai_key_id": "99", "closeai_user_id": "99"},
		{"closeai_key_id": "1", "closeai_user_id": fmt.Sprint(localKey.UserId)},
	} {
		if err := d.Exec("UPDATE virtual_key_node_bindings SET external_vk_id='' WHERE virtual_key_id=1 AND gateway_node_id=1").Error; err != nil {
			t.Fatal(err)
		}
		s.Factory = func(GatewayNode, string) adapter.GatewayAdapter {
			return recoveryGateway{g, adapter.Remote{ID: "1", Name: localKey.Alias, Metadata: meta}}
		}
		before := g.Values["1"]
		post("nodes/1/reconcile", "")
		var binding VirtualKeyNodeBinding
		if err := d.Where("virtual_key_id=1 AND gateway_node_id=1").Take(&binding).Error; err != nil || binding.ExternalVkId != "1" || g.Values["1"] != before {
			t.Fatalf("expected recovery without reissuing key for %v: %v", meta, err)
		}
	}
	s.Factory = factory
	g.Policies["1"] = adapter.Policy{Models: []string{"incorrect"}}
	post("nodes/1/reconcile", "")
	expect("1", "up/b,up/c")
	if d.Dialector.Name() == "postgres" {
		if e = d.Exec(`CREATE TABLE logs(id text,timestamp timestamptz,provider text,model text,status text,virtual_key_id text,virtual_key_name text,team_name text,stream boolean,latency float8,cost float8,prompt_tokens int,cached_read_tokens int,completion_tokens int,total_tokens int,content_summary text,tool_call_names text,error_details text,input_history text,responses_input_history text,output_message text,responses_output text,tools text,tool_calls text,raw_request text,raw_response text)`).Error; e != nil {
			t.Fatal(e)
		}
		if e = d.Exec(`INSERT INTO logs(id,timestamp,virtual_key_id,status,error_details,prompt_tokens,cached_read_tokens) VALUES('x',now(),'1','error','429',40,10)`).Error; e != nil {
			t.Fatal(e)
		}
		logs := service.Logs{Control: d, Store: d}
		for _, op := range []string{"logs", "detail/x", "overview", "timeseries", "breakdown", "export"} {
			v, e := logs.Read(t.Context(), op, url.Values{"keyId": {"1"}}, httptest.NewRecorder())
			if e != nil {
				t.Fatal(e)
			}
			if op == "overview" && v.(M)["summary"].(M)["rateLimited429Requests"] != int64(1) {
				t.Fatal(v)
			}
		}
	}
	post("nodes", `{"name":"backup","baseUrl":"http://backup","adminUsername":"admin","adminPassword":"`+rand.Text()+`"}`)
	backup := &mock.Gateway{Err: errors.New("offline")}
	s.Factory = func(n GatewayNode, _ string) adapter.GatewayAdapter {
		if n.Id == 2 {
			return backup
		}
		return g
	}
	if post("keys/1/sync", "")["key"].(M)["syncStatus"] != "partial_failed" {
		t.Fatal("partial failure")
	}
	backup.Err = nil
	tasks := call("GET", "sync-tasks?status=retrying&nodeId=2", "", 200)["items"].([]any)
	if len(tasks) != 1 {
		t.Fatal(tasks)
	}
	post(fmt.Sprintf("sync-tasks/%.0f/retry", tasks[0].(M)["id"]), "")
	if call("GET", "keys/1", "", 200)["syncStatus"] != "synced" {
		t.Fatal("manual retry")
	}

	probe := func(path string, hdrs map[string]string, status int) M {
		req := httptest.NewRequest("GET", path, nil)
		for k, v := range hdrs {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var v M
		if json.Unmarshal(rec.Body.Bytes(), &v) != nil || rec.Code != status {
			t.Fatalf("GET %s: expected %d got %d (%s)", path, status, rec.Code, rec.Body.String())
		}
		return v
	}
	for _, path := range []string{"/api/v1/self/budget", "/v1/self/budget"} {
		for _, tc := range []struct {
			header, value string
			status        int
		}{
			{"Authorization", "Bearer " + plain, 200}, {"x-bf-vk", plain, 200}, {"x-api-key", plain, 200},
			{"", "", 401}, {"Authorization", "Bearer invalid", 401}, {"x-bf-vk", "sk-bf-1234...abcd", 401},
		} {
			req := httptest.NewRequest("GET", path, nil)
			if tc.header != "" {
				req.Header.Set(tc.header, tc.value)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			var body M
			if rec.Code != tc.status || !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") || rec.Header().Get("Pragma") != "no-cache" || rec.Header().Get("X-Content-Type-Options") != "nosniff" || strings.Contains(rec.Body.String(), plain) || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
				t.Fatalf("%s %s: HTTP %d or unsafe response", path, tc.header, rec.Code)
			}
			wrapped := strings.HasPrefix(path, "/api/")
			if tc.status == 401 {
				failure := body["error"].(M)
				if wrapped && failure["reason"] != "key.invalid" || !wrapped && (failure["type"] != "authentication_error" || failure["code"] != "invalid_api_key") {
					t.Fatal(failure)
				}
				continue
			}
			if wrapped {
				body = body["data"].(M)
			}
			wantSource := "unavailable"
			if d.Dialector.Name() == "postgres" {
				wantSource = "logs"
				if body["usage"].(M)["period"].(M)["cachedTokens"] != float64(10) {
					t.Fatal("missing PostgreSQL log")
				}
			}
			if body["key"].(M)["alias"] != "test" || body["effective"].(M)["source"] != wantSource {
				t.Fatal("wrong budget", body["effective"], body["key"].(M)["alias"])
			}
		}
	}
	// Missing, wrong, and masked keys must return 401
	probe("/v1/models", nil, 401)
	probe("/v1/models", map[string]string{"Authorization": "Bearer sk-bf-invalid"}, 401)
	probe("/v1/models", map[string]string{"Authorization": "Bearer sk-bf-1234...abcd"}, 401)
	// All standard header formats must return the key's exact authorized union (up/b, up/c)
	for _, hdrs := range []map[string]string{
		{"Authorization": "Bearer " + plain},
		{"Authorization": "Bearer Bearer " + plain},
		{"Authorization": `Bearer "` + plain + `"`},
		{"Authorization": plain},
		{"x-api-key": plain},
		{"x-bf-vk": plain},
		{"api-key": plain},
	} {
		res := probe("/v1/models", hdrs, 200)
		items := res["data"].([]any)
		if res["object"] != "list" || len(items) != 2 || items[0].(M)["id"] != "up/b" || items[1].(M)["id"] != "up/c" {
			t.Fatalf("unexpected /v1/models response: %#v", res)
		}
	}
	probe("/v1/models/up/b", map[string]string{"Authorization": "Bearer " + plain}, 200)
	probe("/v1/models/up/a", map[string]string{"Authorization": "Bearer " + plain}, 404)
	anth := probe("/anthropic/v1/models", map[string]string{"x-api-key": plain}, 200)
	if anth["has_more"] != false || anth["first_id"] != "up/b" || anth["last_id"] != "up/c" {
		t.Fatalf("unexpected /anthropic/v1/models response: %#v", anth)
	}

	callWith := func(method, path, body string, extra map[string]string, status int) (M, http.Header) {
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		for k, v := range extra {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var v M
		if json.Unmarshal(rec.Body.Bytes(), &v) != nil || rec.Code != status {
			t.Fatalf("%s %s: expected %d got %d (%s)", method, path, status, rec.Code, rec.Body.String())
		}
		if status != 200 {
			return v["error"].(M), rec.Header()
		}
		data, _ := v["data"].(M)
		return data, rec.Header()
	}
	// Step-up reveal must reject missing token and reject normal access JWT replay (403, never 401!)
	if errObj, _ := callWith("POST", "keys/1/reveal", `{}`, nil, 403); errObj["reason"] != "auth.step_up_required" {
		t.Fatalf("expected step_up_required, got %#v", errObj)
	}
	if errObj, _ := callWith("POST", "keys/1/reveal", `{}`, map[string]string{"X-LLM-Gateway-Step-Up-Token": token}, 403); errObj["reason"] != "auth.step_up_required" {
		t.Fatalf("expected access JWT rejected as step-up token, got %#v", errObj)
	}
	// Wrong password returns 403 (not 401) so console session isn't logged out
	if errObj, _ := callWith("POST", "auth/step-up", `{"password":"wrong-password","purpose":"key_reveal"}`, nil, 403); errObj["reason"] != "auth.step_up_invalid_password" {
		t.Fatalf("expected invalid password, got %#v", errObj)
	}
	// Valid password issues short-lived step-up token
	stepRes, stepHdr := callWith("POST", "auth/step-up", fmt.Sprintf(`{"password":%q,"purpose":"key_reveal"}`, c.Password), nil, 200)
	stepToken := stepRes["stepUpToken"].(string)
	if stepToken == "" || !strings.Contains(stepHdr.Get("Cache-Control"), "no-store") {
		t.Fatalf("unexpected step-up response: %#v hdr=%v", stepRes, stepHdr)
	}
	// Reveal key with valid step-up token returns exact plaintext and no-store header
	revRes, revHdr := callWith("POST", "keys/1/reveal", `{"reason":"test copy"}`, map[string]string{"X-LLM-Gateway-Step-Up-Token": stepToken, "X-CloseAI-Step-Up-Token": "invalid"}, 200)
	if revRes["plaintextKey"] != plain || !strings.Contains(revHdr.Get("Cache-Control"), "no-store") {
		t.Fatalf("unexpected reveal response: %#v hdr=%v", revRes, revHdr)
	}
	// Simulate legacy key with empty key_enc: must recover from Bifrost, verify hash, and backfill key_enc
	d.Exec("UPDATE virtual_keys SET key_enc='' WHERE id=1")
	revLegacy, _ := callWith("POST", "keys/1/reveal", `{"reason":"legacy backfill"}`, map[string]string{"X-CloseAI-Step-Up-Token": stepToken}, 200)
	if revLegacy["plaintextKey"] != plain {
		t.Fatalf("expected legacy recovery %q, got %#v", plain, revLegacy)
	}
	var backfilled string
	d.Table("virtual_keys").Where("id=1").Pluck("key_enc", &backfilled)
	if backfilled == "" {
		t.Fatal("expected key_enc to be backfilled after legacy recovery")
	}
	// Revoking step-up session immediately invalidates token server-side
	callWith("POST", "auth/step-up/revoke", `{}`, nil, 200)
	callWith("POST", "keys/1/reveal", `{}`, map[string]string{"X-LLM-Gateway-Step-Up-Token": stepToken}, 403)
	// Re-verify, rotate key, verify reveal returns rotated key
	stepRes2, _ := callWith("POST", "auth/step-up", fmt.Sprintf(`{"password":%q,"purpose":"key_reveal"}`, c.Password), nil, 200)
	stepToken2 := stepRes2["stepUpToken"].(string)

	rotated := post("keys/1/rotate", "")["plaintextKey"].(string)
	if rotated == plain || rotated == "" {
		t.Fatal("rotate")
	}
	revRot, _ := callWith("POST", "keys/1/reveal", `{}`, map[string]string{"X-LLM-Gateway-Step-Up-Token": stepToken2}, 200)
	if revRot["plaintextKey"] != rotated {
		t.Fatalf("expected rotated reveal %q, got %#v", rotated, revRot)
	}
	probe("/v1/models", map[string]string{"Authorization": "Bearer " + plain}, 401)
	probe("/v1/models", map[string]string{"Authorization": "Bearer " + rotated}, 200)
	post("keys/1/revoke", "")
	for _, path := range []string{"/api/v1/self/budget", "/v1/self/budget"} {
		probe(path, map[string]string{"x-api-key": rotated}, 401)
	}
	// Revoking key must cryptographically shred key_enc and reject reveal with 409
	var shredded string
	d.Table("virtual_keys").Where("id=1").Pluck("key_enc", &shredded)
	if shredded != "" {
		t.Fatal("expected key_enc wiped on revoke")
	}
	if errObj, _ := callWith("POST", "keys/1/reveal", `{}`, map[string]string{"X-LLM-Gateway-Step-Up-Token": stepToken2}, 409); errObj["reason"] != "key.revoked" {
		t.Fatalf("expected key.revoked 409, got %#v", errObj)
	}
	// Audit endpoint must list reveal/step-up records and NEVER leak plaintext secrets
	audits, _ := callWith("GET", "audit/key-reveals?page=1&pageSize=50", "", nil, 200)
	if audits["total"].(float64) < 5 || strings.Contains(fmt.Sprint(audits), plain) || strings.Contains(fmt.Sprint(audits), rotated) {
		t.Fatalf("unexpected audits: %#v", audits)
	}
	// Brute-force protection: 5 wrong step-up attempts lock out admin with 429
	for i := range 4 {
		callWith("POST", "auth/step-up", `{"password":"bad","purpose":"key_reveal"}`, nil, 403)
		_ = i
	}
	if errObj, _ := callWith("POST", "auth/step-up", `{"password":"bad","purpose":"key_reveal"}`, nil, 429); errObj["reason"] != "auth.step_up_rate_limited" {
		t.Fatalf("expected 429 on 5th failure, got %#v", errObj)
	}
	// Even correct password is blocked while locked out
	callWith("POST", "auth/step-up", fmt.Sprintf(`{"password":%q,"purpose":"key_reveal"}`, c.Password), nil, 429)

	probe("/v1/models", map[string]string{"Authorization": "Bearer " + rotated}, 401)
	if _, ok := g.Policies["1"]; ok {
		t.Fatal("revoke")
	}
	post("auth/logout", "")
	call("POST", "auth/refresh", fmt.Sprintf(`{"refreshToken":%q}`, a["refreshToken"]), 401)
}
