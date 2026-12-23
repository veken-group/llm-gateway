package service

import (
	"fmt"
	. "github.com/llm-gateway/backend/internal/domain"
	"gorm.io/gorm"
	"math"
	"net/url"
	"sort"
	"time"
)

type metrics struct {
	requests, success, fail, limited, input, cached, output, total, prompt int64
	cost, latency                                                          float64
	key, label, sub                                                        string
	stamp                                                                  time.Time
}

func (m *metrics) add(x record) {
	m.requests++
	if x.Status == "success" {
		m.success++
	}
	if x.Status == "error" {
		m.fail++
	}
	if x.Limited {
		m.limited++
	}
	i, c, r, t, _ := x.tokens()
	m.input += i
	m.cached += c
	m.output += r
	m.total += t
	m.prompt += x.PromptTokens
	m.cost += x.Cost
	m.latency += x.Latency
}
func (m metrics) row() M {
	rate := 0.
	if m.prompt > 0 {
		rate = float64(m.cached) / float64(m.prompt)
	}
	return M{"requests": m.requests, "successRequests": m.success, "errorRequests": m.fail, "rateLimited429": m.limited, "inputTokens": m.input, "cachedTokens": m.cached, "outputTokens": m.output, "totalTokens": m.total, "cacheHitRate": rate, "costUsd": m.cost, "avgLatencyMs": m.latency / float64(max(1, m.requests))}
}
func usage(d, db *gorm.DB, owners map[string]owner, prices priceCatalog, op string, q url.Values, minutes float64) M {
	interval := q.Get("interval")
	if interval == "" {
		interval = "5m"
	}
	step := map[string]time.Duration{"1m": time.Minute, "5m": 5 * time.Minute, "15m": 15 * time.Minute, "1h": time.Hour, "1d": 24 * time.Hour}[interval]
	require(step > 0)
	groups := map[string]map[string]*metrics{"team": {}, "key": {}, "model": {}}
	series := map[time.Time]*metrics{}
	var sum metrics
	latencies := []float64{}
	check(each(db, light+",(status='error' AND (lower(coalesce(error_details,'')) LIKE '%rate!_limit%' ESCAPE '!' OR coalesce(error_details,'') LIKE '%429%')) AS limited", func(x record) error {
		x.Cost = resolveCost(x, prices)
		if op == "timeseries" {
			stamp := x.Timestamp.UTC().Truncate(step)
			if series[stamp] == nil {
				series[stamp] = &metrics{stamp: stamp}
			}
			series[stamp].add(x)
			return nil
		}
		sum.add(x)
		latencies = append(latencies, x.Latency)
		o := owners[x.VirtualKeyId]
		team, key := "", x.VirtualKeyId
		if o.TeamId != nil {
			team = fmt.Sprint(*o.TeamId)
		}
		if o.KeyId != 0 {
			key = fmt.Sprint(o.KeyId)
		} else {
			o.Alias = x.VirtualKeyName
			o.TeamName = x.TeamName
		}
		add := func(g, k, label, sub string) {
			a := groups[g]
			if a[k] == nil {
				a[k] = &metrics{key: k, label: label, sub: sub}
			}
			a[k].add(x)
		}
		add("key", key, o.Alias, o.Username)
		add("team", team, o.TeamName, "")
		add("model", x.Model, x.Model, x.Provider)
		return nil
	}))
	breakdown := func(g string, n int) []M {
		a := []*metrics{}
		for _, v := range groups[g] {
			a = append(a, v)
		}
		sort.Slice(a, func(i, j int) bool {
			if a[i].requests == a[j].requests {
				return a[i].key < a[j].key
			}
			return a[i].requests > a[j].requests
		})
		out := []M{}
		for _, v := range a[:min(n, len(a))] {
			r := v.row()
			r["key"] = v.key
			r["label"] = v.label
			r["subLabel"] = v.sub
			out = append(out, r)
		}
		return out
	}
	if op == "breakdown" {
		g := q.Get("groupBy")
		if g == "" {
			g = "key"
		}
		require(groups[g] != nil)
		return M{"groupBy": g, "items": breakdown(g, positive(q, "limit", 50))}
	}
	if op == "timeseries" {
		times := []time.Time{}
		for t := range series {
			times = append(times, t)
		}
		sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
		points := []M{}
		for _, t := range times {
			m := series[t]
			v := m.row()
			v["timestamp"] = t
			v["rpm"] = float64(m.requests) / step.Minutes()
			v["tpm"] = float64(m.total) / step.Minutes()
			points = append(points, v)
		}
		return M{"interval": interval, "points": points}
	}
	health := map[string]int{"healthy": 0, "unhealthy": 0, "unknown": 0, "total": 0}
	for _, n := range all[GatewayNode](d.Where("is_active")) {
		health["total"]++
		health[n.HealthStatus]++
	}
	v := sum.row()
	for k, name := range map[string]string{"requests": "totalRequests", "rateLimited429": "rateLimited429Requests", "costUsd": "totalCostUsd"} {
		v[name] = v[k]
		delete(v, k)
	}
	v["avgRpm"] = float64(sum.requests) / minutes
	v["avgTpm"] = float64(sum.total) / minutes
	v["p95LatencyMs"] = 0
	if len(latencies) > 0 {
		sort.Float64s(latencies)
		v["p95LatencyMs"] = latencies[int(math.Ceil(.95*float64(len(latencies))))-1]
	}
	return M{"summary": v, "nodeHealth": health, "topKeys": breakdown("key", 10), "modelDistribution": breakdown("model", len(groups["model"])), "teamDistribution": breakdown("team", len(groups["team"]))}
}
