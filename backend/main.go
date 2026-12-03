package main

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"

	"goyave.dev/goyave/v5"
	"goyave.dev/goyave/v5/config"
	"goyave.dev/goyave/v5/util/fsutil"
)

// Le build du frontend (Vite) est copié dans ./dist avant la compilation,
// puis embarqué directement dans le binaire.
//
//go:embed all:dist
var distFS embed.FS

const (
	defaultMemLimitBytes = 48 << 20 // 48 MiB (conteneur bridé à 64 Mo)
	defaultGCPercent     = 50       // GC plus fréquent pour garder une empreinte RAM minimale
	challengeBudgetMB    = 300
)

type memoryMetrics struct {
	AllocBytes          uint64 `json:"allocBytes"`
	HeapInuseBytes      uint64 `json:"heapInuseBytes"`
	SysBytes            uint64 `json:"sysBytes"`
	HeapObjects         uint64 `json:"heapObjects"`
	NumGC               uint32 `json:"numGC"`
	Goroutines          int    `json:"goroutines"`
	MemLimitBytes       int64  `json:"memLimitBytes"`
	BudgetMB            int    `json:"budgetMB"`
	PrecompressedAssets bool   `json:"precompressedAssets"`
}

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

	server, err := goyave.New(goyave.Options{Config: cfg})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	dist, err := fsutil.NewEmbed(distFS).Sub("dist")
	if err != nil {
		server.Logger.Error(err)
		os.Exit(1)
	}
	hasPrecompressed := fsutil.FileExists(dist, "index.html.gz")

	server.RegisterRoutes(func(_ *goyave.Server, router *goyave.Router) {
		api := router.Subrouter("/api")
		api.Get("/status", func(response *goyave.Response, _ *goyave.Request) {
			response.JSON(http.StatusOK, map[string]string{"message": "OK"})
		})
		api.Get("/metrics/memory", func(response *goyave.Response, _ *goyave.Request) {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			response.Header().Set("Cache-Control", "no-store")
			response.JSON(http.StatusOK, memoryMetrics{
				AllocBytes:          m.Alloc,
				HeapInuseBytes:      m.HeapInuse,
				SysBytes:            m.Sys,
				HeapObjects:         m.HeapObjects,
				NumGC:               m.NumGC,
				Goroutines:          runtime.NumGoroutine(),
				MemLimitBytes:       memLimit,
				BudgetMB:            challengeBudgetMB,
				PrecompressedAssets: hasPrecompressed,
			})
		})

		router.Get("/{resource:.*}", spaHandler(dist))
	})

	server.Logger.Info("Server listening", "host", cfg.GetString("server.host"), "port", cfg.GetInt("server.port"))
	if err := server.Start(); err != nil {
		server.Logger.Error(err)
		os.Exit(2)
	}
}

// spaHandler sert les fichiers statiques du frontend (en privilégiant les versions
// pré-compressées .gz embarquées pour zéro allocation de compression à la volée)
// et renvoie index.html pour toute route inconnue (compatible vue-router en mode history).
func spaHandler(dist fs.StatFS) goyave.Handler {
	return func(response *goyave.Response, request *goyave.Request) {
		path := strings.TrimPrefix(request.RouteParams["resource"], "/")
		if path == "" || strings.Contains(path, "..") || strings.HasSuffix(path, ".gz") || !fsutil.FileExists(dist, path) || fsutil.IsDirectory(dist, path) {
			path = "index.html"
		}
		if !fsutil.FileExists(dist, path) {
			response.Status(http.StatusNotFound)
			return
		}

		headers := response.Header()
		headers.Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(path, "assets/") {
			headers.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			headers.Set("Cache-Control", "no-cache")
		}

		gzPath := path + ".gz"
		if strings.Contains(request.Header().Get("Accept-Encoding"), "gzip") && fsutil.FileExists(dist, gzPath) {
			if servePrecompressed(response, dist, path, gzPath) {
				return
			}
		}

		response.File(dist, path)
	}
}

func servePrecompressed(response *goyave.Response, dist fs.StatFS, originalPath, gzPath string) bool {
	f, err := dist.Open(gzPath)
	if err != nil {
		return false
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return false
	}

	contentType := mime.TypeByExtension(filepath.Ext(originalPath))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	headers := response.Header()
	headers.Set("Content-Type", contentType)
	headers.Set("Content-Encoding", "gzip")
	headers.Set("Vary", "Accept-Encoding")
	headers.Set("Content-Length", strconv.FormatInt(info.Size(), 10))

	response.WriteHeader(http.StatusOK)
	_, _ = io.Copy(response, f)
	return true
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
