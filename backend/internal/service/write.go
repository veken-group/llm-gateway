package service

import (
	"context"
	"encoding/json"
	"github.com/llm-gateway/backend/internal/crypto"
	. "github.com/llm-gateway/backend/internal/domain"
	"gorm.io/gorm"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var allowed = map[string]string{
	"nodes":     "name baseUrl adminUsername isPrimary isActive",
	"providers": "name displayName providerType baseProviderType baseUrl allowPrivateNetwork isActive",
	"models":    "providerId modelKey displayName upstreamModel contextWindow inputPricePer1m cachedPricePer1m outputPricePer1m isActive",
	"packages":  "code name description isActive",
	"teams":     "code name description budgetUsd budgetResetDuration tpmLimit rpmLimit isActive",
	"users":     "username displayName email teamId isActive",
	"keys":      "userId teamId alias description budgetUsd budgetResetDuration tpmLimit rpmLimit isActive"}
var required = map[string]string{"nodes": "name baseUrl", "providers": "name displayName apiKey", "models": "providerId modelKey displayName", "packages": "code name modelIds", "teams": "code name", "users": "username displayName", "keys": "userId alias"}
var upper = regexp.MustCompile("[A-Z]")
var providerName = regexp.MustCompile("^[a-zA-Z0-9_-]+$")

func (s *Service) fields(r string, in M, create bool) M {
	out := M{"updated_at": time.Now()}
	if create {
		for _, k := range strings.Fields(required[r]) {
			require(in[k] != nil)
		}
	}
	for _, k := range strings.Fields(allowed[r]) {
		v, ok := in[k]
		if !ok {
			continue
		}
		if !create && (k == "code" || k == "username" || k == "userId" || r == "providers" && k == "name") {
			continue
		}
		col := upper.ReplaceAllStringFunc(k, func(s string) string { return "_" + strings.ToLower(s) })
		col = strings.ReplaceAll(col, "per1m", "per_1m")
		switch k {
		case "teamId", "rpmLimit", "tpmLimit":
			if v != nil {
				v = num(v)
			}
		case "userId", "providerId", "contextWindow":
			v = num(v)
		case "budgetUsd", "inputPricePer1m", "cachedPricePer1m", "outputPricePer1m":
			if v != nil {
				n, ok := v.(json.Number)
				require(ok)
				f, e := n.Float64()
				require(e == nil && f >= 0)
				v = f
			}
		case "isActive", "isPrimary", "allowPrivateNetwork":
			_, ok := v.(bool)
			require(ok)
		default:
			t, ok := v.(string)
			require(ok)
			if strings.Contains(" name displayName username alias modelKey code ", " "+k+" ") {
				require(strings.TrimSpace(t) != "")
			}
			if k == "modelKey" || k == "upstreamModel" {
				t = strings.TrimSpace(t)
				v = t
			}
			if k == "modelKey" {
				require(!strings.ContainsAny(t, "*?"))
			}
			if k == "name" && r == "providers" {
				require(providerName.MatchString(t))
			}
			if k == "baseUrl" && (r == "nodes" || t != "") {
				u, e := url.Parse(t)
				require(e == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && u.RawQuery == "" && u.Fragment == "")
			}
		}
		out[col] = v
	}
	if r == "nodes" {
		if x, ok := in["adminPassword"].(string); ok && x != "" {
			out["admin_password_enc"] = s.Box.Encrypt(x)
		}
	}
	if r == "providers" {
		x, _ := in["apiKey"].(string)
		require(!create || x != "")
		if x != "" {
			out["api_key_enc"] = s.Box.Encrypt(x)
			out["api_key_masked"] = crypto.Mask(x)
		}
	}
	if create && r == "models" && (out["upstream_model"] == nil || out["upstream_model"] == "") {
		out["upstream_model"] = out["model_key"]
	}
	return out
}
func array(v any) []int64 {
	a, ok := v.([]any)
	require(ok)
	out := []int64{}
	for _, x := range a {
		out = append(out, num(x))
	}
	return out
}
func replace(d *gorm.DB, table, left, right string, id int64, list []int64) {
	check(d.Exec("DELETE FROM "+table+" WHERE "+left+"=?", id).Error)
	for _, x := range list {
		check(d.Exec("INSERT INTO "+table+"("+left+","+right+") VALUES(?,?) ON CONFLICT DO NOTHING", id, x).Error)
	}
}
func affected(d *gorm.DB, r string, id int64) []int64 {
	q := d.Table("virtual_keys").Where("revoked_at IS NULL")
	switch r {
	case "packages":
		q = q.Where("team_id IN (SELECT team_id FROM team_packages WHERE package_id=?)", id)
	case "teams":
		q = q.Where("team_id=?", id)
	case "providers", "models":
		filter := "SELECT id FROM models WHERE id=?"
		if r == "providers" {
			filter = "SELECT id FROM models WHERE provider_id=?"
		}
		q = q.Where("id IN (SELECT virtual_key_id FROM key_extra_models WHERE model_id IN ("+filter+")) OR team_id IN (SELECT team_id FROM team_packages JOIN model_package_items USING(package_id) WHERE model_id IN ("+filter+"))", id, id)
	default:
		return nil
	}
	return ids(q, "id")
}
func (s *Service) Do(ctx context.Context, r, method string, id int64, action string, model int64, in M, q url.Values) (result any, err error) {
	defer Guard(&err)
	d := s.DB.WithContext(ctx)
	table := Tables[r]
	require(table != "")
	if id != 0 && count(d.Table(table).Where("id=?", id)) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	if method == "GET" {
		if id == 0 {
			return list(d, r, q), nil
		}
		return dto(d, r, id), nil
	}
	switch action {
	case "preview-impact":
		return PreviewPackageImpact(d, id, array(in["modelIds"])), nil
	case "preview-packages":
		return PreviewTeamPackages(d, id, array(in["packageIds"])), nil
	case "health-check":
		check(s.Probe(ctx, id))
		return dto(d, r, id), nil
	case "reconcile":
		return s.Reconcile(ctx, id)
	case "retry":
		t := one[SyncTask](d, id)
		require(t.Status == "failed" || t.Status == "retrying" || t.Status == "pending")
		for kind, name := range kinds {
			if t.EntityType == name {
				check(d.Model(&t).Updates(M{"status": "pending", "attempts": 0, "next_retry_at": time.Now()}).Error)
				s.sync(d, kind, t.EntityId, t.GatewayNodeId, "manual")
			}
		}
		return dto(d, r, id), nil
	}
	create := id == 0
	del := method == "DELETE" && action == ""
	var keys []int64
	var providerIDs []int64
	addProvider := func(pid int64) {
		if pid <= 0 {
			return
		}
		for _, existing := range providerIDs {
			if existing == pid {
				return
			}
		}
		providerIDs = append(providerIDs, pid)
	}
	check(d.Transaction(func(tx *gorm.DB) error {
		var oldModel Model
		if !create {
			keys = affected(tx, r, id)
			if r == "models" {
				oldModel = one[Model](tx, id)
				addProvider(oldModel.ProviderId)
			}
		}
		if del {
			if kind := kinds[r]; kind != "" {
				check(tx.Exec("DELETE FROM sync_tasks WHERE entity_type=? AND entity_id=?", kind, id).Error)
			}
			return tx.Exec("DELETE FROM "+table+" WHERE id=?", id).Error
		}
		if r == "keys" && !create && one[VirtualKey](tx, id).RevokedAt != nil {
			require(action == "sync" || action == "revoke")
		}
		if action == "" {
			fields := s.fields(r, in, create)
			if r == "models" && !create && fields["upstream_model"] == "" {
				if mk, ok := fields["model_key"].(string); ok && mk != "" {
					fields["upstream_model"] = mk
				} else {
					fields["upstream_model"] = oldModel.ModelKey
				}
			}
			if r == "nodes" && fields["is_primary"] == true {
				check(tx.Exec("UPDATE gateway_nodes SET is_primary=false WHERE is_primary").Error)
			}
			if create {
				cols, args, marks := []string{}, []any{}, []string{}
				for k, v := range fields {
					cols = append(cols, k)
					args = append(args, v)
					marks = append(marks, "?")
				}
				check(tx.Raw("INSERT INTO "+table+" ("+strings.Join(cols, ",")+") VALUES ("+strings.Join(marks, ",")+") RETURNING id", args...).Scan(&id).Error)
			} else {
				check(tx.Table(table).Where("id=?", id).Updates(fields).Error)
			}
			if r == "models" {
				addProvider(one[Model](tx, id).ProviderId)
			}
		}
		switch r {
		case "packages":
			if create || action == "models" {
				replace(tx, "model_package_items", "package_id", "model_id", id, array(in["modelIds"]))
			}
		case "teams":
			if create && in["packageIds"] != nil || action == "packages" {
				replace(tx, "team_packages", "team_id", "package_id", id, array(in["packageIds"]))
			}
		case "keys":
			switch {
			case action == "revoke":
				check(tx.Table(table).Where("id=?", id).Updates(M{"is_active": false, "revoked_at": time.Now(), "key_enc": ""}).Error)
			case create && in["extraModelIds"] != nil:
				replace(tx, "key_extra_models", "virtual_key_id", "model_id", id, array(in["extraModelIds"]))
			case action == "extra-models" && model == 0:
				replace(tx, "key_extra_models", "virtual_key_id", "model_id", id, array(in["modelIds"]))
			case model != 0:
				sql := "INSERT INTO key_extra_models(virtual_key_id,model_id) VALUES(?,?) ON CONFLICT DO NOTHING"
				if method == "DELETE" {
					sql = "DELETE FROM key_extra_models WHERE virtual_key_id=? AND model_id=?"
				}
				check(tx.Exec(sql, id, model).Error)
			}
			keys = []int64{id}
		}
		if len(keys) > 0 {
			check(tx.Table("virtual_keys").Where("id IN ?", keys).Update("sync_status", "pending").Error)
		}
		return nil
	}))
	// Once committed, a client disconnect must not cancel revocation or policy delivery.
	syncCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	d = s.DB.WithContext(syncCtx)
	sum := Summary{Errors: []string{}}
	plain := ""
	if !del && (r == "providers" || r == "teams" && action != "packages") {
		sum, _ = s.sync(d, r, id, 0, action)
	}
	if r == "models" {
		for _, pid := range providerIDs {
			a, _ := s.sync(d, "providers", pid, 0, "")
			sum.add(a)
		}
	}
	for _, kid := range keys {
		a, v := s.sync(d, "keys", kid, 0, action)
		sum.add(a)
		plain = v
	}
	if del {
		return M{"deleted": true}, nil
	}
	v := dto(d, r, id)
	switch r {
	case "providers":
		if action == "sync" {
			return sum, nil
		}
		return M{"provider": v, "syncSummary": sum}, nil
	case "teams":
		out := M{"team": v, "syncSummary": sum}
		if action == "packages" {
			out["affectedKeyCount"] = len(keys)
		}
		return out, nil
	case "packages":
		if !create {
			return M{"package": v, "affectedKeyCount": len(keys), "affectedTeamCount": len(v["assignedTeams"].([]M)), "syncSummary": sum}, nil
		}
	case "keys":
		out := M{"key": v, "syncSummary": sum}
		if create || action == "rotate" {
			out["plaintextKey"] = plain
		}
		return out, nil
	}
	return v, nil
}
