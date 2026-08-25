package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/pagliaro/internal/app"
)

type server struct {
	store       *app.Store
	staticDir   string
	rateLimiter *rateLimiter
}

type routeLimit struct {
	name   string
	limit  int
	window time.Duration
}

type rateBucket struct {
	count    int
	resetAt  time.Time
	lastSeen time.Time
}

type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]rateBucket
	now     func() time.Time
}

func main() {
	dbPath := getenv("PAGLIARO_DB", "data/app.db")
	store, err := openConfiguredStore(dbPath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer store.Close()
	if err := store.BootstrapDevUser(
		context.Background(),
		os.Getenv("BOOTSTRAP_DEV_NAME"),
		os.Getenv("BOOTSTRAP_DEV_EMAIL"),
		os.Getenv("BOOTSTRAP_DEV_PASSWORD"),
	); err != nil {
		log.Fatalf("bootstrap dev user: %v", err)
	}

	addr := listenAddr()
	log.Printf("Listening http://%s", addr)
	log.Fatal(http.ListenAndServe(addr, newServer(store, "static")))
}

func openConfiguredStore(dbPath string) (*app.Store, error) {
	if databaseURL := os.Getenv("DATABASE_URL"); databaseURL != "" {
		return app.OpenPostgresStore(databaseURL)
	}
	return app.OpenStore(dbPath)
}

func newServer(store *app.Store, staticDir string) http.Handler {
	srv := &server{store: store, staticDir: staticDir, rateLimiter: newRateLimiter()}
	mux := http.NewServeMux()
	mux.HandleFunc("/", srv.handleIndex)
	mux.HandleFunc("/create", srv.handleCreatePage)
	mux.HandleFunc("/track", srv.handleTrackPage)
	mux.HandleFunc("/admin", srv.handleAdminPage)
	mux.HandleFunc("/calls", srv.handleCalls)
	mux.HandleFunc("/calls/", srv.handleCallByID)
	mux.HandleFunc("/admin/login", srv.handleAdminLogin)
	mux.HandleFunc("/admin/logout", srv.handleAdminLogout)
	mux.HandleFunc("/admin/me", srv.handleAdminMe)
	mux.HandleFunc("/admin/users", srv.handleAdminUsers)
	mux.HandleFunc("/admin/dashboard", srv.handleAdminDashboard)
	mux.HandleFunc("/admin/calls", srv.handleAdminCalls)
	mux.HandleFunc("/admin/calls/", srv.handleAdminCallByID)
	return withSecurityHeaders(withRateLimit(srv.rateLimiter, withLogging(mux)))
}

func (srv *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		notFound(w)
		return
	}
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	http.ServeFile(w, r, srv.staticDir+"/create.html")
}

func (srv *server) handleCreatePage(w http.ResponseWriter, r *http.Request) {
	serveStaticPage(w, r, srv.staticDir+"/create.html")
}

func (srv *server) handleTrackPage(w http.ResponseWriter, r *http.Request) {
	serveStaticPage(w, r, srv.staticDir+"/track.html")
}

func (srv *server) handleAdminPage(w http.ResponseWriter, r *http.Request) {
	serveStaticPage(w, r, srv.staticDir+"/admin.html")
}

func (srv *server) handleCalls(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/calls" {
		notFound(w)
		return
	}
	switch r.Method {
	case http.MethodPost:
		srv.createCall(w, r)
	default:
		methodNotAllowed(w)
	}
}

func (srv *server) createCall(w http.ResponseWriter, r *http.Request) {
	var input app.CreateCallInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	call, err := srv.store.CreateCall(r.Context(), input)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": call.ID})
}

func (srv *server) handleCallByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/calls/")
	if id == "" || strings.Contains(id, "/") {
		notFound(w)
		return
	}
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	srv.writePublicCallDetail(w, r, id)
}

func (srv *server) writePublicCallDetail(w http.ResponseWriter, r *http.Request, id string) {
	detail, err := srv.store.GetPublicCallDetail(r.Context(), id)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (srv *server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var input app.LoginInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	session, err := srv.store.Login(r.Context(), input)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, session)
}

func (srv *server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	token, ok := bearerToken(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "login required")
		return
	}
	if err := srv.store.Logout(r.Context(), token); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (srv *server) handleAdminMe(w http.ResponseWriter, r *http.Request) {
	user, ok := srv.requireUser(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]app.User{"user": user})
}

func (srv *server) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	user, ok := srv.requireUser(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		users, err := srv.store.ListUsers(r.Context(), user)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string][]app.User{"users": users})
		return
	}
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var input app.CreateUserInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	created, err := srv.store.CreateUser(r.Context(), user, input)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]app.User{"user": created})
}

func (srv *server) handleAdminDashboard(w http.ResponseWriter, r *http.Request) {
	user, ok := srv.requireUser(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	dashboard, err := srv.store.Dashboard(r.Context(), user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, dashboard)
}

func (srv *server) handleAdminCalls(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/admin/calls" {
		notFound(w)
		return
	}
	user, ok := srv.requireUser(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		if r.URL.Query().Get("export") == "csv" {
			srv.exportCalls(w, r, user)
			return
		}
		calls, err := srv.store.ListCallsForUser(r.Context(), user, listFilterFromRequest(r))
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"calls": calls})
	default:
		methodNotAllowed(w)
	}
}

func (srv *server) handleAdminCallByID(w http.ResponseWriter, r *http.Request) {
	user, ok := srv.requireUser(w, r)
	if !ok {
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/admin/calls/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		notFound(w)
		return
	}
	id := parts[0]

	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		detail, err := srv.store.GetCallDetailForUser(r.Context(), user, id)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	case len(parts) == 1 && r.Method == http.MethodPatch:
		srv.updateCallStatus(w, r, user, id)
	case len(parts) == 1 && r.Method == http.MethodDelete:
		srv.deleteCall(w, r, user, id)
	case len(parts) == 2 && parts[1] == "messages" && r.Method == http.MethodPost:
		srv.addAdminMessage(w, r, user, id)
	case len(parts) == 2 && parts[1] == "assign" && r.Method == http.MethodPost:
		srv.assignCall(w, r, user, id)
	case len(parts) == 2 && parts[1] == "request-help" && r.Method == http.MethodPost:
		srv.requestCallHelp(w, r, user, id)
	case len(parts) == 2 && parts[1] == "internal-note" && r.Method == http.MethodPatch:
		srv.updateInternalNote(w, r, user, id)
	case len(parts) == 2 && parts[1] == "reopen" && r.Method == http.MethodPost:
		srv.reopenCall(w, r, user, id)
	default:
		notFound(w)
	}
}

func (srv *server) deleteCall(w http.ResponseWriter, r *http.Request, user app.User, id string) {
	if err := srv.store.DeleteCallForDev(r.Context(), user, id); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (srv *server) updateCallStatus(w http.ResponseWriter, r *http.Request, user app.User, id string) {
	var input struct {
		Status string `json:"status"`
	}
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	call, err := srv.store.UpdateStatusForUser(r.Context(), user, id, input.Status)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]app.Call{"call": call})
}

func (srv *server) addAdminMessage(w http.ResponseWriter, r *http.Request, user app.User, id string) {
	var input struct {
		Text string `json:"text"`
	}
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	message, err := srv.store.AddMessageForUser(r.Context(), user, id, input.Text)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]app.Message{"message": message})
}

func (srv *server) assignCall(w http.ResponseWriter, r *http.Request, user app.User, id string) {
	call, err := srv.store.AssignCall(r.Context(), user, id)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]app.Call{"call": call})
}

func (srv *server) requestCallHelp(w http.ResponseWriter, r *http.Request, user app.User, id string) {
	var input struct {
		Reason string `json:"reason"`
	}
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	call, err := srv.store.RequestHelpForUser(r.Context(), user, id, input.Reason)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]app.Call{"call": call})
}

func (srv *server) updateInternalNote(w http.ResponseWriter, r *http.Request, user app.User, id string) {
	var input struct {
		InternalNote string `json:"internal_note"`
	}
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	call, err := srv.store.UpdateInternalNoteForUser(r.Context(), user, id, input.InternalNote)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]app.Call{"call": call})
}

func (srv *server) reopenCall(w http.ResponseWriter, r *http.Request, user app.User, id string) {
	call, err := srv.store.ReopenCallForUser(r.Context(), user, id)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]app.Call{"call": call})
}

func (srv *server) exportCalls(w http.ResponseWriter, r *http.Request, user app.User) {
	filename, data, err := srv.store.BuildCallsCSVForUser(r.Context(), user, listFilterFromRequest(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	header := w.Header()
	header.Set("Content-Type", "text/csv; charset=utf-8")
	header.Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	header.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (srv *server) requireUser(w http.ResponseWriter, r *http.Request) (app.User, bool) {
	token, ok := bearerToken(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "login required")
		return app.User{}, false
	}
	user, err := srv.store.UserBySession(r.Context(), token)
	if err != nil {
		writeDomainError(w, err)
		return app.User{}, false
	}
	return user, true
}

func bearerToken(r *http.Request) (string, bool) {
	const prefix = "Bearer "
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, prefix) {
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(auth, prefix))
	return token, token != ""
}

func listFilterFromRequest(r *http.Request) app.ListCallsFilter {
	query := r.URL.Query()
	limit, _ := strconv.Atoi(query.Get("limit"))
	offset, _ := strconv.Atoi(query.Get("offset"))
	return app.ListCallsFilter{
		Status:         query.Get("status"),
		Category:       query.Get("category"),
		AssignedUserID: query.Get("assigned_user_id"),
		Scope:          query.Get("scope"),
		From:           query.Get("from"),
		To:             query.Get("to"),
		Query:          query.Get("q"),
		Limit:          limit,
		Offset:         offset,
	}
}

func decodeBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		if err := r.ParseForm(); err != nil {
			return err
		}
		switch target := dst.(type) {
		case *app.CreateCallInput:
			target.Name = r.FormValue("name")
			target.Contact = r.FormValue("contact")
			target.Description = r.FormValue("description")
			target.Category = r.FormValue("category")
			return nil
		default:
			return errors.New("form body is not supported for this endpoint")
		}
	}

	body := io.LimitReader(r.Body, 1<<20)
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("empty body")
		}
		return err
	}
	return nil
}

func serveStaticPage(w http.ResponseWriter, r *http.Request, path string) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	http.ServeFile(w, r, path)
}

func writeDomainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, app.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, app.ErrInvalidTransition):
		writeError(w, http.StatusBadRequest, "invalid status transition")
	case errors.Is(err, app.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, "unauthorized")
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func methodNotAllowed(w http.ResponseWriter) {
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func notFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "not found")
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Referrer-Policy", "same-origin")
		header.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'")
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func withRateLimit(limiter *rateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit, ok := limitForRequest(r)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		allowed, retryAfter := limiter.Allow(clientIP(r), limit)
		if !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
			writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func limitForRequest(r *http.Request) (routeLimit, bool) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/admin/login":
		return routeLimit{name: "admin-login", limit: 5, window: 5 * time.Minute}, true
	case r.Method == http.MethodPost && r.URL.Path == "/calls":
		return routeLimit{name: "create-call", limit: 10, window: 10 * time.Minute}, true
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/calls/"):
		return routeLimit{name: "track-call", limit: 60, window: time.Minute}, true
	default:
		return routeLimit{}, false
	}
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{
		buckets: make(map[string]rateBucket),
		now:     time.Now,
	}
}

func (limiter *rateLimiter) Allow(ip string, limit routeLimit) (bool, time.Duration) {
	now := limiter.now()
	key := ip + ":" + limit.name

	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	limiter.cleanupLocked(now)

	bucket := limiter.buckets[key]
	if bucket.resetAt.IsZero() || !now.Before(bucket.resetAt) {
		limiter.buckets[key] = rateBucket{count: 1, resetAt: now.Add(limit.window), lastSeen: now}
		return true, 0
	}
	bucket.lastSeen = now
	if bucket.count >= limit.limit {
		limiter.buckets[key] = bucket
		return false, time.Until(bucket.resetAt).Round(time.Second)
	}
	bucket.count++
	limiter.buckets[key] = bucket
	return true, 0
}

func (limiter *rateLimiter) cleanupLocked(now time.Time) {
	for key, bucket := range limiter.buckets {
		if now.Sub(bucket.lastSeen) > 15*time.Minute {
			delete(limiter.buckets, key)
		}
	}
}

func clientIP(r *http.Request) string {
	if value := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); value != "" {
		return value
	}
	if value := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); value != "" {
		first, _, _ := strings.Cut(value, ",")
		return strings.TrimSpace(first)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func getenv(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func listenAddr() string {
	if value := os.Getenv("ADDR"); value != "" {
		return value
	}
	if port := os.Getenv("PORT"); port != "" {
		return ":" + port
	}
	return "127.0.0.1:8000"
}
