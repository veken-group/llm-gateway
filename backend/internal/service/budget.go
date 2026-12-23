package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/llm-gateway/backend/internal/crypto"
	. "github.com/llm-gateway/backend/internal/domain"
	"gorm.io/gorm"
)

type budgetCycle struct {
	limit       *float64
	duration    string
	start, next time.Time
	spent       float64
	source      string
}

// Match Bifrost ParseDuration and RollingWindowStart (fixed 30-day months).
func budgetWindow(anchor, now time.Time, reset string) (time.Time, time.Time, error) {
	if reset == "" {
		reset = "1M"
	}
	var span time.Duration
	var err error
	switch reset[len(reset)-1:] {
	case "d", "w", "M", "Q", "Y":
		days := map[byte]int{'d': 1, 'w': 7, 'M': 30, 'Q': 90, 'Y': 365}[reset[len(reset)-1]]
		span, err = time.ParseDuration(reset[:len(reset)-1] + "h")
		span *= time.Duration(days) * 24
	default:
		span, err = time.ParseDuration(reset)
	}
	if err != nil || span <= 0 {
		return time.Time{}, time.Time{}, errors.New("invalid budget reset duration")
	}
	start := anchor.UTC()
	if elapsed := now.Sub(start); elapsed > 0 {
		start = start.Add(elapsed / span * span)
	}
	return start, start.Add(span), nil
}

type liveBudget struct {
	ExternalID             string
	MaxLimit, CurrentUsage float64
	ResetDuration          string
	CreatedAt, LastReset   time.Time
}

func readCycle(store *gorm.DB, column string, ids []string, limit *float64, reset string, anchor, now time.Time) budgetCycle {
	b := budgetCycle{limit: limit, source: "unavailable"}
	var chosen *liveBudget
	if store != nil && len(ids) > 0 {
		var rows []liveBudget
		e := store.Table("governance_budgets").Select(column+" AS external_id,max_limit,reset_duration,last_reset,current_usage,created_at").
			Where(column+" IN ?", ids).Order("created_at DESC").Scan(&rows).Error
		if !missing(e) && !(e != nil && strings.Contains(e.Error(), "no such table: governance_budgets")) {
			check(e)
		}
		// Prefer the primary binding, then the newest row for that binding.
		byID := map[string]*liveBudget{}
		for i := range rows {
			if byID[rows[i].ExternalID] == nil {
				byID[rows[i].ExternalID] = &rows[i]
			}
		}
		for _, id := range ids {
			if chosen = byID[id]; chosen != nil {
				break
			}
		}
	}
	if chosen != nil {
		b.source = "bifrost"
		anchor, reset = chosen.CreatedAt, chosen.ResetDuration
		if anchor.IsZero() {
			anchor = chosen.LastReset
		}
	}
	if reset == "" {
		reset = "1M"
	}
	b.duration = reset
	var err error
	b.start, b.next, err = budgetWindow(anchor, now, reset)
	check(err)
	// Bifrost materializes a reset only on the next inference.
	if chosen != nil && !b.start.After(chosen.LastReset) {
		b.spent = max(0, chosen.CurrentUsage)
	}
	return b
}

func (b *budgetCycle) reconcile(cost float64, available bool) {
	if available && (b.source == "unavailable" || b.spent == 0 && cost > 0) {
		b.spent, b.source = cost, "logs"
	}
}
func (b budgetCycle) remaining() float64 { return max(0, *b.limit-b.spent) }
func (b budgetCycle) payload() M {
	m := M{"limit": nil, "spent": b.spent, "remaining": nil, "utilization": nil, "exceeded": false, "unlimited": b.limit == nil, "resetDuration": b.duration, "windowStart": b.start, "nextResetAt": b.next, "source": b.source}
	if b.limit != nil {
		limit := *b.limit
		ratio := 0.
		if limit != 0 {
			ratio = b.spent / limit
		} else if b.spent > 0 {
			ratio = 1
		}
		m["limit"], m["remaining"], m["utilization"], m["exceeded"] = limit, b.remaining(), ratio, b.spent >= limit
	}
	return m
}

func budgetUsage(m metrics, period bool) M {
	row := m.row()
	delete(row, "rateLimited429")
	delete(row, "avgLatencyMs")
	delete(row, "costUsd")
	row["cost"] = m.cost
	if !period {
		delete(row, "successRequests")
		delete(row, "errorRequests")
	}
	return row
}

func (l Logs) SelfBudget(ctx context.Context, rawKey string) (out M, err error) {
	defer Guard(&err)
	rawKey = strings.TrimSpace(rawKey)
	if rawKey == "" || strings.Contains(rawKey, "...") {
		return nil, ErrInvalidVirtualKey
	}
	d := l.Control.WithContext(ctx)
	var k VirtualKey
	lookup := d.Select("id,user_id,team_id,alias,is_active,budget_usd,budget_reset_duration,tpm_limit,rpm_limit,created_at").Where("key_hash=? AND is_active AND revoked_at IS NULL", crypto.Hash(rawKey)).Limit(1).Find(&k)
	check(lookup.Error)
	if lookup.RowsAffected == 0 {
		return nil, ErrInvalidVirtualKey
	}
	var u User
	check(d.Select("username", "display_name").Take(&u, k.UserId).Error)
	bindings := func(table, owner, column string, id int64) []string {
		var ids []string
		check(d.Table(table+" b").Joins("JOIN gateway_nodes g ON g.id=b.gateway_node_id").
			Where("b."+owner+"=? AND b."+column+"<>''", id).Order("g.is_primary DESC,b.gateway_node_id ASC").Pluck("b."+column, &ids).Error)
		return ids
	}
	now := time.Now().UTC()
	var store *gorm.DB
	if l.Store != nil {
		store = l.Store.WithContext(ctx)
	}
	prices := loadPrices(d)
	readLogs := func(ids []string, start time.Time, add func(record)) bool {
		if store == nil {
			return false
		}
		db := store.Table("logs").Where("virtual_key_id IN ? AND timestamp>=? AND timestamp<?", ids, start, now)
		e := scanRecords(db, "timestamp,provider,model,status,cost,prompt_tokens,cached_read_tokens,completion_tokens,total_tokens", func(x record) error {
			x.Cost = resolveCost(x, prices)
			add(x)
			return nil
		})
		if missing(e) {
			return false
		}
		check(e)
		return true
	}
	ids := bindings("virtual_key_node_bindings", "virtual_key_id", "external_vk_id", k.Id)
	key := readCycle(store, "virtual_key_id", ids, k.BudgetUsd, k.BudgetResetDuration, k.CreatedAt, now)
	day := now.Add(-24 * time.Hour)
	start := key.start
	if day.Before(start) {
		start = day
	}
	var period, recent metrics
	available := readLogs(ids, start, func(x record) {
		if !x.Timestamp.Before(key.start) {
			period.add(x)
		}
		if !x.Timestamp.Before(day) {
			recent.add(x)
		}
	})
	key.reconcile(period.cost, available)
	effective, scope := key, "none"
	if key.limit != nil {
		scope = "key"
	}
	var team any
	if k.TeamId != nil {
		var t Team
		check(d.Take(&t, *k.TeamId).Error)
		teamIDs := bindings("team_node_bindings", "team_id", "external_team_id", t.Id)
		cycle := readCycle(store, "team_id", teamIDs, t.BudgetUsd, t.BudgetResetDuration, t.CreatedAt, now)
		if cycle.limit != nil && cycle.spent == 0 && available {
			var members []string
			check(d.Table("virtual_key_node_bindings b").Joins("JOIN virtual_keys k ON k.id=b.virtual_key_id").
				Where("k.team_id=? AND k.revoked_at IS NULL AND b.external_vk_id<>''", t.Id).Pluck("b.external_vk_id", &members).Error)
			cost := 0.
			ok := readLogs(members, cycle.start, func(x record) { cost += x.Cost })
			cycle.reconcile(cost, ok)
		}
		team = M{"id": t.Id, "code": t.Code, "name": t.Name, "tpmLimit": t.TpmLimit, "rpmLimit": t.RpmLimit, "budget": cycle.payload()}
		if cycle.limit != nil && (key.limit == nil || cycle.remaining() < key.remaining()) {
			effective, scope = cycle, "team"
		}
	}
	result := effective.payload()
	result["limitingScope"] = scope
	return M{"asOf": now, "currency": "CNY", "currencySymbol": "¥",
		"key":  M{"id": k.Id, "alias": k.Alias, "keyPrefix": crypto.Mask(rawKey), "userName": u.Username, "userDisplayName": u.DisplayName, "isActive": k.IsActive, "tpmLimit": k.TpmLimit, "rpmLimit": k.RpmLimit, "budget": key.payload()},
		"team": team, "effective": result, "usage": M{"period": budgetUsage(period, true), "last24h": budgetUsage(recent, false)}}, nil
}
