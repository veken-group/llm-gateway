package bifrost

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	. "github.com/llm-gateway/backend/internal/adapter"
	. "github.com/llm-gateway/backend/internal/domain"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type BifrostAdapter struct{ base, auth string }

func New(n GatewayNode, pass string) GatewayAdapter {
	a := &BifrostAdapter{base: strings.TrimRight(n.BaseUrl, "/")}
	if n.AdminUsername != "" && pass != "" {
		a.auth = "Bearer " + base64.StdEncoding.EncodeToString([]byte(n.AdminUsername+":"+pass))
	}
	return a
}

var client = &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type statusError struct {
	code int
	body string
}

func (s statusError) Error() string {
	if s.body != "" {
		return fmt.Sprintf("Bifrost HTTP %d: %s", s.code, s.body)
	}
	return fmt.Sprintf("Bifrost HTTP %d", s.code)
}
func isStatus(err error, code int) bool {
	var s statusError
	return errors.As(err, &s) && s.code == code
}
func (a *BifrostAdapter) call(c context.Context, m, path string, in, out any) error {
	var buf bytes.Buffer
	if in != nil {
		if e := json.NewEncoder(&buf).Encode(in); e != nil {
			return e
		}
	}
	r, e := http.NewRequestWithContext(c, m, a.base+path, &buf)
	if e != nil {
		return errors.New("invalid node URL")
	}
	if a.auth != "" && path != "/health" {
		r.Header.Set("Authorization", a.auth)
	}
	r.Header.Set("Content-Type", "application/json")
	res, e := client.Do(r)
	if e != nil {
		return errors.New("gateway unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		var raw bytes.Buffer
		_, _ = raw.ReadFrom(http.MaxBytesReader(nil, res.Body, 512))
		return statusError{code: res.StatusCode, body: strings.TrimSpace(raw.String())}
	}
	if out != nil {
		if json.NewDecoder(res.Body).Decode(out) != nil {
			return errors.New("invalid gateway response")
		}
	}
	return nil
}
func (a *BifrostAdapter) HealthCheck(c context.Context) (string, error) {
	var v struct{ Version string }
	if e := a.call(c, "GET", "/health", nil, &v); e != nil {
		return "", e
	}
	if v.Version == "" {
		var ver struct{ Version string }
		if a.call(c, "GET", "/api/version", nil, &ver) == nil {
			v.Version = ver.Version
		}
	}
	return v.Version, nil
}
func (a *BifrostAdapter) SyncProviderPricing(ctx context.Context, p Provider, models []Model) error {
	const path = "/api/governance/pricing-overrides"
	var list struct {
		Overrides []struct{ ID, Name string } `json:"pricing_overrides"`
	}
	if err := a.call(ctx, "GET", path, nil, &list); err != nil {
		if isStatus(err, http.StatusNotFound) {
			return nil
		}
		return err
	}
	prefix := "llm-gateway:" + p.Name + ":"
	legacyPrefix := "closeai:" + p.Name + ":"
	existing := map[string]string{}
	var stale []string
	for _, o := range list.Overrides {
		endpoint := path + "/" + url.PathEscape(o.ID)
		if strings.HasPrefix(o.Name, legacyPrefix) {
			stale = append(stale, endpoint)
		} else if strings.HasPrefix(o.Name, prefix) {
			existing[o.Name] = endpoint
		}
	}
	for _, m := range models {
		if !m.IsActive || (m.InputPricePer1m <= 0 && m.CachedPricePer1m <= 0 && m.OutputPricePer1m <= 0) {
			continue
		}
		name := prefix + m.ModelKey
		body := M{
			"name": name, "scope_kind": "provider", "provider_id": p.Name,
			"match_type": "exact", "pattern": m.ModelKey,
			"request_types": []string{"chat_completion", "responses", "embedding", "rerank"},
			"patch": M{
				"input_cost_per_token":        m.InputPricePer1m / 1_000_000,
				"cache_read_input_token_cost": m.CachedPricePer1m / 1_000_000,
				"output_cost_per_token":       m.OutputPricePer1m / 1_000_000,
			},
		}
		method, target := "POST", path
		if endpoint, ok := existing[name]; ok {
			method, target = "PUT", endpoint
			delete(existing, name)
		}
		if err := a.call(ctx, method, target, body, nil); err != nil {
			return err
		}
	}
	// Keep legacy prices until all replacements have been written successfully.
	for _, endpoint := range existing {
		stale = append(stale, endpoint)
	}
	for _, endpoint := range stale {
		if err := a.call(ctx, "DELETE", endpoint, nil, nil); err != nil && !isStatus(err, http.StatusNotFound) {
			return err
		}
	}
	return nil
}

func (a *BifrostAdapter) SyncProvider(c context.Context, p Provider, secret string, aliases map[string]string) error {
	path := "/api/providers/" + url.PathEscape(p.Name)
	network := M{"default_request_timeout_in_seconds": 60, "max_retries": 1, "allow_private_network": p.AllowPrivateNetwork}
	if p.BaseUrl != "" {
		network["base_url"] = strings.TrimSuffix(strings.TrimRight(p.BaseUrl, "/"), "/v1")
	}
	body := M{
		"provider":                    p.Name,
		"network_config":              network,
		"concurrency_and_buffer_size": M{"concurrency": 1000, "buffer_size": 5000},
	}
	if p.ProviderType == "custom" {
		customCfg := M{"base_provider_type": p.BaseProviderType, "is_key_less": false}
		if p.BaseProviderType == "cohere" {
			customCfg["request_path_overrides"] = M{"rerank": "/v1/rerank"}
		}
		body["custom_provider_config"] = customCfg
	}
	e := a.call(c, "POST", "/api/providers", body, nil)
	if isStatus(e, 409) {
		e = a.call(c, "PUT", path, body, nil)
	}
	if e != nil {
		return e
	}
	path += "/keys"
	var result struct {
		Keys []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"keys"`
	}
	if e = a.call(c, "GET", path, nil, &result); e != nil {
		return e
	}
	keyName := p.Name + "-primary-key"
	if aliases == nil {
		aliases = map[string]string{}
	}
	key := M{"name": keyName, "value": secret, "models": []string{"*"}, "aliases": aliases, "weight": 1.0, "enabled": true}
	for _, k := range result.Keys {
		if (k.Name == keyName || k.Name == "primary-key") && k.ID != "" {
			return a.call(c, "PUT", path+"/"+url.PathEscape(k.ID), key, nil)
		}
	}
	return a.call(c, "POST", path, key, nil)
}

const teams = "/api/governance/teams"
const keys = "/api/governance/virtual-keys"

func (a *BifrostAdapter) ListTeams(c context.Context) ([]Remote, error) {
	var v struct{ Teams []Remote }
	e := a.call(c, "GET", teams, nil, &v)
	return v.Teams, e
}
func (a *BifrostAdapter) ListVirtualKeys(c context.Context) ([]Remote, error) {
	var v struct {
		Keys []Remote `json:"virtual_keys"`
	}
	e := a.call(c, "GET", keys, nil, &v)
	return v.Keys, e
}
func limits(b M, budget *float64, d string, t, r *int64) {
	b["budgets"] = []M{}
	if budget != nil {
		b["budgets"] = []M{{"max_limit": *budget, "reset_duration": d}}
	}
	b["rate_limit"] = nil
	if t != nil || r != nil {
		l := M{}
		if t != nil {
			l["token_max_limit"] = *t
			l["token_reset_duration"] = "1m"
		}
		if r != nil {
			l["request_max_limit"] = *r
			l["request_reset_duration"] = "1m"
		}
		b["rate_limit"] = l
	}
}
func (a *BifrostAdapter) SyncTeam(c context.Context, t Team, id string) (string, error) {
	b := M{"name": t.Name}
	limits(b, t.BudgetUsd, t.BudgetResetDuration, t.TpmLimit, t.RpmLimit)
	update := func(id string) error { return a.call(c, "PUT", teams+"/"+url.PathEscape(id), b, nil) }
	if id != "" {
		if e := update(id); !isStatus(e, 404) {
			return id, e
		}
	}
	var v struct{ Team Remote }
	e := a.call(c, "POST", teams, b, &v)
	if isStatus(e, 409) {
		list, err := a.ListTeams(c)
		if err != nil {
			return "", err
		}
		for _, x := range list {
			if x.Name == t.Name {
				return x.ID, update(x.ID)
			}
		}
	}
	if e == nil && v.Team.ID == "" {
		e = errors.New("missing team id")
	}
	return v.Team.ID, e
}
func body(p Policy) M {
	k := p.Key
	groups := map[string][]string{}
	seen := map[string]map[string]bool{}
	names := []string{}
	for _, full := range p.Models {
		n, m, ok := strings.Cut(full, "/")
		if !ok {
			continue
		}
		if groups[n] == nil {
			names = append(names, n)
			seen[n] = map[string]bool{}
		}
		low := strings.ToLower(m)
		if seen[n][low] {
			continue
		}
		seen[n][low] = true
		groups[n] = append(groups[n], m)
	}
	sort.Strings(names)
	configs := []M{}
	for _, n := range names {
		configs = append(configs, M{"provider": n, "weight": 1.0, "allowed_models": groups[n], "key_ids": []string{"*"}})
	}
	meta := M{"llm_gateway_key_id": fmt.Sprint(k.Id), "llm_gateway_user_id": fmt.Sprint(k.UserId)}
	b := M{"name": k.Alias, "description": k.Description, "team_id": nil, "allow_all_providers": false, "disable_content_logging": false, "provider_configs": configs, "is_active": k.IsActive, "metadata": meta}
	if k.TeamId != nil {
		meta["llm_gateway_team_id"] = fmt.Sprint(*k.TeamId)
		b["team_id"] = p.TeamID
	}
	limits(b, k.BudgetUsd, k.BudgetResetDuration, k.TpmLimit, k.RpmLimit)
	return b
}
func (a *BifrostAdapter) issue(c context.Context, path string, in any) (Remote, error) {
	var v struct {
		Key Remote `json:"virtual_key"`
	}
	e := a.call(c, "POST", path, in, &v)
	if e == nil && (v.Key.ID == "" || v.Key.Value == "") {
		e = errors.New("missing virtual key")
	}
	return v.Key, e
}
func (a *BifrostAdapter) CreateVirtualKey(c context.Context, p Policy) (Remote, error) {
	return a.issue(c, keys, body(p))
}
func (a *BifrostAdapter) RotateVirtualKey(c context.Context, id string) (Remote, error) {
	return a.issue(c, keys+"/"+url.PathEscape(id)+"/rotate", nil)
}
func (a *BifrostAdapter) UpdateVirtualKey(c context.Context, id string, p Policy) error {
	e := a.call(c, "PUT", keys+"/"+url.PathEscape(id), body(p), nil)
	if isStatus(e, 404) {
		return ErrMissing
	}
	return e
}
func (a *BifrostAdapter) DeleteVirtualKey(c context.Context, id string) error {
	e := a.call(c, "DELETE", keys+"/"+url.PathEscape(id), nil, nil)
	if isStatus(e, 404) {
		return nil
	}
	return e
}
