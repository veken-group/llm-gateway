package bifrost

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/closeai/backend/internal/adapter"
	. "github.com/closeai/backend/internal/domain"
	"net/http"
	"net/http/httptest"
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
