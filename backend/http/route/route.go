// Package route déclare toutes les routes de l'application.
package route

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"goyave.dev/goyave/v5"
	"goyave.dev/goyave/v5/cors"
	"goyave.dev/goyave/v5/middleware/parse"
	"goyave.dev/goyave/v5/util/fsutil"

	"nuitdelinfo/backend/http/controller"
	"nuitdelinfo/backend/internal/service"
)

// Register enregistre l'API REST sous /api, le serveur MCP sur /mcp et le
// frontend embarqué sur le reste.
func Register(svc *service.Service, dist fs.StatFS, mcpHandler http.Handler, memLimit int64) func(*goyave.Server, *goyave.Router) {
	return func(_ *goyave.Server, router *goyave.Router) {
		api := router.Subrouter("/api")
		api.CORS(cors.Default())
		api.Middleware(&parse.Middleware{MaxUploadSize: 1})

		api.Controller(controller.NewQG(svc))
		api.Controller(controller.NewExplorer(svc))
		api.Controller(controller.NewMission(svc))
		api.Controller(controller.NewAlert(svc))
		api.Controller(&controller.Metrics{MemLimit: memLimit, Precompressed: fsutil.FileExists(dist, "index.html.gz")})

		// Serveur MCP (transport Streamable HTTP). Le handler du SDK gère
		// lui-même le corps des requêtes : pas de middleware parse ici.
		mcp := router.Subrouter("/mcp")
		mcp.CORS(&cors.Options{
			AllowedOrigins: []string{"*"},
			AllowedMethods: []string{http.MethodGet, http.MethodPost, http.MethodDelete, http.MethodOptions},
			AllowedHeaders: []string{"Authorization", "Content-Type", "Accept", "Mcp-Session-Id", "Mcp-Protocol-Version", "Last-Event-ID"},
			ExposedHeaders: []string{"Mcp-Session-Id", "WWW-Authenticate"},
			MaxAge:         12 * time.Hour,
		})
		mcp.Route([]string{http.MethodGet, http.MethodPost, http.MethodDelete}, "/", func(response *goyave.Response, request *goyave.Request) {
			mcpHandler.ServeHTTP(response, request.Request())
		})

		router.Get("/{resource:.*}", spaHandler(dist))
	}
}

// spaHandler sert les fichiers statiques du frontend et renvoie index.html
// pour toute route inconnue (compatible vue-router en mode history).
// Les versions .gz pré-compressées au build sont servies telles quelles
// aux navigateurs qui les acceptent : aucune compression à la volée.
func spaHandler(dist fs.StatFS) goyave.Handler {
	return func(response *goyave.Response, request *goyave.Request) {
		path := strings.TrimPrefix(request.RouteParams["resource"], "/")
		if path == "api" || strings.HasPrefix(path, "api/") {
			response.JSON(http.StatusNotFound, map[string]string{"error": "route inconnue"})
			return
		}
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
			// Les fichiers générés par Vite ont un hash dans leur nom.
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
