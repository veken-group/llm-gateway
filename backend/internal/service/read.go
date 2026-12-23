package service

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/llm-gateway/backend/internal/adapter"
	"github.com/llm-gateway/backend/internal/crypto"
	. "github.com/llm-gateway/backend/internal/domain"
	"github.com/ronannnn/infra/msg"
	"gorm.io/gorm"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var ErrInvalidVirtualKey = errors.New("invalid virtual key")

type DiscoveredModel struct {
	FullModelName string
	ProviderName  string
	DisplayName   string
	ContextWindow int
	CreatedAt     time.Time
}

type Service struct {
	DB      *gorm.DB
	Box     crypto.Box
	Factory adapter.Factory
	locks   sync.Map
}
type dbFailure struct{ error }

func check(e error) {
	if e != nil {
		panic(dbFailure{e})
	}
}
func Guard(err *error) {
	if r := recover(); r != nil {
		if f, ok := r.(dbFailure); ok {
			*err = f.error
		} else {
			panic(r)
		}
	}
}
func require(ok bool) {
	if !ok {
		check(msg.NewError(msg.RequestFormatError))
	}
}
func one[T any](d *gorm.DB, id int64) T { var v T; check(d.Where("id=?", id).Take(&v).Error); return v }
func all[T any](q *gorm.DB) []T         { a := []T{}; check(q.Find(&a).Error); return a }
func count(q *gorm.DB) int64            { var n int64; check(q.Count(&n).Error); return n }
func object(v any) M {
	b, e := json.Marshal(v)
	check(e)
	m := M{}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	check(dec.Decode(&m))
	return m
}
func ids(q *gorm.DB, col string) []int64 { a := []int64{}; check(q.Pluck(col, &a).Error); return a }
func modelDTO(d *gorm.DB, m Model) M {
	v := object(m)
	p := one[Provider](d, m.ProviderId)
	v["providerName"] = p.Name
	v["providerDisplayName"] = p.DisplayName
	v["fullModelName"] = p.Name + "/" + m.ModelKey
	return v
}
func models(d *gorm.DB, list []int64, active bool) []M {
	q := d.Where("models.id IN ?", list)
	if active {
		q = q.Where("models.is_active AND provider_id IN (SELECT id FROM providers WHERE is_active)")
	}
	out := []M{}
	for _, m := range all[Model](q.Order("models.id")) {
		out = append(out, modelDTO(d, m))
	}
	return out
}
func packageIDs(d *gorm.DB, id int64) []int64 {
	return ids(d.Table("team_packages").Where("team_id=?", id), "package_id")
}
func modelIDs(d *gorm.DB, id int64) []int64 {
	return ids(d.Table("model_package_items").Where("package_id=?", id), "model_id")
}
func inherited(d *gorm.DB, packages []int64) []M {
	codes := map[int64][]string{}
	list := []int64{}
	for _, p := range all[ModelPackage](d.Where("id IN ? AND is_active", packages).Order("code")) {
		for _, id := range modelIDs(d, p.Id) {
			codes[id] = append(codes[id], p.Code)
			list = append(list, id)
		}
	}
	out := models(d, list, true)
	for _, v := range out {
		v["sourcePackageCodes"] = codes[num(v["id"])]
	}
	return out
}
func num(v any) int64 {
	n, e := strconv.ParseInt(toString(v), 10, 64)
	require(e == nil && n > 0)
	return n
}
func toString(v any) string {
	switch x := v.(type) {
	case json.Number:
		return x.String()
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	}
	return ""
}
func union(in, extra []M) []M {
	seen := map[int64]M{}
	out := []M{}
	for i, group := range [][]M{in, extra} {
		for _, m := range group {
			id := num(m["id"])
			v := seen[id]
			if v == nil {
				v = object(m)
				delete(v, "sourcePackageCodes")
				v["sources"] = []string{}
				seen[id] = v
				out = append(out, v)
			}
			v["sources"] = append(v["sources"].([]string), []string{"team_package", "key_extra"}[i])
		}
	}
	return out
}
func EffectiveModels(d *gorm.DB, k VirtualKey) ([]M, []M, []M) {
	in := []M{}
	if k.TeamId != nil {
		in = inherited(d, packageIDs(d, *k.TeamId))
	}
	list := ids(d.Table("key_extra_models").Where("virtual_key_id=?", k.Id), "model_id")
	return in, models(d, list, false), union(in, models(d, list, true))
}
func keyDTO(d *gorm.DB, k VirtualKey) M {
	v := object(k)
	u := one[User](d, k.UserId)
	v["userName"] = u.Username
	v["userDisplayName"] = u.DisplayName
	v["teamCode"] = nil
	v["teamName"] = nil
	if k.TeamId != nil {
		t := one[Team](d, *k.TeamId)
		v["teamCode"] = t.Code
		v["teamName"] = t.Name
	}
	v["inheritedModels"], v["extraModels"], v["effectiveModels"] = EffectiveModels(d, k)
	bindings := []M{}
	for _, b := range all[VirtualKeyNodeBinding](d.Where("virtual_key_id=?", k.Id)) {
		names := []string{}
		check(json.Unmarshal([]byte(b.SyncedModelsJson), &names))
		bindings = append(bindings, M{"nodeId": b.GatewayNodeId, "nodeName": one[GatewayNode](d, b.GatewayNodeId).Name, "externalVkId": b.ExternalVkId, "syncStatus": b.SyncStatus, "syncedModels": names, "lastSyncedAt": b.LastSyncedAt, "lastError": b.LastError})
	}
	v["nodeBindings"] = bindings
	return v
}
func teamKeys(d *gorm.DB, id int64) *gorm.DB {
	return d.Table("virtual_keys").Where("team_id=? AND revoked_at IS NULL", id)
}
func assigned(d *gorm.DB, id int64) ([]M, int64) {
	teams := []M{}
	var total int64
	for _, t := range all[Team](d.Where("id IN (SELECT team_id FROM team_packages WHERE package_id=?)", id)) {
		n := count(teamKeys(d, t.Id))
		total += n
		teams = append(teams, M{"id": t.Id, "name": t.Name, "code": t.Code, "keyCount": n})
	}
	return teams, total
}
func dto(d *gorm.DB, r string, id int64) M {
	switch r {
	case "nodes":
		n := one[GatewayNode](d, id)
		v := object(n)
		v["hasAdminPassword"] = n.AdminPasswordEnc != ""
		for _, s := range []string{"synced", "failed"} {
			v[s+"KeyCount"] = count(d.Table("virtual_key_node_bindings").Where("gateway_node_id=? AND sync_status=?", id, s))
		}
		return v
	case "providers":
		p := one[Provider](d, id)
		v := object(p)
		v["hasApiKey"] = p.ApiKeyEnc != ""
		return v
	case "models":
		return modelDTO(d, one[Model](d, id))
	case "packages":
		v := object(one[ModelPackage](d, id))
		v["models"] = models(d, modelIDs(d, id), false)
		v["assignedTeams"], v["affectedKeyCount"] = assigned(d, id)
		return v
	case "teams":
		v := object(one[Team](d, id))
		list := packageIDs(d, id)
		ps := []M{}
		for _, p := range all[ModelPackage](d.Where("id IN ?", list)) {
			ps = append(ps, M{"id": p.Id, "code": p.Code, "name": p.Name, "modelCount": len(modelIDs(d, p.Id))})
		}
		v["packages"] = ps
		v["inheritedModels"] = inherited(d, list)
		v["memberCount"] = count(d.Table("users").Where("team_id=?", id))
		v["keyCount"] = count(teamKeys(d, id))
		return v
	case "users":
		u := one[User](d, id)
		v := object(u)
		v["teamName"] = nil
		if u.TeamId != nil {
			v["teamName"] = one[Team](d, *u.TeamId).Name
		}
		v["keyCount"] = count(d.Table("virtual_keys").Where("user_id=? AND revoked_at IS NULL", id))
		return v
	case "keys":
		return keyDTO(d, one[VirtualKey](d, id))
	case "sync-tasks":
		t := one[SyncTask](d, id)
		v := object(t)
		v["nodeId"] = t.GatewayNodeId
		v["nodeName"] = one[GatewayNode](d, t.GatewayNodeId).Name
		return v
	}
	check(gorm.ErrRecordNotFound)
	return nil
}

var Tables = map[string]string{"nodes": "gateway_nodes", "providers": "providers", "models": "models", "packages": "model_packages", "teams": "teams", "users": "users", "keys": "virtual_keys", "sync-tasks": "sync_tasks"}

func positive(q url.Values, k string, fallback int) int {
	if q.Get(k) == "" {
		return fallback
	}
	n, e := strconv.Atoi(q.Get(k))
	require(e == nil && n > 0 && n <= 100000000)
	return n
}
func Page(q url.Values) (int, int) {
	return positive(q, "page", 1), min(positive(q, "pageSize", 20), 500)
}
func list(d *gorm.DB, r string, q url.Values) M {
	db := d.Table(Tables[r])
	for k, col := range map[string]string{"providerId": "provider_id", "teamId": "team_id", "userId": "user_id", "syncStatus": "sync_status", "active": "is_active", "status": "status", "entityType": "entity_type", "nodeId": "gateway_node_id"} {
		if v := q.Get(k); v != "" {
			if k == "active" {
				b, e := strconv.ParseBool(v)
				require(e == nil)
				db = db.Where(col+"=?", b)
			} else {
				db = db.Where(col+"=?", v)
			}
		}
	}
	if s := q.Get("search"); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		switch r {
		case "models":
			db = db.Where("lower(model_key) LIKE ? OR lower(display_name) LIKE ?", like, like)
		case "users":
			db = db.Where("lower(username) LIKE ? OR lower(display_name) LIKE ?", like, like)
		case "keys":
			db = db.Where("lower(alias) LIKE ? OR user_id IN (SELECT id FROM users WHERE lower(username) LIKE ?)", like, like)
		}
	}
	v := M{"total": count(db.Session(&gorm.Session{}))}
	if r == "sync-tasks" {
		p, n := Page(q)
		v["page"] = p
		v["pageSize"] = n
		db = db.Offset((p - 1) * n).Limit(n)
	}
	items := []M{}
	switch r {
	case "users":
		items = listUsersBulk(d, db)
	case "teams":
		items = listTeamsBulk(d, db)
	default:
		for _, id := range ids(db.Order("id desc"), "id") {
			items = append(items, dto(d, r, id))
		}
	}
	v["items"] = items
	return v
}

func listUsersBulk(d, db *gorm.DB) []M {
	users := all[User](db.Order("id desc"))
	if len(users) == 0 {
		return []M{}
	}
	teamNames := map[int64]string{}
	for _, t := range all[Team](d.Select("id, name")) {
		teamNames[t.Id] = t.Name
	}
	type countRow struct {
		ID  int64 `gorm:"column:id"`
		Cnt int64 `gorm:"column:cnt"`
	}
	keyCounts := map[int64]int64{}
	var kRows []countRow
	check(d.Table("virtual_keys").Select("user_id AS id, COUNT(*) AS cnt").Where("revoked_at IS NULL").Group("user_id").Scan(&kRows).Error)
	for _, row := range kRows {
		keyCounts[row.ID] = row.Cnt
	}
	items := make([]M, 0, len(users))
	for _, u := range users {
		var teamName any
		if u.TeamId != nil {
			teamName = teamNames[*u.TeamId]
		}
		items = append(items, M{
			"id":          u.Id,
			"username":    u.Username,
			"displayName": u.DisplayName,
			"email":       u.Email,
			"teamId":      u.TeamId,
			"isActive":    u.IsActive,
			"createdAt":   u.CreatedAt,
			"updatedAt":   u.UpdatedAt,
			"teamName":    teamName,
			"keyCount":    keyCounts[u.Id],
		})
	}
	return items
}

func listTeamsBulk(d, db *gorm.DB) []M {
	teams := all[Team](db.Order("id desc"))
	if len(teams) == 0 {
		return []M{}
	}
	type countRow struct {
		ID  int64 `gorm:"column:id"`
		Cnt int64 `gorm:"column:cnt"`
	}
	memberCounts := map[int64]int64{}
	var mRows []countRow
	check(d.Table("users").Select("team_id AS id, COUNT(*) AS cnt").Where("team_id IS NOT NULL").Group("team_id").Scan(&mRows).Error)
	for _, row := range mRows {
		memberCounts[row.ID] = row.Cnt
	}
	keyCounts := map[int64]int64{}
	var kRows []countRow
	check(d.Table("virtual_keys").Select("team_id AS id, COUNT(*) AS cnt").Where("team_id IS NOT NULL AND revoked_at IS NULL").Group("team_id").Scan(&kRows).Error)
	for _, row := range kRows {
		keyCounts[row.ID] = row.Cnt
	}
	teamPkgs := map[int64][]int64{}
	for _, tp := range all[TeamPackage](d) {
		teamPkgs[tp.TeamId] = append(teamPkgs[tp.TeamId], tp.PackageId)
	}
	pkgs := all[ModelPackage](d.Order("code"))
	pkgModels := map[int64][]int64{}
	for _, item := range all[ModelPackageItem](d) {
		pkgModels[item.PackageId] = append(pkgModels[item.PackageId], item.ModelId)
	}
	providers := map[int64]Provider{}
	for _, p := range all[Provider](d) {
		providers[p.Id] = p
	}
	activeModels := []Model{}
	activeModelBase := map[int64]M{}
	for _, m := range all[Model](d.Order("id")) {
		if p, ok := providers[m.ProviderId]; ok && m.IsActive && p.IsActive {
			activeModels = append(activeModels, m)
			v := object(m)
			v["providerName"] = p.Name
			v["providerDisplayName"] = p.DisplayName
			v["fullModelName"] = p.Name + "/" + m.ModelKey
			activeModelBase[m.Id] = v
		}
	}
	items := make([]M, 0, len(teams))
	for _, t := range teams {
		pidSet := map[int64]bool{}
		for _, pid := range teamPkgs[t.Id] {
			pidSet[pid] = true
		}
		ps := []M{}
		codesByModel := map[int64][]string{}
		for _, p := range pkgs {
			if !pidSet[p.Id] {
				continue
			}
			mids := pkgModels[p.Id]
			ps = append(ps, M{"id": p.Id, "code": p.Code, "name": p.Name, "modelCount": len(mids)})
			if p.IsActive {
				for _, mid := range mids {
					codesByModel[mid] = append(codesByModel[mid], p.Code)
				}
			}
		}
		inh := []M{}
		if len(codesByModel) > 0 {
			for _, m := range activeModels {
				if codes, ok := codesByModel[m.Id]; ok {
					cp := M{}
					for k, val := range activeModelBase[m.Id] {
						cp[k] = val
					}
					cp["sourcePackageCodes"] = codes
					inh = append(inh, cp)
				}
			}
		}
		items = append(items, M{
			"id":                  t.Id,
			"code":                t.Code,
			"name":                t.Name,
			"description":         t.Description,
			"budgetUsd":           t.BudgetUsd,
			"budgetResetDuration": t.BudgetResetDuration,
			"tpmLimit":            t.TpmLimit,
			"rpmLimit":            t.RpmLimit,
			"isActive":            t.IsActive,
			"createdAt":           t.CreatedAt,
			"updatedAt":           t.UpdatedAt,
			"packages":            ps,
			"inheritedModels":     inh,
			"memberCount":         memberCounts[t.Id],
			"keyCount":            keyCounts[t.Id],
		})
	}
	return items
}
func diff(a, b []int64) []int64 {
	seen := map[int64]bool{}
	for _, x := range b {
		seen[x] = true
	}
	v := []int64{}
	for _, x := range a {
		if !seen[x] {
			v = append(v, x)
		}
	}
	return v
}
func PreviewPackageImpact(d *gorm.DB, id int64, next []int64) M {
	old := modelIDs(d, id)
	removed := diff(old, next)
	teams, n := assigned(d, id)
	keep := count(d.Table("virtual_keys").Where("revoked_at IS NULL AND team_id IN (SELECT team_id FROM team_packages WHERE package_id=?) AND id IN (SELECT virtual_key_id FROM key_extra_models WHERE model_id IN ?)", id, removed))
	return M{"packageId": id, "addedModels": models(d, diff(next, old), false), "removedModels": models(d, removed, false), "affectedTeams": teams, "affectedKeyCount": n, "keysRetainingRemovedViaExtra": keep}
}
func (s *Service) DiscoverModelsByKey(ctx context.Context, rawKey string) (out []DiscoveredModel, err error) {
	defer Guard(&err)
	rawKey = strings.TrimSpace(rawKey)
	if rawKey == "" {
		return nil, ErrInvalidVirtualKey
	}
	d := s.DB.WithContext(ctx)
	var k VirtualKey
	if e := d.Where("key_hash=? AND is_active AND revoked_at IS NULL", crypto.Hash(rawKey)).Take(&k).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidVirtualKey
		}
		return nil, e
	}
	_, _, effective := EffectiveModels(d, k)
	seen := map[string]bool{}
	out = make([]DiscoveredModel, 0, len(effective))
	for _, m := range effective {
		full, _ := m["fullModelName"].(string)
		if full == "" || seen[full] {
			continue
		}
		seen[full] = true
		prov, _ := m["providerName"].(string)
		disp, _ := m["displayName"].(string)
		ctxWin := 0
		if n, ok := m["contextWindow"].(json.Number); ok {
			if parsed, e := n.Int64(); e == nil {
				ctxWin = int(parsed)
			}
		}
		created := k.CreatedAt
		if rawTs, ok := m["createdAt"].(string); ok {
			if parsed, e := time.Parse(time.RFC3339Nano, rawTs); e == nil {
				created = parsed
			}
		}
		out = append(out, DiscoveredModel{
			FullModelName: full,
			ProviderName:  prov,
			DisplayName:   disp,
			ContextWindow: ctxWin,
			CreatedAt:     created,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FullModelName < out[j].FullModelName })
	return out, nil
}

func PreviewTeamPackages(d *gorm.DB, id int64, next []int64) M {
	extract := func(a []M) []int64 {
		v := []int64{}
		for _, m := range a {
			v = append(v, num(m["id"]))
		}
		return v
	}
	old := extract(inherited(d, packageIDs(d, id)))
	after := inherited(d, next)
	newIDs := extract(after)
	removed := diff(old, newIDs)
	return M{"teamId": id, "inheritedModels": after, "addedModels": models(d, diff(newIDs, old), true), "removedModels": models(d, removed, true), "affectedKeyCount": count(teamKeys(d, id)), "keysRetainingRemovedViaExtra": count(teamKeys(d, id).Where("id IN (SELECT virtual_key_id FROM key_extra_models WHERE model_id IN ?)", removed))}
}
