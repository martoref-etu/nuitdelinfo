package main

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"os"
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

func main() {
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

	server.RegisterRoutes(func(_ *goyave.Server, router *goyave.Router) {
		api := router.Subrouter("/api")
		api.Get("/status", func(response *goyave.Response, _ *goyave.Request) {
			response.JSON(http.StatusOK, map[string]string{"message": "OK"})
		})

		router.Get("/{resource:.*}", spaHandler(dist))
	})

	server.Logger.Info("Server listening", "host", cfg.GetString("server.host"), "port", cfg.GetInt("server.port"))
	if err := server.Start(); err != nil {
		server.Logger.Error(err)
		os.Exit(2)
	}
}

// spaHandler sert les fichiers statiques du frontend et renvoie index.html
// pour toute route inconnue (compatible vue-router en mode history).
func spaHandler(dist fs.StatFS) goyave.Handler {
	return func(response *goyave.Response, request *goyave.Request) {
		path := strings.TrimPrefix(request.RouteParams["resource"], "/")
		if path == "" || strings.Contains(path, "..") || !fsutil.FileExists(dist, path) || fsutil.IsDirectory(dist, path) {
			path = "index.html"
		}
		if !fsutil.FileExists(dist, path) {
			response.Status(http.StatusNotFound)
			return
		}
		response.File(dist, path)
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
