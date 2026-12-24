package main

import (
	"cmp"
	"context"
	"embed"
	"flag"
	"os"
	"strings"
	"time"
	_ "time/tzdata" // Calendar log periods need IANA zones and the Alpine image ships none; clickhouse-go embeds this too, but do not rely on that

	_ "go.uber.org/automaxprocs" // Automatically set GOMAXPROCS based on container cgroup limits

	"github.com/llm-gateway/gateway/casstore"
	bifrost "github.com/maximhq/bifrost/core"
	schemas "github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/logstore"
	"github.com/maximhq/bifrost/transports/v2/bifrost-http/handlers"
	"github.com/maximhq/bifrost/transports/v2/bifrost-http/lib"
	"github.com/maximhq/bifrost/transports/v2/bifrost-http/profiling"
	bifrostServer "github.com/maximhq/bifrost/transports/v2/bifrost-http/server"
)

//go:embed all:ui
var uiContent embed.FS

var Version string

var logger = bifrost.NewDefaultLogger(schemas.LogLevelInfo)
var server *bifrostServer.BifrostHTTPServer

func init() {
	if Version == "" {
		Version = "v2.9.2"
	}
	// Set default host from environment variable or use localhost
	defaultHost := os.Getenv("BIFROST_HOST")
	if defaultHost == "" {
		defaultHost = cmp.Or(os.Getenv("APP_HOST"), bifrostServer.DefaultHost)
	}
	defaultLogLevel := strings.ToLower(os.Getenv("LOG_LEVEL"))
	if defaultLogLevel == "" {
		defaultLogLevel = bifrostServer.DefaultLogLevel
	}
	// Initializing server
	server = bifrostServer.NewBifrostHTTPServer(Version, uiContent)
	// Updating server properties from flags
	flag.StringVar(&server.Port, "port", cmp.Or(os.Getenv("APP_PORT"), bifrostServer.DefaultPort), "Port to run the server on")
	flag.StringVar(&server.Host, "host", defaultHost, "Host to bind the server to (default: localhost, override with BIFROST_HOST env var)")
	flag.StringVar(&server.AppDir, "app-dir", cmp.Or(os.Getenv("APP_DIR"), bifrostServer.DefaultAppDir), "Application data directory (contains config.json and logs)")
	flag.StringVar(&server.BasePath, "base-path", os.Getenv("BIFROST_BASE_PATH"), "URL path prefix to serve under behind a reverse proxy, e.g. /bifrost (default: none, override with BIFROST_BASE_PATH env var or server.base_path in config.json; \"/\" forces the domain root over config.json)")
	flag.StringVar(&server.LogLevel, "log-level", defaultLogLevel, "Logger level (debug, info, warn, error). Default is info.")
	flag.StringVar(&server.LogOutputStyle, "log-style", cmp.Or(os.Getenv("LOG_STYLE"), bifrostServer.DefaultLogOutputStyle), "Logger output type (json or pretty). Default is JSON.")
}

// main is the entry point of the application.
func main() {
	// Parse command line flags
	flag.Parse()

	pprofServer := profiling.Start()

	// Configure logger from flags
	logger.SetOutputType(schemas.LoggerOutputType(server.LogOutputStyle))
	logger.SetLevel(schemas.LogLevel(server.LogLevel))
	// Setting up logger
	lib.SetLogger(logger)
	bifrostServer.SetLogger(logger)
	handlers.SetLogger(logger)

	ctx := context.Background()
	t := time.Now()
	logstore.SetLogStoreWrapper(casstore.WrapFromEnv)
	err := server.Bootstrap(ctx)
	if err != nil {
		logger.Error("failed to bootstrap server: %v", err)
		os.Exit(1)
	}
	logger.Info("Time spent in Bifrost server bootstrap %d ms", time.Since(t).Milliseconds())
	err = server.Start()
	if err != nil {
		logger.Error("failed to start server: %v", err)
		os.Exit(1)
	}
	// server.Start() blocks until SIGINT/SIGTERM triggers graceful shutdown, so
	// by here the main server is draining/done. Shut the pprof server down too
	// to let any in-flight profile requests finish instead of being killed.
	if pprofServer != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if err := pprofServer.Shutdown(shutdownCtx); err != nil {
			logger.Warn("pprof server shutdown error: %v", err)
		}
	}
	logger.Info("🏁 server stopped")
}
