package service

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/llm-gateway/backend/internal/crypto"
	. "github.com/llm-gateway/backend/internal/domain"
	"github.com/llm-gateway/logcas"
	"gorm.io/gorm"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type LogStoreReader interface {
	SelfBudget(context.Context, string) (M, error)
	Read(context.Context, string, url.Values, http.ResponseWriter) (any, error)
	Ping(context.Context) error
}
type Logs struct {
	Control, Store, Writer *gorm.DB
	CAS                    *logcas.Codec
}

// PruneLogBodies commits each batch independently to bound row locks.
func (l Logs) PruneLogBodies(ctx context.Context, retentionDays int) (int64, error) {
	if retentionDays <= 0 || l.Writer == nil {
		return 0, nil
	}
	const batchSize = 200
	const prune = `UPDATE logs SET
 input_history='', responses_input_history='', output_message='', responses_output='',
 tools='', tool_calls='', raw_request='', raw_response='',
 content_summary=SUBSTR(COALESCE(content_summary, ''), 1, 300)
 WHERE id IN (
 SELECT id FROM logs WHERE timestamp < ? AND (
 COALESCE(input_history, '') <> '' OR COALESCE(responses_input_history, '') <> '' OR
 COALESCE(output_message, '') <> '' OR COALESCE(responses_output, '') <> '' OR
 COALESCE(tools, '') <> '' OR COALESCE(tool_calls, '') <> '' OR
 COALESCE(raw_request, '') <> '' OR COALESCE(raw_response, '') <> '' OR
 LENGTH(COALESCE(content_summary, '')) > 300)
 ORDER BY timestamp, id LIMIT ?)`
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)
	var total int64
	for range 50 {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		result := l.Writer.WithContext(ctx).Exec(prune, cutoff, batchSize)
		if missing(result.Error) {
			return 0, nil
		}
		if result.Error != nil {
			return total, result.Error
		}
		total += result.RowsAffected
		if result.RowsAffected < batchSize {
			break
		}
	}
	if l.CAS != nil {
		_, _, err := l.CAS.SweepExpired(ctx, cutoff)
		if err != nil && !errors.Is(err, context.Canceled) {
			return total, err
		}
	}
	return total, nil
}

func (l Logs) Ping(ctx context.Context) error {
	if l.Store == nil {
		return errors.New("disabled")
	}
	return l.Store.WithContext(ctx).Exec("SELECT 1").Error
}

type owner struct {
	ExternalVkId, Alias, Username, TeamName string
	KeyId, UserId                           int64
	TeamId                                  *int64
}
type record struct {
	ID, Provider, Model, Status, VirtualKeyId, VirtualKeyName, TeamName, ContentSummary, ToolCallNames                           string
	Timestamp                                                                                                                    time.Time
	Stream                                                                                                                       bool
	Latency, Cost                                                                                                                float64
	PromptTokens, CachedReadTokens, CompletionTokens, TotalTokens                                                                int64
	InputHistory, ResponsesInputHistory, OutputMessage, ResponsesOutput, Tools, ToolCalls, ErrorDetails, RawRequest, RawResponse string
	Limited                                                                                                                      bool
}

const light = "id,timestamp,provider,model,status,virtual_key_id,virtual_key_name,team_name,stream,latency,COALESCE(cost,0) AS cost,prompt_tokens,cached_read_tokens,completion_tokens,total_tokens"
const summaryCols = light + ",SUBSTR(COALESCE(content_summary, ''), 1, 320) AS content_summary,tool_call_names"
const detailCols = light + ",content_summary,tool_call_names,input_history,responses_input_history,output_message,responses_output,tools,tool_calls,error_details,raw_request,raw_response"

func (x record) tokens() (int64, int64, int64, int64, float64) {
	total := x.TotalTokens
	if total == 0 {
		total = x.PromptTokens + x.CompletionTokens
	}
	rate := 0.
	if x.PromptTokens > 0 {
		rate = float64(x.CachedReadTokens) / float64(x.PromptTokens)
	}
	return max(x.PromptTokens-x.CachedReadTokens, 0), x.CachedReadTokens, x.CompletionTokens, total, rate
}

type priceKey struct {
	provider, model string
	upstream        bool
}
type rates struct{ Input, Cached, Output float64 }
type priceCatalog map[priceKey]rates

func loadPrices(d *gorm.DB) priceCatalog {
	var rows []struct {
		Provider, ModelKey, UpstreamModel string
		Input, Cached, Output             float64
	}
	err := d.Table("models m").Joins("JOIN providers p ON p.id=m.provider_id").
		Select("p.name AS provider, m.model_key, m.upstream_model, m.input_price_per_1m AS input, m.cached_price_per_1m AS cached, m.output_price_per_1m AS output").
		Order("m.is_active DESC, m.id ASC").Scan(&rows).Error
	if err != nil {
		if missing(err) || strings.Contains(err.Error(), "no such table: models") || strings.Contains(err.Error(), "no such table: providers") {
			return nil
		}
		check(err)
	}
	prices := priceCatalog{}
	for _, r := range rows {
		// Keep the first match in active-first order for each lookup tier.
		for _, provider := range []string{strings.ToLower(r.Provider), ""} {
			for i, name := range []string{r.ModelKey, r.UpstreamModel} {
				k := priceKey{provider, strings.ToLower(name), i == 1}
				if _, ok := prices[k]; !ok && name != "" {
					prices[k] = rates{r.Input, r.Cached, r.Output}
				}
			}
		}
	}
	return prices
}

func resolveCost(x record, prices priceCatalog) float64 {
	if x.Cost > 0 || len(prices) == 0 {
		return x.Cost
	}
	lookup := func(provider, model string) (rates, bool) {
		p, ok := prices[priceKey{provider, model, false}]
		if !ok {
			p, ok = prices[priceKey{provider, model, true}]
		}
		return p, ok
	}
	model := strings.ToLower(x.Model)
	var p rates
	var ok bool
	if x.Provider != "" {
		p, ok = lookup(strings.ToLower(x.Provider), model)
	}
	prefix, rest, split := strings.Cut(model, "/")
	if !ok && split && prefix != "" {
		p, ok = lookup(prefix, rest)
	}
	if !ok {
		p, ok = lookup("", model)
	}
	if !ok && split {
		p, ok = lookup("", rest)
	}
	if !ok || (p.Input <= 0 && p.Cached <= 0 && p.Output <= 0) {
		return x.Cost
	}
	input, cached, output, _, _ := x.tokens()
	return (float64(input)*p.Input + float64(cached)*p.Cached + float64(output)*p.Output) / 1_000_000
}

func (x record) summary(o owner) M {
	i, c, r, t, h := x.tokens()
	names := []string{}
	for _, s := range strings.Split(x.ToolCallNames, ",") {
		if s = strings.TrimSpace(s); s != "" {
			names = append(names, crypto.Redact(s))
		}
	}
	var id any
	if o.KeyId > 0 {
		id = o.KeyId
	} else {
		o.Alias = x.VirtualKeyName
		o.TeamName = x.TeamName
	}
	var status any
	if x.Status == "success" {
		status = 200
	} else if x.Limited {
		status = 429
	}
	return M{"id": x.ID, "timestamp": x.Timestamp, "virtualKeyId": id, "externalVkId": x.VirtualKeyId, "keyAlias": crypto.Redact(o.Alias), "userName": o.Username, "teamId": o.TeamId, "teamName": o.TeamName, "provider": x.Provider, "model": x.Model, "status": x.Status, "httpStatus": status, "stream": x.Stream, "latencyMs": x.Latency, "inputTokens": i, "cachedTokens": c, "outputTokens": r, "totalTokens": t, "cacheHitRate": h, "costUsd": x.Cost, "contentSummary": crypto.Redact(x.ContentSummary), "toolCallNames": names, "hasError": x.Status == "error", "errorSummary": "", "messageFingerprint": ""}
}
func parse(s string) any {
	var a any
	if s != "" && json.Unmarshal([]byte(s), &a) != nil {
		return s
	}
	return a
}
func scrub(a any) any {
	switch x := a.(type) {
	case string:
		return crypto.Redact(x)
	case []any:
		for i, v := range x {
			x[i] = scrub(v)
		}
	case M:
		for k, v := range x {
			switch strings.ToLower(k) {
			case "authorization", "x-api-key", "api_key", "password", "access_token":
				x[k] = "[REDACTED]"
			default:
				x[k] = scrub(v)
			}
		}
	}
	return a
}
func short(s string, n int) string { v := []rune(s); return string(v[:min(len(v), n)]) }
func (x record) history() ([]any, string) {
	var messages []any
	for _, s := range []string{x.InputHistory, x.ResponsesInputHistory} {
		if a, ok := parse(s).([]any); ok && len(a) > 0 {
			messages = a
			break
		}
	}
	if messages == nil {
		if raw, ok := parse(x.RawRequest).(M); ok {
			messages, _ = raw["messages"].([]any)
			if messages == nil {
				messages, _ = raw["input"].([]any)
			}
			if sys := raw["system"]; sys != nil {
				messages = append([]any{M{"role": "system", "content": sys}}, messages...)
			}
		}
	}
	if messages == nil {
		messages = []any{}
	}
	b, _ := json.Marshal(messages)
	return messages, crypto.Hash(string(b))
}
func (x record) detail(o owner, redact bool) M {
	v := x.summary(o)
	a, fp := x.history()
	v["messageFingerprint"] = fp
	v["redacted"] = redact
	v["rawRequestSizeBytes"] = len(x.RawRequest)
	v["rawResponseSizeBytes"] = len(x.RawResponse)
	if redact {
		scrub(a)
	}
	blocks := []M{}
	messages := []any{}
	for _, item := range a {
		m, _ := item.(M)
		if m["role"] == "system" || m["role"] == "developer" {
			s, ok := m["content"].(string)
			if !ok {
				b, _ := json.Marshal(m["content"])
				s = string(b)
			}
			blocks = append(blocks, M{"index": len(blocks), "role": m["role"], "content": s, "charLength": len([]rune(s)), "preview": short(s, 160)})
		} else {
			if m != nil {
				s, ok := m["content"].(string)
				if !ok && m["content"] != nil {
					b, _ := json.Marshal(m["content"])
					s = string(b)
				}
				m["charLength"] = len([]rune(s))
				if tc := m["tool_calls"]; tc != nil && m["toolCalls"] == nil {
					m["toolCalls"] = tc
				}
			}
			messages = append(messages, item)
		}
	}
	v["systemBlocks"] = blocks
	v["messages"] = messages
	v["tools"] = parse(x.Tools)
	if v["tools"] == nil {
		v["tools"] = []any{}
	}
	resp := parse(x.OutputMessage)
	if resp == nil {
		resp = parse(x.ResponsesOutput)
	}
	if resp == nil {
		resp = assemble(x.RawResponse)
	}
	if calls := parse(x.ToolCalls); calls != nil {
		if resp == nil {
			resp = M{"role": "assistant"}
		}
		if m, ok := resp.(M); ok {
			m["tool_calls"] = calls
			m["toolCalls"] = calls
		}
	}
	v["responseMessage"] = resp
	v["errorDetails"] = parse(x.ErrorDetails)
	v["errorSummary"] = short(x.ErrorDetails, 200)
	if redact {
		scrub(v)
	}
	return v
}
func assemble(raw string) any {
	var text strings.Builder
	for _, line := range strings.Split(raw, "\n") {
		m, _ := parse(strings.TrimSpace(strings.TrimPrefix(line, "data:"))).(M)
		choices, _ := m["choices"].([]any)
		for _, item := range choices {
			c, _ := item.(M)
			if c["message"] != nil {
				return c["message"]
			}
			delta, _ := c["delta"].(M)
			if s, ok := delta["content"].(string); ok {
				text.WriteString(s)
			}
		}
	}
	if text.Len() == 0 {
		return nil
	}
	return M{"role": "assistant", "content": text.String()}
}
func window(q url.Values) (time.Time, time.Time) {
	end := time.Now()
	var e error
	if s := q.Get("endTime"); s != "" {
		end, e = time.Parse(time.RFC3339, s)
		require(e == nil)
	}
	start := end.Add(-24 * time.Hour)
	if s := q.Get("startTime"); s != "" {
		start, e = time.Parse(time.RFC3339, s)
		require(e == nil)
	}
	require(start.Before(end))
	return start, end
}
func missing(e error) bool {
	var p *pgconn.PgError
	return errors.As(e, &p) && p.Code == "42P01" || e != nil && strings.Contains(e.Error(), "no such table: logs")
}
func (l Logs) Read(ctx context.Context, op string, q url.Values, w http.ResponseWriter) (out any, err error) {
	defer Guard(&err)
	d := l.Control.WithContext(ctx)
	prices := loadPrices(d)
	owners := map[string]owner{}
	filter := []string{}
	for _, o := range all[owner](d.Table("virtual_key_node_bindings b").Select("b.external_vk_id,k.id key_id,k.alias,k.team_id,k.user_id,u.username,t.name team_name").Joins("JOIN virtual_keys k ON k.id=b.virtual_key_id JOIN users u ON u.id=k.user_id LEFT JOIN teams t ON t.id=k.team_id").Where("b.external_vk_id<>''")) {
		owners[o.ExternalVkId] = o
		if (q.Get("keyId") == "" || num(q.Get("keyId")) == o.KeyId) && (q.Get("teamId") == "" || o.TeamId != nil && num(q.Get("teamId")) == *o.TeamId) {
			filter = append(filter, o.ExternalVkId)
		}
	}
	start, end := window(q)
	p, n := Page(q)
	items := []M{}
	var total int64
	var db *gorm.DB
	detail := strings.HasPrefix(op, "detail/")
	if l.Store != nil {
		db = l.Store.WithContext(ctx).Table("logs")
		if detail {
			db = db.Where("id=?", strings.TrimPrefix(op, "detail/"))
		} else {
			db = db.Where("timestamp>=? AND timestamp<?", start, end)
			if q.Get("keyId") != "" || q.Get("teamId") != "" {
				db = db.Where("virtual_key_id IN ?", filter)
			}
			for _, k := range []string{"model", "status"} {
				if v := q.Get(k); v != "" {
					db = db.Where(k+"=?", v)
				}
			}
			if v := q.Get("search"); v != "" {
				like := "%" + strings.ToLower(v) + "%"
				db = db.Where("lower(content_summary) LIKE ? OR lower(model) LIKE ? OR lower(virtual_key_name) LIKE ? OR id=?", like, like, like, v)
			}
		}
	}
	if op == "logs" {
		if db != nil {
			e := db.Session(&gorm.Session{}).Count(&total).Error
			if !missing(e) {
				check(e)
				for _, x := range all[record](db.Select(summaryCols).Order("timestamp desc,id").Offset((p - 1) * n).Limit(n)) {
					x.Cost = resolveCost(x, prices)
					item := x.summary(owners[x.VirtualKeyId])
					item["contentSummary"] = short(item["contentSummary"].(string), 300)
					items = append(items, item)
				}
			}
		}
		return M{"items": items, "total": total, "page": p, "pageSize": n}, nil
	}
	if detail {
		if db == nil {
			return nil, gorm.ErrRecordNotFound
		}
		var x record
		e := db.Select(detailCols).Take(&x).Error
		if missing(e) {
			return nil, gorm.ErrRecordNotFound
		}
		check(e)
		x.Cost = resolveCost(x, prices)
		x.Limited = limited(x)
		fp, _ := x.manifestFP()
		if l.CAS != nil {
			for _, field := range x.payloads() {
				*field.value, e = l.CAS.Hydrate(ctx, *field.value)
				if e != nil {
					return nil, e
				}
			}
		}
		v := x.detail(owners[x.VirtualKeyId], q.Get("redact") != "false")
		if fp != "" {
			v["messageFingerprint"] = fp
		}
		return v, nil
	}
	if op == "export" {
		return nil, l.export(ctx, db, owners, prices, q, w)
	}
	return usage(d, db, owners, prices, op, q, end.Sub(start).Minutes()), nil
}
func limited(x record) bool {
	s := strings.ToLower(x.ErrorDetails)
	return x.Status == "error" && (strings.Contains(s, "429") || strings.Contains(s, "rate_limit"))
}
func each(db *gorm.DB, cols string, fn func(record) error) error {
	if db == nil {
		return nil
	}
	e := scanRecords(db, cols, fn)
	if missing(e) {
		return nil
	}
	return e
}
func scanRecords(db *gorm.DB, cols string, fn func(record) error) error {
	rows, e := db.Select(cols).Rows()
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var x record
		if e = db.ScanRows(rows, &x); e != nil {
			return e
		}
		if e = fn(x); e != nil {
			return e
		}
	}
	return rows.Err()
}
func (l Logs) export(ctx context.Context, db *gorm.DB, owners map[string]owner, prices priceCatalog, q url.Values, w http.ResponseWriter) error {
	format := q.Get("format")
	require(format == "" || format == "csv" || format == "ndjson")
	header := strings.Fields("log_id timestamp key_id key_alias user_id team_id team_name provider model status input_tokens cached_tokens output_tokens total_tokens cost_usd latency_ms message_fingerprint")
	cw := csv.NewWriter(w)
	enc := json.NewEncoder(w)
	w.Header().Set("Content-Type", "application/x-ndjson")
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		check(cw.Write(header))
	}
	e := each(db, light+",input_history,responses_input_history,raw_request", func(x record) error {
		o := owners[x.VirtualKeyId]
		fp, ok := x.manifestFP()
		if !ok {
			if l.CAS != nil && !hasHistory(x.InputHistory) && !hasHistory(x.ResponsesInputHistory) {
				var err error
				x.RawRequest, err = l.CAS.Hydrate(ctx, x.RawRequest)
				if err != nil {
					return err
				}
			}
			_, fp = x.history()
		}
		i, c, r, t, _ := x.tokens()
		var team, key, user any
		if o.TeamId != nil {
			team = *o.TeamId
		}
		if o.KeyId != 0 {
			key = o.KeyId
			user = o.UserId
		} else {
			o.Alias = x.VirtualKeyName
			o.TeamName = x.TeamName
		}
		values := []any{x.ID, x.Timestamp.Format(time.RFC3339Nano), key, crypto.Redact(o.Alias), user, team, o.TeamName, x.Provider, x.Model, x.Status, i, c, r, t, resolveCost(x, prices), x.Latency, fp}
		if format == "csv" {
			a := make([]string, len(header))
			for i, v := range values {
				if v != nil {
					a[i] = fmt.Sprint(v)
					if strings.ContainsAny(a[i][:min(1, len(a[i]))], "=+-@") {
						a[i] = "'" + a[i]
					}
				}
			}
			return cw.Write(a)
		}
		row := M{}
		for i, k := range header {
			row[k] = values[i]
		}
		return enc.Encode(row)
	})
	cw.Flush()
	if e != nil {
		return e
	}
	return cw.Error()
}
