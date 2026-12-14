package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/art003/workshop-desk/internal/model"
	"github.com/art003/workshop-desk/internal/store"
)

type Server struct {
	Store      *store.Store
	Templates  *template.Template
	WebhookURL string
	mux        *http.ServeMux
}

func New(st *store.Store, tmpl *template.Template, webhook string) *Server {
	s := &Server{Store: st, Templates: tmpl, WebhookURL: webhook, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return logRequests(s.mux)
}

func (s *Server) routes() {
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))
	s.mux.HandleFunc("GET /health", s.health)
	s.mux.HandleFunc("GET /{$}", s.pageIndex)
	s.mux.HandleFunc("GET /tickets/{id}", s.pageTicket)
	s.mux.HandleFunc("POST /tickets", s.formCreate)
	s.mux.HandleFunc("POST /tickets/{id}/status", s.formStatus)

	s.mux.HandleFunc("GET /api/v1/tickets", s.apiList)
	s.mux.HandleFunc("POST /api/v1/tickets", s.apiCreate)
	s.mux.HandleFunc("GET /api/v1/tickets/{id}", s.apiGet)
	s.mux.HandleFunc("POST /api/v1/tickets/{id}/status", s.apiStatus)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) pageIndex(w http.ResponseWriter, r *http.Request) {
	f := store.Filter{
		Status: r.URL.Query().Get("status"),
		Shop:   r.URL.Query().Get("shop"),
		Query:  r.URL.Query().Get("q"),
	}
	tickets, err := s.Store.List(r.Context(), f)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	stats, err := s.Store.Stats(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s.render(w, "index.html", map[string]any{
		"Title":   "Стол заявок",
		"Tickets": tickets,
		"Stats":   stats,
		"Filter":  f,
		"Flash":   r.URL.Query().Get("ok"),
		"Error":   r.URL.Query().Get("err"),
	})
}

func (s *Server) pageTicket(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	t, events, err := s.Store.Get(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s.render(w, "ticket.html", map[string]any{
		"Title":  t.Number,
		"Ticket": t,
		"Events": events,
		"Error":  r.URL.Query().Get("err"),
	})
}

func (s *Server) formCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/?err=form", http.StatusSeeOther)
		return
	}
	t, err := s.Store.Create(r.Context(), store.CreateInput{
		Title:    strings.TrimSpace(r.FormValue("title")),
		Shop:     strings.TrimSpace(r.FormValue("shop")),
		Asset:    strings.TrimSpace(r.FormValue("asset")),
		Priority: r.FormValue("priority"),
		Assignee: strings.TrimSpace(r.FormValue("assignee")),
		Body:     strings.TrimSpace(r.FormValue("body")),
	})
	if err != nil {
		http.Redirect(w, r, "/?err=fields", http.StatusSeeOther)
		return
	}
	s.notify(t, "created")
	http.Redirect(w, r, "/tickets/"+strconv.FormatInt(t.ID, 10), http.StatusSeeOther)
}

func (s *Server) formStatus(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	st, ok := model.ParseStatus(r.FormValue("status"))
	if !ok {
		http.Redirect(w, r, fmt.Sprintf("/tickets/%d?err=status", id), http.StatusSeeOther)
		return
	}
	t, err := s.Store.SetStatus(r.Context(), id, st, "смена статуса: "+st.Label())
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Redirect(w, r, fmt.Sprintf("/tickets/%d?err=closed", id), http.StatusSeeOther)
		return
	}
	s.notify(t, string(st))
	http.Redirect(w, r, "/tickets/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) apiList(w http.ResponseWriter, r *http.Request) {
	tickets, err := s.Store.List(r.Context(), store.Filter{
		Status: r.URL.Query().Get("status"),
		Shop:   r.URL.Query().Get("shop"),
		Query:  r.URL.Query().Get("q"),
	})
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, tickets)
}

func (s *Server) apiCreate(w http.ResponseWriter, r *http.Request) {
	var in store.CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]string{"error": "json"})
		return
	}
	t, err := s.Store.Create(r.Context(), in)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	s.notify(t, "created")
	writeJSON(w, 201, t)
}

func (s *Server) apiGet(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	t, events, err := s.Store.Get(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ticket": t, "events": events})
}

func (s *Server) apiStatus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]string{"error": "json"})
		return
	}
	st, ok := model.ParseStatus(body.Status)
	if !ok {
		writeJSON(w, 400, map[string]string{"error": "status"})
		return
	}
	t, err := s.Store.SetStatus(r.Context(), id, st, "api: "+st.Label())
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	if err != nil {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	s.notify(t, string(st))
	writeJSON(w, 200, t)
}

func (s *Server) notify(t model.Ticket, kind string) {
	if s.WebhookURL == "" {
		return
	}
	go func() {
		payload, _ := json.Marshal(map[string]any{"event": kind, "ticket": t})
		req, err := http.NewRequest(http.MethodPost, s.WebhookURL, bytes.NewReader(payload))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		client := &http.Client{Timeout: 4 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			log.Printf("webhook: %v", err)
			return
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}()
}

func (s *Server) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.Templates.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("template %s: %v", name, err)
		http.Error(w, "template", 500)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Truncate(time.Millisecond))
	})
}
