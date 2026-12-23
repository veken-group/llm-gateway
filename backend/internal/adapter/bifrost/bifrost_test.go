package bifrost

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/llm-gateway/backend/internal/adapter"
	. "github.com/llm-gateway/backend/internal/domain"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
)

func TestContract(t *testing.T) {
	pass := rand.Text()
	ctx := t.Context()
	var seen sync.Map
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+base64.StdEncoding.EncodeToString([]byte("admin:"+pass)) {
			t.Error("auth")
		}
		var b M
		json.NewDecoder(r.Body).Decode(&b)
		route := r.Method + " " + r.URL.Path
		seen.Store(route, true)
		switch route {
		case "POST /api/providers", "PUT /api/providers/up":
			if _, ok := b["keys"]; ok || b["network_config"].(M)["base_url"] != "http://mock" {
				t.Error(b)
			}
			if r.Method == "POST" {
				if cfg, ok := b["custom_provider_config"].(M); ok && cfg["base_provider_type"] == "cohere" {
					ov, _ := cfg["request_path_overrides"].(M)
					if ov["rerank"] != "/v1/rerank" {
						t.Error(cfg)
					}
					return
				}
				w.WriteHeader(409)
			}
		case "GET /api/providers/rr/keys":
			fmt.Fprint(w, `{"keys":[]}`)
		case "POST /api/providers/rr/keys":
			aliases, ok := b["aliases"].(M)
			if b["name"] != "rr-primary-key" || !ok || len(aliases) != 0 {
				t.Error(b)
			}
		case "GET /api/providers/up/keys":
			fmt.Fprint(w, `{"keys":[{"id":"k","name":"up-primary-key","value":{"value":"redacted","from_env":false}}]}`)
		case "PUT /api/providers/up/keys/k":
			aliases, ok := b["aliases"].(M)
			if b["name"] != "up-primary-key" || fmt.Sprint(b["models"]) != "[*]" || b["weight"] != 1.0 || b["enabled"] != true || !ok || aliases["auto"] != "deepseek-v4.1-flash-1214" {
				t.Error(b)
			}
		case "POST " + teams:
			w.WriteHeader(409)
		case "GET " + teams:
			fmt.Fprint(w, `{"teams":[{"id":"t","name":"Team"}]}`)
		case "PUT " + teams + "/t":
		case "POST " + keys, "PUT " + keys + "/id":
			a := b["provider_configs"].([]any)
			if b["allow_all_providers"] != false || b["disable_content_logging"] != false {
				t.Error(b)
			}
			if r.Method == "POST" {
				v := a[0].(M)
				if fmt.Sprint(v["key_ids"]) != "[*]" || fmt.Sprint(v["allowed_models"]) != "[a b]" || v["provider"] != "up" {
					t.Error(v)
				}
			} else if len(a) != 0 {
				t.Error(a)
			}
			fmt.Fprint(w, `{"virtual_key":{"id":"id","value":"sk-bf-new"}}`)
		case "POST " + keys + "/id/rotate":
			fmt.Fprint(w, `{"virtual_key":{"id":"id","value":"sk-bf-rotated"}}`)
		case "DELETE " + keys + "/id":
			w.WriteHeader(404)
		default:
			t.Error(route)
		}
	}))
	defer srv.Close()
	a := New(GatewayNode{BaseUrl: srv.URL, AdminUsername: "admin"}, pass)
	if e := a.SyncProvider(ctx, Provider{Name: "up", ProviderType: "custom", BaseUrl: "http://mock/v1"}, rand.Text(), map[string]string{"auto": "deepseek-v4.1-flash-1214"}); e != nil {
		t.Fatal(e)
	}
	if e := a.SyncProvider(ctx, Provider{Name: "rr", ProviderType: "custom", BaseProviderType: "cohere", BaseUrl: "http://mock/v1"}, rand.Text(), nil); e != nil {
		t.Fatal(e)
	}
	if id, e := a.SyncTeam(ctx, Team{Name: "Team"}, ""); e != nil || id != "t" {
		t.Fatal(id, e)
	}
	if v, e := a.CreateVirtualKey(ctx, adapter.Policy{Models: []string{"up/a", "up/A", "up/b"}}); e != nil || v.Value != "sk-bf-new" {
		t.Fatal(e)
	}
	if e := a.UpdateVirtualKey(ctx, "id", adapter.Policy{}); e != nil {
		t.Fatal(e)
	}
	if v, e := a.RotateVirtualKey(ctx, "id"); e != nil || v.Value != "sk-bf-rotated" {
		t.Fatal(e)
	}
	if e := a.DeleteVirtualKey(ctx, "id"); e != nil {
		t.Fatal(e)
	}
	for _, r := range []string{"PUT /api/providers/up", "PUT /api/providers/up/keys/k", "POST /api/providers/rr/keys", "PUT " + teams + "/t"} {
		if _, ok := seen.Load(r); !ok {
			t.Fatal(r)
		}
	}
}

func TestSyncProviderPricing(t *testing.T) {
	const path = "/api/governance/pricing-overrides"
	var calls sync.Map
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		if _, dup := calls.LoadOrStore(key, true); dup {
			t.Errorf("duplicate %s", key)
		}
		switch key {
		case "GET " + path:
			fmt.Fprint(w, `{"pricing_overrides":[
 {"id":"1","name":"llm-gateway:up:m"},
 {"id":"2","name":"llm-gateway:up:off"},
 {"id":"3","name":"llm-gateway:up:free"},
 {"id":"4","name":"llm-gateway:up:gone"},
 {"id":"5","name":"manual"},
 {"id":"7","name":"closeai:up:new"},
 {"id":"8","name":"closeai:up:m"},
 {"id":"10","name":"closeai:up:new"},
 {"id":"9","name":"closeai:up2:m"},
 {"id":"6","name":"llm-gateway:up2:m"}]}`)
		case "DELETE " + path + "/2", "DELETE " + path + "/3", "DELETE " + path + "/7", "DELETE " + path + "/8", "DELETE " + path + "/10":
		case "DELETE " + path + "/4":
			w.WriteHeader(404)
		case "POST " + path, "PUT " + path + "/1":
			model := "m"
			if r.Method == "POST" {
				model = "new"
			}
			var got M
			if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
				t.Error(err)
			}
			want := M{"name": "llm-gateway:up:" + model, "scope_kind": "provider", "provider_id": "up", "match_type": "exact", "pattern": model,
				"request_types": []any{"chat_completion", "responses", "embedding", "rerank"},
				"patch":         M{"input_cost_per_token": 2e-6, "cache_read_input_token_cost": 4e-8, "output_cost_per_token": 8e-6}}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s: got %#v", key, got)
			}
			if r.Method == "POST" {
				w.WriteHeader(201)
			}
		default:
			t.Errorf("unexpected %s", key)
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	a := New(GatewayNode{BaseUrl: srv.URL}, "")
	models := []Model{
		{ModelKey: "m", IsActive: true, InputPricePer1m: 2, CachedPricePer1m: 0.04, OutputPricePer1m: 8},
		{ModelKey: "new", IsActive: true, InputPricePer1m: 2, CachedPricePer1m: 0.04, OutputPricePer1m: 8},
		{ModelKey: "free", IsActive: true}, {ModelKey: "off", InputPricePer1m: 2},
	}
	if err := a.SyncProviderPricing(t.Context(), Provider{Name: "up"}, models); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"GET " + path, "POST " + path, "PUT " + path + "/1", "DELETE " + path + "/2", "DELETE " + path + "/3", "DELETE " + path + "/7", "DELETE " + path + "/8", "DELETE " + path + "/10", "DELETE " + path + "/4"} {
		if _, ok := calls.Load(key); !ok {
			t.Errorf("missing %s", key)
		}
	}
}

func TestPricingEndpointErrors(t *testing.T) {
	for _, status := range []int{404, 500} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" {
				t.Errorf("unexpected %s", r.Method)
			}
			w.WriteHeader(status)
		}))
		a := New(GatewayNode{BaseUrl: srv.URL}, "")
		err := a.SyncProviderPricing(t.Context(), Provider{Name: "up"}, []Model{{ModelKey: "m", IsActive: true, OutputPricePer1m: 1}})
		srv.Close()
		if (err == nil) != (status == 404) {
			t.Errorf("status %d: %v", status, err)
		}
	}
}

func TestVirtualKeyMetadata(t *testing.T) {
	team := int64(3)
	got := body(adapter.Policy{Key: VirtualKey{Id: 1, UserId: 2, TeamId: &team}})["metadata"]
	if !reflect.DeepEqual(got, M{"llm_gateway_key_id": "1", "llm_gateway_user_id": "2", "llm_gateway_team_id": "3"}) {
		t.Fatalf("metadata: %#v", got)
	}
}
