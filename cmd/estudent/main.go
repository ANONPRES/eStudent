package main

import (
	"context"
	p "estudent/internal/platform"
	s "estudent/internal/services"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		url := p.Env("HEALTH_URL", "http://127.0.0.1:8080/healthz")
		c := http.Client{Timeout: 15 * time.Second}
		res, err := c.Get(url)
		if err != nil {
			os.Exit(1)
		}
		res.Body.Close()
		if res.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "bootstrap" {
		f := flag.NewFlagSet("bootstrap", flag.ExitOnError)
		dir := f.String("data-dir", p.Env("DATA_DIR", "instance/services"), "destination directory")
		source := f.String("source", os.Getenv("LEGACY_DB"), "legacy SQLite source")
		f.Parse(os.Args[2:])
		if err := s.Bootstrap(*dir, *source, p.Env("DEMO_MODE", "true") == "true"); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Database initialization complete")
		return
	}
	service := p.Env("SERVICE", "gateway")
	cfg := p.Config{Service: service, Addr: p.Env("LISTEN_ADDR", ":8080"), DBPath: p.Env("DB_PATH", filepath.Join("instance/services", service, service+".sqlite")), Secret: os.Getenv("AUTH_SECRET"), IdentityURL: p.Env("IDENTITY_URL", "http://identity:8080"), DirectoryURL: p.Env("DIRECTORY_URL", "http://directory:8080"), ScheduleURL: p.Env("SCHEDULE_URL", "http://schedule:8080"), GradesURL: p.Env("GRADES_URL", "http://grades:8080"), CampusURL: p.Env("CAMPUS_URL", "http://campus:8080"), AssistantURL: p.Env("ASSISTANT_URL", "http://assistant:8080"), WebDir: p.Env("WEB_DIR", "web"), Demo: p.Env("DEMO_MODE", "true") == "true"}
	var handler http.Handler
	var closeDB func()
	if service == "gateway" {
		handler = s.Gateway(cfg)
	} else {
		schema, ok := s.Schemas[service]
		if !ok {
			log.Fatal("unknown service: ", service)
		}
		app, err := p.New(cfg, schema)
		if err != nil {
			log.Fatal(err)
		}
		closeDB = func() { app.DB.Close() }
		switch service {
		case "identity":
			s.Identity(app)
		case "directory":
			s.Directory(app)
		case "schedule":
			s.Schedule(app)
		case "grades":
			s.Grades(app)
		case "campus":
			s.Campus(app)
		case "assistant":
			s.Assistant(app)
		}
		handler = app.Mux
	}
	server := &http.Server{Addr: cfg.Addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 180 * time.Second, IdleTimeout: 60 * time.Second}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-signals
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()
	log.Printf("%s listening on %s", service, cfg.Addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	if closeDB != nil {
		closeDB()
	}
}
