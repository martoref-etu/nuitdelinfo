package main

import (
	"context"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"

	"goyave.dev/goyave/v5"
	"goyave.dev/goyave/v5/config"
	"goyave.dev/goyave/v5/util/fsutil"

	"nuitdelinfo/backend/http/route"
	"nuitdelinfo/backend/internal/mcpserver"
	"nuitdelinfo/backend/internal/service"
)

// Le build du frontend (Vite) est copié dans ./dist avant la compilation,
// puis embarqué directement dans le binaire.
//
//go:embed all:dist
var distFS embed.FS

const (
	defaultMemLimitBytes = 48 << 20 // 48 MiB (conteneur bridé à 64 Mo)
	defaultGCPercent     = 50       // GC plus fréquent pour garder une empreinte RAM minimale
)

func configureMemoryProfile() int64 {
	// Respecte GOMEMLIMIT si défini dans l'environnement, sinon applique 48 MiB.
	var limit int64
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(defaultMemLimitBytes)
		limit = defaultMemLimitBytes
	} else {
		limit = debug.SetMemoryLimit(-1)
	}

	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(defaultGCPercent)
	}
	return limit
}

func main() {
	memLimit := configureMemoryProfile()

	cfg := config.LoadDefault()
	cfg.Set("app.name", "nuitdelinfo")
	cfg.Set("app.environment", getEnv("APP_ENV", "production"))
	cfg.Set("app.debug", getEnv("APP_DEBUG", "false") == "true")
	cfg.Set("server.host", getEnv("HOST", "0.0.0.0"))
	cfg.Set("server.port", getEnvInt("PORT", 8080))
	// Pas de timeout d'écriture : le flux temps réel (SSE) reste ouvert.
	// Les timeouts de lecture et d'inactivité restent actifs.
	cfg.Set("server.writeTimeout", 0)

	server, err := goyave.New(goyave.Options{Config: cfg})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	svc, err := service.New(service.Config{
		DataFile:    filepath.Join(getEnv("DATA_DIR", "data"), "state.json"),
		CampLat:     getEnvFloat("CAMP_LAT", 44.9137), // IUT de Valence par défaut
		CampLon:     getEnvFloat("CAMP_LON", 4.9155),
		WeatherMode: getEnv("WEATHER_MODE", "auto"),
		SeedDemo:    getEnv("SEED_DEMO", "true") == "true",
	}, server.Logger)
	if err != nil {
		server.Logger.Error(err)
		os.Exit(1)
	}

	dist, err := fsutil.NewEmbed(distFS).Sub("dist")
	if err != nil {
		server.Logger.Error(err)
		os.Exit(1)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go svc.Run(ctx)
	server.RegisterShutdownHook(func(s *goyave.Server) {
		cancel()
		if err := svc.Flush(); err != nil {
			s.Logger.Error(err)
		}
	})
	server.RegisterSignalHook()
	mcpSrv := mcpserver.New(svc, server.Logger, mcpserver.Config{
		Token:     os.Getenv("MCP_TOKEN"),
		ReadToken: os.Getenv("MCP_READ_TOKEN"),
	})
	server.RegisterRoutes(route.Register(svc, dist, mcpSrv.Handler(), memLimit))

	server.Logger.Info("Server listening", "host", cfg.GetString("server.host"), "port", cfg.GetInt("server.port"))
	if err := server.Start(); err != nil {
		server.Logger.Error(err)
		os.Exit(2)
	}
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return v
	}
	return fallback
}

func getEnvFloat(key string, fallback float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(key), 64); err == nil {
		return v
	}
	return fallback
}
