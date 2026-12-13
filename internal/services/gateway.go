package services

import (
	p "estudent/internal/platform"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

func Gateway(cfg p.Config) http.Handler {
	mux := http.NewServeMux()
	client := &http.Client{Timeout: 3 * time.Second}
	routes := map[string]string{"auth": cfg.IdentityURL, "directory": cfg.DirectoryURL, "schedule": cfg.ScheduleURL, "grades": cfg.GradesURL}
	if cfg.AssistantURL != "" {
		routes["assistant"] = cfg.AssistantURL
	}
	if cfg.CampusURL != "" {
		routes["campus"] = cfg.CampusURL
	}
	for name, base := range routes {
		target, err := url.Parse(base)
		p.Check(err)
		prefix := "/api/" + name
		proxy := httputil.NewSingleHostReverseProxy(target)
		timeout := 10 * time.Second
		if name == "assistant" {
			timeout = 170 * time.Second
		}
		proxy.Transport = &http.Transport{ResponseHeaderTimeout: timeout, IdleConnTimeout: 60 * time.Second}
		proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			p.JSON(w, 503, p.Row{"error": "Сервіс тимчасово недоступний. Спробуйте ще раз."})
		}
		mux.Handle(prefix+"/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := strings.TrimPrefix(r.URL.Path, prefix)
			if strings.HasPrefix(path, "/internal") {
				p.JSON(w, 404, p.Row{"error": "Сторінку не знайдено."})
				return
			}
			r.URL.Path = path
			r.Header.Del("Authorization")
			// Only trust the external proxy's scheme. Host stays the browser's original host for Origin checks.
			proxy.ServeHTTP(w, r)
		}))
	}
	health := func(w http.ResponseWriter, r *http.Request) {
		status := 200
		results := p.Row{}
		for name, base := range routes {
			req, _ := http.NewRequestWithContext(r.Context(), "GET", base+"/healthz", nil)
			res, err := client.Do(req)
			if err != nil {
				results[name] = "unavailable"
				status = 503
			} else {
				res.Body.Close()
				if res.StatusCode != 200 {
					status = 503
					results[name] = "unavailable"
				} else {
					results[name] = "ok"
				}
			}
		}
		p.JSON(w, status, p.Row{"service": "gateway", "services": results})
	}
	mux.HandleFunc("GET /healthz", health)
	assets := http.FileServer(http.Dir(cfg.WebDir))
	mux.Handle("GET /static/", http.StripPrefix("/static/", assets))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		allowed := map[string]bool{"/": true, "/login": true, "/register": true, "/schedule": true, "/grades": true, "/teachers": true, "/groups": true, "/settings": true, "/homework": true, "/chat": true, "/announcements": true, "/attendance": true, "/assistant": true, "/requests": true, "/plans": true, "/demo": true}
		if !allowed[r.URL.Path] {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, filepath.Join(cfg.WebDir, "index.html"))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != "GET" && r.Method != "HEAD" {
			origin, err := url.Parse(r.Header.Get("Origin"))
			if err != nil || origin.Host != r.Host || (origin.Scheme != "https" && origin.Scheme != "http") {
				p.JSON(w, 403, p.Row{"error": "Оновіть сторінку та повторіть дію."})
				return
			}
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				p.JSON(w, 415, p.Row{"error": "Очікується JSON-запит."})
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
