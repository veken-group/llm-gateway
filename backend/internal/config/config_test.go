package config

import "testing"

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
