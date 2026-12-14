package main

import (
	"context"
	"html/template"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/art003/workshop-desk/internal/httpapi"
	"github.com/art003/workshop-desk/internal/model"
	"github.com/art003/workshop-desk/internal/store"

	_ "modernc.org/sqlite"
)

func main() {
	addr := getenv("ADDR", ":8080")
	dsn := getenv("DATABASE_URL", "file:workshop.db?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	st, err := store.Open("sqlite", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()
	if err := st.SeedIfEmpty(context.Background()); err != nil {
		log.Fatal(err)
	}

	tmpl := template.Must(template.New("").Funcs(template.FuncMap{
		"statusLabel":   func(s model.Status) string { return s.Label() },
		"statusClass":   statusClass,
		"priorityClass": priorityClass,
		"fmtTime":       fmtTime,
	}).ParseGlob("web/templates/*.html"))

	srv := httpapi.New(st, tmpl, os.Getenv("WEBHOOK_URL"))
	log.Printf("workshop-desk %s", addr)
	log.Fatal(http.ListenAndServe(addr, srv.Handler()))
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func statusClass(s model.Status) string {
	switch s {
	case model.StatusNew:
		return "pill pill-new"
	case model.StatusInProgress:
		return "pill pill-work"
	case model.StatusDone:
		return "pill pill-done"
	default:
		return "pill pill-stop"
	}
}

func priorityClass(p string) string {
	if p == "high" {
		return "prio prio-high"
	}
	if p == "low" {
		return "prio prio-low"
	}
	return "prio"
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("02.01 15:04")
}
