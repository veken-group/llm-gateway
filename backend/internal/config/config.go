package config

import (
	"errors"
	"github.com/llm-gateway/backend/internal/crypto"
	"github.com/llm-gateway/logcas"
	"github.com/ronannnn/infra/security/authn/jwt"
	"os"
	"strconv"
)

type Config struct {
	CAS                                                           logcas.Config
	LogBodyRetentionDays                                          int
	DSN, Logs, Addr, Admin, Password, Node, URL, Username, Secret string
	Box                                                           crypto.Box
	Access                                                        jwt.AccessConfig
	Refresh                                                       jwt.RefreshConfig
}

func env(k string) string {
	if v := os.Getenv("LLM_GATEWAY_" + k); v != "" {
		return v
	}
	return os.Getenv("CLOSEAI_" + k)
}

// DatabaseDSN is also used before loading the full server configuration for migrations.
func DatabaseDSN() string { return env("DB_DSN") }

func LogsDSN() string { return env("BIFROST_LOGS_DSN") }
func Load() (Config, error) {
	c := Config{DSN: DatabaseDSN(), Logs: LogsDSN(), Addr: env("HTTP_ADDR"), Admin: env("ADMIN_USERNAME"), Password: env("ADMIN_PASSWORD"), Node: env("DEFAULT_NODE_NAME"), URL: env("DEFAULT_NODE_URL"), Username: os.Getenv("BIFROST_ADMIN_USERNAME"), Secret: os.Getenv("BIFROST_ADMIN_PASSWORD")}
	var err error
	c.CAS, err = logcas.ConfigFromEnv()
	if err != nil {
		return c, err
	}
	c.LogBodyRetentionDays = 14
	if raw := env("LOG_BODY_RETENTION_DAYS"); raw != "" {
		days, err := strconv.Atoi(raw)
		if err != nil || days < 0 {
			return c, errors.New("LLM_GATEWAY_LOG_BODY_RETENTION_DAYS must be a non-negative integer")
		}
		c.LogBodyRetentionDays = days
	}
	if c.Addr == "" {
		c.Addr = ":8090"
	}
	if c.DSN == "" || (c.Admin == "") != (c.Password == "") || (c.URL == "") != (c.Node == "") || (c.Username == "") != (c.Secret == "") {
		return c, errors.New("missing LLM_GATEWAY_DB_DSN or incomplete bootstrap configuration")
	}
	b, e := crypto.New(env("MASTER_KEY"))
	if e != nil {
		return c, e
	}
	c.Box = b
	c.Access = jwt.AccessConfig{Enabled: true, AccessTokenMinuteDuration: 30, AccessTokenSecret: env("JWT_ACCESS_SECRET")}
	c.Refresh = jwt.RefreshConfig{RefreshTokenMinuteDuration: 10080, RefreshTokenSecret: env("JWT_REFRESH_SECRET")}
	return c, jwt.ValidateConfigs(&c.Access, &c.Refresh)
}
