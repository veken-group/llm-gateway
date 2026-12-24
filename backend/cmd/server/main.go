package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/llm-gateway/backend/internal/adapter/bifrost"
	"github.com/llm-gateway/backend/internal/config"
	"github.com/llm-gateway/backend/internal/handler"
	"github.com/llm-gateway/backend/internal/service"
	"github.com/llm-gateway/backend/internal/worker"
	"github.com/llm-gateway/backend/migrations"
	"github.com/llm-gateway/logcas"
	"github.com/ronannnn/infra/components/log"
	"github.com/ronannnn/infra/http/server"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run() error {
	only := flag.Bool("migrate-only", false, "apply database migrations then exit")
	backfill := flag.Bool("backfill-cas", false, "compact legacy log bodies then exit")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if *backfill {
		if *only {
			return fmt.Errorf("choose one migration mode")
		}
		cfg, e := logcas.ConfigFromEnv()
		if e != nil {
			return e
		}
		if !cfg.Enabled() || config.LogsDSN() == "" {
			return fmt.Errorf("CAS and logs DSN required")
		}
		cas, e := logcas.NewFromConfig(cfg)
		if e != nil {
			return e
		}
		defer cas.Close()
		pg, e := pgx.ParseConfig(config.LogsDSN())
		if e != nil {
			return fmt.Errorf("invalid logs DSN")
		}
		writer, closeWriter, e := openWriter(pg)
		if e != nil {
			return e
		}
		defer closeWriter()
		stats, e := (service.Logs{Writer: writer, CAS: cas}).BackfillCAS(ctx, 100)
		if e != nil {
			return e
		}
		return json.NewEncoder(os.Stdout).Encode(stats)
	}
	l, e := log.New(&log.Cfg{Level: "info", Format: "json", LogInConsole: true})
	if e != nil {
		return e
	}
	defer l.Sync()
	dsn := config.DatabaseDSN()
	if dsn == "" {
		return fmt.Errorf("LLM_GATEWAY_DB_DSN required")
	}
	d, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		return fmt.Errorf("control database unavailable")
	}
	pool, e := d.DB()
	if e != nil {
		return e
	}
	defer pool.Close()
	pool.SetMaxOpenConns(24)
	if e = migrations.Run(d.WithContext(ctx)); e != nil || *only {
		return e
	}
	c, e := config.Load()
	if e != nil {
		return e
	}
	cas, e := logcas.NewFromConfig(c.CAS)
	if e != nil {
		return e
	}
	defer cas.Close()
	logs := service.Logs{Control: d, CAS: cas}
	if c.Logs != "" {
		cfg, e := pgx.ParseConfig(c.Logs)
		if e != nil {
			return fmt.Errorf("invalid logs DSN")
		}
		if c.LogBodyRetentionDays > 0 {
			var closeWriter func()
			logs.Writer, closeWriter, e = openWriter(cfg)
			if e != nil {
				return e
			}
			defer closeWriter()
		}
		cfg.RuntimeParams["default_transaction_read_only"] = "on"
		sql := stdlib.OpenDB(*cfg)
		defer sql.Close()
		sql.SetMaxOpenConns(8)
		logs.Store, e = gorm.Open(postgres.New(postgres.Config{Conn: sql}), &gorm.Config{DisableAutomaticPing: true, Logger: logger.Default.LogMode(logger.Silent)})
		if e != nil {
			return e
		}
	}
	s := &service.Service{DB: d, Box: c.Box, Factory: bifrost.New}
	id, e := service.Bootstrap(d, c)
	if e != nil {
		return e
	}
	if id != 0 {
		go func() {
			if e := s.Probe(ctx, id); e != nil {
				l.Warn("initial health probe failed")
			}
		}()
	}
	router, e := handler.New(s, logs, c, l)
	if e != nil {
		return e
	}
	srv, e := server.New(server.Config{Addr: c.Addr, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 90 * time.Second, ShutdownTimeout: 20 * time.Second, MaxHeaderBytes: 1 << 20}, router)
	if e != nil {
		return e
	}
	stop, e := worker.Start(ctx, s, l, logs, c.LogBodyRetentionDays)
	if e != nil {
		return e
	}
	defer stop()
	return srv.Run(ctx)
}

func openWriter(cfg *pgx.ConnConfig) (*gorm.DB, func(), error) {
	c := cfg.Copy()
	delete(c.RuntimeParams, "default_transaction_read_only")
	pool := stdlib.OpenDB(*c)
	pool.SetMaxOpenConns(2)
	db, e := gorm.Open(postgres.New(postgres.Config{Conn: pool}), &gorm.Config{DisableAutomaticPing: true, Logger: logger.Default.LogMode(logger.Silent)})
	closePool := func() { _ = pool.Close() }
	if e != nil {
		closePool()
		return nil, nil, e
	}
	return db, closePool, nil
}
