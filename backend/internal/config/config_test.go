package config

import (
	"strings"
	"testing"
)

func TestEnvironmentPrecedence(t *testing.T) {
	for _, key := range []string{
		"DB_DSN", "BIFROST_LOGS_DSN", "HTTP_ADDR", "ADMIN_USERNAME", "ADMIN_PASSWORD",
		"DEFAULT_NODE_NAME", "DEFAULT_NODE_URL", "MASTER_KEY", "JWT_ACCESS_SECRET", "JWT_REFRESH_SECRET",
	} {
		t.Run(key, func(t *testing.T) {
			t.Setenv("CLOSEAI_"+key, "legacy")
			t.Setenv("LLM_GATEWAY_"+key, "")
			if env(key) != "legacy" {
				t.Fatal("missing legacy fallback")
			}
			t.Setenv("LLM_GATEWAY_"+key, "primary")
			if env(key) != "primary" {
				t.Fatal("primary value should win")
			}
		})
	}
}

func TestLogBodyRetentionDays(t *testing.T) {
	t.Setenv("LLM_GATEWAY_DB_DSN", "test")
	t.Setenv("LLM_GATEWAY_MASTER_KEY", strings.Repeat("a", 64))
	t.Setenv("LLM_GATEWAY_JWT_ACCESS_SECRET", strings.Repeat("b", 32))
	t.Setenv("LLM_GATEWAY_JWT_REFRESH_SECRET", strings.Repeat("c", 32))
	for _, tc := range []struct {
		primary, legacy string
		want            int
	}{
		{"", "", 14}, {"", "9", 9}, {"7", "9", 7}, {"0", "9", 0}, {"-1", "", -1}, {"oops", "", -1}, {"", "bad", -1},
	} {
		t.Setenv("LLM_GATEWAY_LOG_BODY_RETENTION_DAYS", tc.primary)
		t.Setenv("CLOSEAI_LOG_BODY_RETENTION_DAYS", tc.legacy)
		c, err := Load()
		if tc.want < 0 {
			if err == nil || !strings.Contains(err.Error(), "LOG_BODY_RETENTION_DAYS") {
				t.Errorf("%+v: %v", tc, err)
			}
		} else if err != nil || c.LogBodyRetentionDays != tc.want {
			t.Errorf("%+v: got %d, %v", tc, c.LogBodyRetentionDays, err)
		}
	}
}
