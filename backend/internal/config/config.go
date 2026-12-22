package config

import (
	"errors"
	"github.com/closeai/backend/internal/crypto"
	"github.com/ronannnn/infra/security/authn/jwt"
	"os"
)

type Config struct {
	DSN, Logs, Addr, Admin, Password, Node, URL, Username, Secret string
	Box                                                           crypto.Box
	Access                                                        jwt.AccessConfig
	Refresh                                                       jwt.RefreshConfig
}

func Load() (Config, error) {
	env := func(k string) string { return os.Getenv("CLOSEAI_" + k) }
	c := Config{DSN: env("DB_DSN"), Logs: env("BIFROST_LOGS_DSN"), Addr: env("HTTP_ADDR"), Admin: env("ADMIN_USERNAME"), Password: env("ADMIN_PASSWORD"), Node: env("DEFAULT_NODE_NAME"), URL: env("DEFAULT_NODE_URL"), Username: os.Getenv("BIFROST_ADMIN_USERNAME"), Secret: os.Getenv("BIFROST_ADMIN_PASSWORD")}
	if c.Addr == "" {
		c.Addr = ":8090"
	}
	if c.DSN == "" || (c.Admin == "") != (c.Password == "") || (c.URL == "") != (c.Node == "") || (c.Username == "") != (c.Secret == "") {
		return c, errors.New("missing DSN or incomplete bootstrap configuration")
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
