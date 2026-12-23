package service

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/llm-gateway/backend/internal/adapter"
	"github.com/llm-gateway/backend/internal/crypto"
	. "github.com/llm-gateway/backend/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"sort"
	"strings"
	"sync"
	"time"
)

type Summary struct {
	Total     int      `json:"total"`
	Succeeded int      `json:"succeeded"`
	Failed    int      `json:"failed"`
	Errors    []string `json:"errors"`
}

func (s *Summary) add(a Summary) {
	s.Total += a.Total
	s.Succeeded += a.Succeeded
	s.Failed += a.Failed
	s.Errors = append(s.Errors, a.Errors...)
}
func (s *Service) lock(kind string, id int64) func() {
	m, _ := s.locks.LoadOrStore(fmt.Sprint(kind, id), new(sync.Mutex))
	l := m.(*sync.Mutex)
	l.Lock()
	return l.Unlock
}
func (s *Service) client(n GatewayNode) adapter.GatewayAdapter {
	p, e := s.Box.Decrypt(n.AdminPasswordEnc)
	check(e)
	return s.Factory(n, p)
}
func (s *Service) Probe(ctx context.Context, id int64) (err error) {
	defer Guard(&err)
	d := s.DB.WithContext(ctx)
	n := one[GatewayNode](d, id)
	v, e := s.client(n).HealthCheck(ctx)
	state, detail := "healthy", ""
	if e != nil {
		state, detail = "unhealthy", crypto.Redact(e.Error())
	}
	return d.Model(&n).Where("id=?", id).Updates(M{"health_status": state, "last_error": detail, "version": v, "last_health_check_at": time.Now()}).Error
}
func (s *Service) team(d *gorm.DB, n GatewayNode, a adapter.GatewayAdapter, id int64, force bool) (string, error) {
	defer s.lock("team-binding", id)()
	var b TeamNodeBinding
	check(d.Where("team_id=? AND gateway_node_id=?", id, n.Id).Find(&b).Error)
	if b.ExternalTeamId != "" && !force {
		return b.ExternalTeamId, nil
	}
	ext, e := a.SyncTeam(d.Statement.Context, one[Team](d, id), b.ExternalTeamId)
	if e != nil {
		return "", e
	}
	check(d.Exec("INSERT INTO team_node_bindings(team_id,gateway_node_id,external_team_id,last_synced_at) VALUES(?,?,?,?) ON CONFLICT(team_id,gateway_node_id) DO UPDATE SET external_team_id=excluded.external_team_id,last_synced_at=excluded.last_synced_at", id, n.Id, ext, time.Now()).Error)
	return ext, nil
}
func (s *Service) push(d *gorm.DB, n GatewayNode, r string, id int64, rotate bool) (string, error) {
	a := s.client(n)
	ctx := d.Statement.Context
	switch r {
	case "providers":
		p := one[Provider](d, id)
		secret, e := s.Box.Decrypt(p.ApiKeyEnc)
		check(e)
		aliases := map[string]string{}
		activeModels := all[Model](d.Where("provider_id=? AND is_active", id).Order("id"))
		for _, m := range activeModels {
			if u := strings.TrimSpace(m.UpstreamModel); u != "" && u != m.ModelKey {
				aliases[m.ModelKey] = u
			}
		}
		if err := a.SyncProvider(ctx, p, secret, aliases); err != nil {
			return "", err
		}
		return "", a.SyncProviderPricing(ctx, p, activeModels)
	case "teams":
		_, e := s.team(d, n, a, id, true)
		return "", e
	}
	k := one[VirtualKey](d, id)
	b := VirtualKeyNodeBinding{VirtualKeyId: id, GatewayNodeId: n.Id, SyncedModelsJson: "[]"}
	check(d.Where("virtual_key_id=? AND gateway_node_id=?", id, n.Id).Find(&b).Error)
	var e error
	var result adapter.Remote
	names := []string{}
	if k.RevokedAt != nil {
		if b.ExternalVkId != "" {
			e = a.DeleteVirtualKey(ctx, b.ExternalVkId)
		}
	} else {
		_, _, effective := EffectiveModels(d, k)
		for _, m := range effective {
			names = append(names, m["fullModelName"].(string))
		}
		sort.Strings(names)
		p := adapter.Policy{Key: k, Models: names}
		if k.TeamId != nil {
			p.TeamID, e = s.team(d, n, a, *k.TeamId, false)
		}
		if e == nil {
			if b.ExternalVkId == "" {
				result, e = a.CreateVirtualKey(ctx, p)
			} else {
				e = a.UpdateVirtualKey(ctx, b.ExternalVkId, p)
				if e == adapter.ErrMissing {
					result, e = a.CreateVirtualKey(ctx, p)
				} else if e == nil && rotate {
					result, e = a.RotateVirtualKey(ctx, b.ExternalVkId)
				}
			}
		}
	}
	if e != nil {
		b.SyncStatus = "failed"
		b.LastError = crypto.Redact(e.Error())
	} else {
		if result.ID != "" {
			b.ExternalVkId = result.ID
		}
		now := time.Now()
		b.LastSyncedAt = &now
		b.SyncStatus = "synced"
		b.LastError = ""
		j, _ := json.Marshal(names)
		b.SyncedModelsJson = string(j)
	}
	check(d.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "virtual_key_id"}, {Name: "gateway_node_id"}}, DoUpdates: clause.AssignmentColumns([]string{"sync_status", "external_vk_id", "last_synced_at", "last_error", "synced_models_json"})}).Create(&b).Error)
	return result.Value, e
}

var kinds = map[string]string{"keys": "virtual_key", "providers": "provider", "teams": "team"}

func delay(n int64) time.Duration {
	return time.Duration([]int{15, 30, 60, 120, 300}[min(max(n-1, 0), 4)]) * time.Second
}
func (s *Service) sync(d *gorm.DB, r string, id, node int64, action string) (Summary, string) {
	defer s.lock(r, id)()
	q := d.Where("is_active").Order("is_primary desc,id")
	if node > 0 {
		q = q.Where("id=?", node)
	}
	sum := Summary{Errors: []string{}}
	plain := ""
	for _, n := range all[GatewayNode](q) {
		key := fmt.Sprintf("%s:%d:%d", r, id, n.Id)
		var task SyncTask
		check(d.Where("idempotency_key=? AND status IN ?", key, []string{"pending", "retrying", "running", "failed"}).Order("id desc").Limit(1).Find(&task).Error)
		if action == "retry" && (task.Id == 0 || task.Status == "failed" || task.NextRetryAt.After(time.Now())) {
			continue
		}
		if action == "reconcile" && task.Id != 0 && (task.Status == "failed" || task.NextRetryAt.After(time.Now())) {
			continue
		}
		if task.Id == 0 {
			task = SyncTask{EntityType: kinds[r], EntityId: id, GatewayNodeId: n.Id, IdempotencyKey: key, TaskType: "sync_" + r[:len(r)-1], MaxAttempts: 8, PayloadJson: "{}"}
		}
		if action == "rotate" {
			task.TaskType = "rotate_key"
		}
		if r == "keys" && one[VirtualKey](d, id).RevokedAt != nil {
			task.TaskType = "delete_key"
		}
		if action != "retry" && action != "reconcile" {
			task.Attempts = 0
		}
		task.Status = "running"
		task.NextRetryAt = time.Now().Add(time.Minute)
		check(d.Save(&task).Error)
		value, e := s.push(d, n, r, id, task.TaskType == "rotate_key")
		sum.Total++
		task.Status = "succeeded"
		task.LastError = ""
		if e != nil {
			task.Status = "retrying"
			task.Attempts++
			if task.Attempts >= task.MaxAttempts {
				task.Status = "failed"
			}
			task.LastError = crypto.Redact(e.Error())
			task.NextRetryAt = time.Now().Add(delay(task.Attempts))
			sum.Failed++
			sum.Errors = append(sum.Errors, n.Name+": "+task.LastError)
		} else {
			sum.Succeeded++
			if value != "" && plain == "" && (n.IsPrimary || count(d.Table("gateway_nodes").Where("is_primary AND is_active")) == 0) {
				plain = value
				check(d.Table("virtual_keys").Where("id=?", id).Updates(M{"key_prefix": crypto.Mask(value), "key_hash": crypto.Hash(value), "key_enc": s.Box.Encrypt(value)}).Error)
			}
		}
		check(d.Save(&task).Error)
	}
	if r == "keys" && sum.Total > 0 {
		status := "synced"
		detail := ""
		bad := count(d.Table("virtual_key_node_bindings").Where("virtual_key_id=? AND sync_status='failed' AND gateway_node_id IN (SELECT id FROM gateway_nodes WHERE is_active)", id))
		if bad > 0 {
			status = "partial_failed"
			if bad == count(d.Table("gateway_nodes").Where("is_active")) {
				status = "failed"
			}
			detail = "gateway sync failed"
			if len(sum.Errors) > 0 {
				detail = sum.Errors[0]
			}
		}
		fields := M{"sync_status": status, "last_sync_error": detail}
		if status == "synced" {
			fields["last_synced_at"] = time.Now()
		}
		check(d.Table("virtual_keys").Where("id=?", id).Updates(fields).Error)
	}
	return sum, plain
}
func (s *Service) Retry(ctx context.Context) (err error) {
	defer Guard(&err)
	d := s.DB.WithContext(ctx)
	for _, t := range all[SyncTask](d.Where("status IN ? AND next_retry_at<=?", []string{"pending", "retrying", "running"}, time.Now()).Order("next_retry_at").Limit(200)) {
		for r, k := range kinds {
			if k == t.EntityType {
				if count(d.Table(Tables[r]).Where("id=?", t.EntityId)) == 0 {
					check(d.Delete(&t).Error)
					continue
				}
				s.sync(d, r, t.EntityId, t.GatewayNodeId, "retry")
			}
		}
	}
	return nil
}
func metadataID(meta M, primary, legacy string) string {
	if v := meta[primary]; v != nil && v != "" {
		return fmt.Sprint(v)
	}
	if v := meta[legacy]; v != nil {
		return fmt.Sprint(v)
	}
	return ""
}

func (s *Service) Reconcile(ctx context.Context, node int64) (out M, err error) {
	defer Guard(&err)
	d := s.DB.WithContext(ctx)
	q := d.Where("is_active")
	if node > 0 {
		q = q.Where("id=?", node)
	}
	stats := map[string]int{"providers": 0, "teams": 0, "keys": 0}
	total := Summary{Errors: []string{}}
	for _, n := range all[GatewayNode](q) {
		check(s.Probe(ctx, n.Id))
		// Recover bindings when a previous create succeeded but the response was lost.
		remote, listErr := s.client(n).ListVirtualKeys(ctx)
		byKey := map[string]adapter.Remote{}
		if listErr == nil {
			for _, v := range remote {
				if v.ID != "" && v.Metadata != nil {
					byKey[metadataID(v.Metadata, "llm_gateway_key_id", "closeai_key_id")] = v
				}
			}
		}
		for _, r := range []string{"providers", "teams", "keys"} {
			db := d.Table(Tables[r])
			if r == "keys" {
				db = db.Where("revoked_at IS NULL OR id IN (SELECT virtual_key_id FROM virtual_key_node_bindings WHERE gateway_node_id=? AND (sync_status<>'synced' OR last_synced_at IS NULL OR last_synced_at < virtual_keys.revoked_at))", n.Id)
			}
			for _, id := range ids(db, "id") {
				if r == "keys" {
					if v, ok := byKey[fmt.Sprint(id)]; ok {
						func() {
							defer s.lock("keys", id)()
							k := one[VirtualKey](d, id)
							if v.Name == k.Alias && metadataID(v.Metadata, "llm_gateway_user_id", "closeai_user_id") == fmt.Sprint(k.UserId) {
								check(d.Exec("INSERT INTO virtual_key_node_bindings(virtual_key_id,gateway_node_id,external_vk_id) VALUES (?,?,?) ON CONFLICT(virtual_key_id,gateway_node_id) DO UPDATE SET external_vk_id=excluded.external_vk_id WHERE virtual_key_node_bindings.external_vk_id=''", id, n.Id, v.ID).Error)
							}
						}()
					}
				}
				// Reapply full policy even if model names match: limits and team may differ.
				a, _ := s.sync(d, r, id, n.Id, "reconcile")
				stats[r] += a.Succeeded
				total.add(a)
			}
		}
	}
	return M{"nodeId": node, "providersSynced": stats["providers"], "teamsSynced": stats["teams"], "keysSynced": stats["keys"], "failedCount": total.Failed, "errors": total.Errors}, nil
}
