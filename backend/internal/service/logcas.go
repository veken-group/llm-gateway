package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/llm-gateway/logcas"
	"gorm.io/gorm"
	"strings"
)

type BackfillStats struct {
	Rows         int64 `json:"rows"`
	BlobsWritten int64 `json:"blobsWritten"`
	RawBytes     int64 `json:"rawBytes"`
}
type payload struct {
	name  string
	value *string
	array bool
}

func (x *record) payloads() []payload {
	return []payload{
		{"input_history", &x.InputHistory, true}, {"responses_input_history", &x.ResponsesInputHistory, true},
		{"tools", &x.Tools, false}, {"output_message", &x.OutputMessage, false}, {"responses_output", &x.ResponsesOutput, false},
		{"tool_calls", &x.ToolCalls, false}, {"raw_request", &x.RawRequest, false}, {"raw_response", &x.RawResponse, false},
	}
}

func hasHistory(s string) bool { a, _ := parse(s).([]any); return len(a) > 0 }
func (x record) manifestFP() (string, bool) {
	for _, s := range []string{x.InputHistory, x.ResponsesInputHistory} {
		if fp, ok := logcas.ExtractFingerprint(s); ok {
			return fp, true
		}
		if hasHistory(s) {
			break
		}
	}
	return "", false
}

func (l Logs) BackfillCAS(ctx context.Context, batchSize int) (BackfillStats, error) {
	var stats BackfillStats
	if l.Writer == nil || l.CAS == nil {
		return stats, errors.New("CAS and writable logs database required")
	}
	if batchSize <= 0 {
		batchSize = 100
	}
	db := l.Writer.WithContext(ctx).Table("logs")
	cols := []string{"id", "timestamp", "content_summary"}
	conditions := []string{"LENGTH(COALESCE(content_summary,'')) > 300"}
	var cursor record
	for _, p := range cursor.payloads() {
		cols = append(cols, p.name)
		// Byte thresholds must agree with len(string) even for multibyte UTF-8.
		size := "OCTET_LENGTH(" + p.name + ")"
		if db.Dialector.Name() == "sqlite" {
			size = "LENGTH(CAST(" + p.name + " AS BLOB))"
		}
		minBytes := l.CAS.InlineThresholdBytes()
		if p.name == "tools" {
			minBytes = 512
		}
		if p.array {
			minBytes = 1
		}
		conditions = append(conditions, fmt.Sprintf(`(%s >= %d AND SUBSTR(%s,1,13) <> '{"_cas_v1":1,')`, size, minBytes, p.name))
	}
	for first := true; ; first = false {
		q := db.Session(&gorm.Session{}).Select(cols).Where("(" + strings.Join(conditions, " OR ") + ")")
		if !first {
			q = q.Where("(timestamp,id) > (?,?)", cursor.Timestamp, cursor.ID)
		}
		var rows []record
		if err := q.Order("timestamp,id").Limit(batchSize).Find(&rows).Error; err != nil {
			return stats, err
		}
		if len(rows) == 0 {
			return stats, nil
		}
		for _, x := range rows {
			updates := map[string]any{}
			query := db.Session(&gorm.Session{}).Where("id = ?", x.ID)
			for _, p := range x.payloads() {
				var out string
				var st logcas.CompactStats
				var err error
				if p.array {
					out, st, err = l.CAS.CompactArray(ctx, *p.value)
				} else {
					threshold := l.CAS.InlineThresholdBytes()
					if p.name == "tools" {
						threshold = 512
					}
					out, st, err = l.CAS.CompactBlob(ctx, *p.value, threshold)
				}
				if err != nil {
					return stats, fmt.Errorf("log %s column %s: %w", x.ID, p.name, err)
				}
				if out != *p.value {
					updates[p.name] = out
					query = query.Where(p.name+" = ?", *p.value)
				}
				stats.BlobsWritten += st.BlobsWritten
				stats.RawBytes += st.RawBytes
			}
			if s := logcas.TruncateRunes(x.ContentSummary, 300); s != x.ContentSummary {
				updates["content_summary"] = s
				query = query.Where("content_summary = ?", x.ContentSummary)
			}
			if len(updates) > 0 {
				result := query.UpdateColumns(updates)
				if result.Error != nil {
					return stats, result.Error
				}
				stats.Rows += result.RowsAffected
			}
		}
		if len(rows) < batchSize {
			return stats, nil
		}
		cursor = rows[len(rows)-1]
	}
}
