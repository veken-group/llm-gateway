package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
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

type usageCollector struct {
	total     metrics
	latencies []float64
	start     time.Time
	interval  string
	step      time.Duration
	buckets   []metrics
	minutes   float64
}

func seriesGrid(start, now time.Time) (string, time.Duration, int) {
	elapsed := now.Sub(start)
	if elapsed <= 0 {
		return "", 0, 0
	}
	steps := []struct {
		label  string
		step   time.Duration
		maxCnt int
	}{
		{"1m", time.Minute, 24},
		{"5m", 5 * time.Minute, 24},
		{"15m", 15 * time.Minute, 24},
		{"30m", 30 * time.Minute, 24},
		{"1h", time.Hour, 24},
		{"3h", 3 * time.Hour, 24},
		{"6h", 6 * time.Hour, 28},
		{"12h", 12 * time.Hour, 28},
		{"1d", 24 * time.Hour, 31},
	}
	for _, s := range steps {
		if n := int(math.Ceil(float64(elapsed) / float64(s.step))); n <= s.maxCnt {
			return s.label, s.step, max(1, n)
		}
	}
	days := max(2, int(math.Ceil(elapsed.Hours()/(24*24))))
	step := time.Duration(days) * 24 * time.Hour
	n := min(31, max(1, int(math.Ceil(float64(elapsed)/float64(step)))))
	return fmt.Sprintf("%dd", days), step, n
}

func newUsageCollector(start, now time.Time, fixedInterval string, fixedStep time.Duration, fixedCount int) usageCollector {
	interval, step, count := fixedInterval, fixedStep, fixedCount
	if count <= 0 && fixedStep <= 0 {
		interval, step, count = seriesGrid(start, now)
	}
	var buckets []metrics
	if count > 0 {
		buckets = make([]metrics, count)
	}
	return usageCollector{
		start:    start,
		interval: interval,
		step:     step,
		buckets:  buckets,
		minutes:  max(1., now.Sub(start).Minutes()),
	}
}

func (u *usageCollector) add(x record) {
	u.total.add(x)
	u.latencies = append(u.latencies, x.Latency)
	if len(u.buckets) > 0 && u.step > 0 {
		idx := int(x.Timestamp.Sub(u.start) / u.step)
		if idx < 0 {
			idx = 0
		} else if idx >= len(u.buckets) {
			idx = len(u.buckets) - 1
		}
		u.buckets[idx].add(x)
	}
}

func (u usageCollector) payload(available bool) M {
	row := u.total.row()
	delete(row, "costUsd")
	row["cost"] = u.total.cost
	row["avgRpm"] = float64(u.total.requests) / u.minutes
	row["avgTpm"] = float64(u.total.total) / u.minutes
	p95 := 0.
	if len(u.latencies) > 0 {
		sort.Float64s(u.latencies)
		p95 = u.latencies[int(math.Ceil(.95*float64(len(u.latencies))))-1]
	}
	row["p95LatencyMs"] = p95
	row["interval"] = u.interval
	series := []M{}
	if available && len(u.buckets) > 0 {
		series = make([]M, 0, len(u.buckets))
		for i, b := range u.buckets {
			rate := 0.
			if b.prompt > 0 {
				rate = float64(b.cached) / float64(b.prompt)
			}
			series = append(series, M{
				"timestamp":    u.start.Add(time.Duration(i) * u.step),
				"requests":     b.requests,
				"inputTokens":  b.input,
				"cachedTokens": b.cached,
				"outputTokens": b.output,
				"totalTokens":  b.total,
				"cacheHitRate": rate,
				"cost":         b.cost,
			})
		}
	}
	row["series"] = series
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
		e := scanRecords(db, "timestamp,provider,model,status,COALESCE(latency,0) AS latency,COALESCE(cost,0) AS cost,prompt_tokens,cached_read_tokens,completion_tokens,total_tokens,(status='error' AND (lower(coalesce(error_details,'')) LIKE '%rate!_limit%' ESCAPE '!' OR coalesce(error_details,'') LIKE '%429%')) AS limited", func(x record) error {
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
	period := newUsageCollector(key.start, now, "", 0, 0)
	recent := newUsageCollector(day, now, "1h", time.Hour, 24)
	available := readLogs(ids, start, func(x record) {
		if !x.Timestamp.Before(key.start) {
			period.add(x)
		}
		if !x.Timestamp.Before(day) {
			recent.add(x)
		}
	})
	key.reconcile(period.total.cost, available)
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
		"team": team, "effective": result, "usage": M{"period": period.payload(available), "last24h": recent.payload(available)}}, nil
}
