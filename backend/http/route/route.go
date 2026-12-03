// Package route déclare toutes les routes de l'application.
package route

import (
	"io/fs"
	"net/http"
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
func Register(svc *service.Service, dist fs.StatFS, mcpHandler http.Handler) func(*goyave.Server, *goyave.Router) {
	return func(_ *goyave.Server, router *goyave.Router) {
		api := router.Subrouter("/api")
		api.CORS(cors.Default())
		api.Middleware(&parse.Middleware{MaxUploadSize: 1})

		api.Controller(controller.NewQG(svc))
		api.Controller(controller.NewExplorer(svc))
		api.Controller(controller.NewMission(svc))
		api.Controller(controller.NewAlert(svc))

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
func spaHandler(dist fs.StatFS) goyave.Handler {
	return func(response *goyave.Response, request *goyave.Request) {
		path := strings.TrimPrefix(request.RouteParams["resource"], "/")
		if path == "api" || strings.HasPrefix(path, "api/") {
			response.JSON(http.StatusNotFound, map[string]string{"error": "route inconnue"})
			return
		}
		if path == "" || strings.Contains(path, "..") || !fsutil.FileExists(dist, path) || fsutil.IsDirectory(dist, path) {
			path = "index.html"
		}
		if !fsutil.FileExists(dist, path) {
			response.Status(http.StatusNotFound)
			return
		}
		if strings.HasPrefix(path, "assets/") {
			// Les fichiers générés par Vite ont un hash dans leur nom.
			response.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		response.File(dist, path)
	}
}
