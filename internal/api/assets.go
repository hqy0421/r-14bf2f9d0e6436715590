package api

import (
	"embed"
	"net/http"
	"path"
)

//go:embed web/*.html web/*.mjs web/*.css
var workshopFiles embed.FS

func workshopPage(w http.ResponseWriter, r *http.Request) {
	deliverAsset(w, r, "index.html", "text/html; charset=utf-8")
}

func workshopAsset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("asset")
	if name != path.Base(name) {
		http.NotFound(w, r)
		return
	}
	switch path.Ext(name) {
	case ".mjs":
		deliverAsset(w, r, name, "application/javascript; charset=utf-8")
	case ".css":
		deliverAsset(w, r, name, "text/css; charset=utf-8")
	default:
		http.NotFound(w, r)
	}
}

func deliverAsset(w http.ResponseWriter, r *http.Request, name, mediaType string) {
	data, err := workshopFiles.ReadFile("web/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
	_, _ = w.Write(data)
}
