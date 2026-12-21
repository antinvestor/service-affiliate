// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package handlers

import (
	"embed"
	"io/fs"
	"net"
	"net/http"
	"strings"

	"github.com/pitabwire/util"

	"github.com/antinvestor/service-affiliate/apps/default/service/business"
)

// Assets are the drop-in widgets. Served with CORS * so any product origin can load them.
//
//go:embed assets/*
var Assets embed.FS

// Edge is the public tracking and embed HTTP surface. It does not use the redirect service.
type Edge struct {
	Engine *business.Engine
}

// Handler is the public mux: /affiliate/go, /touch, /beacon, /sdk, /embed.
func (e *Edge) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /affiliate/go/{code}", e.track)
	mux.HandleFunc("POST /affiliate/touch", e.touch)
	mux.HandleFunc("POST /affiliate/beacon", e.beacon)
	sub, err := fs.Sub(Assets, "assets")
	if err != nil {
		sub = Assets
	}
	fileServer := http.FileServer(http.FS(sub))
	mux.Handle("GET /affiliate/sdk/", http.StripPrefix("/affiliate/sdk/", fileServer))
	mux.Handle("GET /affiliate/embed/", http.StripPrefix("/affiliate/embed/", fileServer))
	return corsPublic(mux)
}

func corsPublic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Max-Age", "86400")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (e *Edge) track(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	dest, _, err := e.Engine.Go(r.Context(), code, clientIP(r), r.UserAgent(), r.Referer(), r.Header.Get("CF-IPCountry"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, dest, http.StatusFound)
}

func (e *Edge) touch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Program   string `json:"program"`
		Code      string `json:"code"`
		Partition string `json:"partition"`
		Landing   string `json:"landing"`
		Referrer  string `json:"referrer"`
		Country   string `json:"country"`
	}
	if err := decodeJSON(r, &body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	out, err := e.Engine.RecordTouch(r.Context(), business.TouchIn{
		ProgramKey: body.Program, Code: body.Code, Partition: body.Partition,
		LandingURL: body.Landing, Referrer: firstNonEmpty(body.Referrer, r.Referer()),
		Country: firstNonEmpty(body.Country, r.Header.Get("CF-IPCountry")),
		IP:      clientIP(r), UserAgent: r.UserAgent(),
	})
	if err != nil {
		util.Log(r.Context()).WithError(err).Info("touch rejected")
		http.Error(w, "unknown code", http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"click_id": out.ClickID, "attributable": out.Attributable, "bot": out.Bot})
}

func (e *Edge) beacon(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ClickID string `json:"click_id"`
	}
	if err := decodeJSON(r, &body); err != nil || body.ClickID == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if _, err := e.Engine.RecordTouch(r.Context(), business.TouchIn{ClickID: body.ClickID, Beacon: true}); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func clientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		return strings.TrimSpace(strings.Split(fwd, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
