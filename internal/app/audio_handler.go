package app

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"lumenos/internal/audio"
)

// AudioMiddleware intercepts /api/audio?path=... requests on Wails' AssetServer
// so the frontend HTMLAudioElement can stream and seek local audio files with
// HTTP Range support.
func AudioMiddleware() application.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/audio" {
				next.ServeHTTP(w, r)
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}

			rawPath := r.URL.Query().Get("path")
			if rawPath == "" {
				http.Error(w, "missing path", http.StatusBadRequest)
				return
			}
			cleanPath := filepath.Clean(rawPath)
			if !audio.IsSupportedAudioExt(cleanPath) {
				http.Error(w, "unsupported audio format", http.StatusForbidden)
				return
			}
			info, err := os.Stat(cleanPath)
			if err != nil || info.IsDir() || !info.Mode().IsRegular() {
				http.Error(w, "audio file not found", http.StatusNotFound)
				return
			}

			w.Header().Set("Content-Type", audio.DetectMIME(cleanPath))
			w.Header().Set("Accept-Ranges", "bytes")
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFile(w, r, cleanPath)
		})
	}
}
