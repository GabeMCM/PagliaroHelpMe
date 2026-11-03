package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func TestSameContactCanOpenMultipleCalls(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	mux := httpapi.New(store)
	first := createCustomCall(t, mux, app.CreateCallInput{
		Name: "Go User", Contact: "11987654321", Category: app.CategoryAccess, Description: "Primeiro problema.",
	})
	second := createCustomCall(t, mux, app.CreateCallInput{
		Name: "Go User", Contact: "11987654321", Category: app.CategoryTechnical, Description: "Segundo problema.",
	})
	if first.ID == second.ID {
		t.Fatalf("two calls from the same contact received the same id %q", first.ID)
	}
}

func TestDevListsOpenAndInProgressCallsByDefault(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password-123"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := httpapi.New(store)
	dev := loginUser(t, mux, "dev@example.com", "dev-password-123")
	openCall := createCall(t, mux)
	inProgressCall := createCustomCall(t, mux, app.CreateCallInput{
		Name: "Outro cliente", Contact: "11987654322", Category: app.CategoryTechnical, Description: "Chamado em tratamento.",
	})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodPost, global.APIPrefix+"/admin/calls/"+inProgressCall.ID+"/assign", map[string]string{}, dev.Token))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST assign = %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodGet, global.APIPrefix+"/admin/calls?scope=all", nil, dev.Token))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET dev calls = %d: %s", rec.Code, rec.Body.String())
	}
	var response struct {
		Calls []app.Call `json:"calls"`
	}
	decodeResponse(t, rec, &response)
	if len(response.Calls) != 2 {
		t.Fatalf("dev calls = %#v, want open %s and in-progress %s", response.Calls, openCall.ID, inProgressCall.ID)
	}
}

func TestSecurityHeadersAndRateLimit(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	mux := httpapi.New(store)

	t.Run("applies security headers to API responses", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := jsonRequest(http.MethodPost, global.APIPrefix+"/calls", app.CreateCallInput{
			Name:        "Header Test",
			Contact:     "11987654321",
			Category:    app.CategoryGeneral,
			Description: "Validacao de headers.",
		})
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST /calls = %d: %s", rec.Code, rec.Body.String())
		}
		assertSecurityHeaders(t, rec)
	})

	t.Run("limits login attempts by IP", func(t *testing.T) {
		for i := 0; i < 6; i++ {
			rec := httptest.NewRecorder()
			req := jsonRequest(http.MethodPost, global.APIPrefix+"/admin/login", app.LoginInput{
				Email:    "none@example.com",
				Password: "wrong-password",
			})
			req.Header.Set("X-Forwarded-For", "203.0.113.10")
			req.RemoteAddr = "127.0.0.1:12345"
			mux.ServeHTTP(rec, req)
			if i < 5 && rec.Code != http.StatusUnauthorized {
				t.Fatalf("attempt %d = %d, want 401", i+1, rec.Code)
			}
			if i == 5 {
				if rec.Code != http.StatusTooManyRequests {
					t.Fatalf("attempt %d = %d, want 429", i+1, rec.Code)
				}
				if rec.Header().Get("Retry-After") == "" {
					t.Fatalf("missing Retry-After header")
				}
				assertSecurityHeaders(t, rec)
			}
		}
	})

	t.Run("limits call creation by IP without blocking another route", func(t *testing.T) {
		for i := 0; i < 11; i++ {
			rec := httptest.NewRecorder()
			req := jsonRequest(http.MethodPost, global.APIPrefix+"/calls", app.CreateCallInput{
				Name:        "Flood Test",
				Contact:     "11987654321",
				Category:    app.CategoryGeneral,
				Description: "Teste de limite.",
			})
			req.Header.Set("X-Forwarded-For", "203.0.113.20")
			req.RemoteAddr = "127.0.0.1:12345"
			mux.ServeHTTP(rec, req)
			if i < 10 && rec.Code != http.StatusCreated {
				t.Fatalf("create attempt %d = %d, want 201", i+1, rec.Code)
			}
			if i == 10 && rec.Code != http.StatusTooManyRequests {
				t.Fatalf("create attempt %d = %d, want 429", i+1, rec.Code)
			}
		}

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.Header.Set("X-Forwarded-For", "203.0.113.20")
		req.RemoteAddr = "127.0.0.1:12345"
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /healthz after create limit = %d, want 200", rec.Code)
		}
	})

	t.Run("ignores forwarded IP from untrusted direct clients", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "198.51.100.44:4321"
		req.Header.Set("X-Forwarded-For", "203.0.113.200")
		if got := global.ClientIP(req); got != "198.51.100.44" {
			t.Fatalf("clientIP with untrusted proxy header = %q, want remote address", got)
		}

		req.RemoteAddr = "127.0.0.1:4321"
		if got := global.ClientIP(req); got != "203.0.113.200" {
			t.Fatalf("clientIP with trusted loopback proxy = %q, want forwarded address", got)
		}
	})
}

func TestAssignCallIsAtomic(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password-123"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	devSession := loginDirect(t, store, "dev@example.com", "dev-password-123")
	agentA, err := store.CreateUser(t.Context(), devSession.User, app.CreateUserInput{
		Name:     "Agent A",
		Email:    "agent-a@example.com",
		Password: "agent-a-password-123",
		Role:     app.RoleAgent,
	})
	if err != nil {
		t.Fatalf("create agent A: %v", err)
	}
	agentB, err := store.CreateUser(t.Context(), devSession.User, app.CreateUserInput{
		Name:     "Agent B",
		Email:    "agent-b@example.com",
		Password: "agent-b-password-123",
		Role:     app.RoleAgent,
	})
	if err != nil {
		t.Fatalf("create agent B: %v", err)
	}
	call, err := store.CreateCall(t.Context(), app.CreateCallInput{
		Name:        "Atomic User",
		Contact:     "11987654321",
		Category:    app.CategoryTechnical,
		Description: "Disputa de responsabilidade.",
	})
	if err != nil {
		t.Fatalf("create call: %v", err)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, agent := range []app.User{agentA, agentB} {
		wg.Add(1)
		go func(agent app.User) {
			defer wg.Done()
			<-start
			_, err := store.AssignCall(t.Context(), agent, call.ID)
			results <- err
		}(agent)
	}
	close(start)
	wg.Wait()
	close(results)

	successes := 0
	failures := 0
	for err := range results {
		if err == nil {
			successes++
		} else {
			failures++
		}
	}
	if successes != 1 || failures != 1 {
		t.Fatalf("assign results successes=%d failures=%d, want 1/1", successes, failures)
	}

	detail, err := store.GetCallDetail(t.Context(), call.ID)
	if err != nil {
		t.Fatalf("get detail: %v", err)
	}
	if detail.Call.AssignedUserID == nil {
		t.Fatalf("call has no assigned user")
	}
	if *detail.Call.AssignedUserID != agentA.ID && *detail.Call.AssignedUserID != agentB.ID {
		t.Fatalf("assigned user = %q, want one of competing agents", *detail.Call.AssignedUserID)
	}
}

func TestAdminCSVDownloadIsSafe(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password-123"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := httpapi.New(store)
	session := loginUser(t, mux, "dev@example.com", "dev-password-123")
	createCustomCall(t, mux, app.CreateCallInput{
		Name:        "=cmd",
		Contact:     "11999999999",
		Category:    app.CategoryFinancial,
		Description: "Exportacao segura.",
	})

	rec := httptest.NewRecorder()
	req := authedRequest(http.MethodGet, global.APIPrefix+"/admin/calls?export=csv", nil, session.Token)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET export csv = %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "text/csv") {
		t.Fatalf("Content-Type = %q, want text/csv", got)
	}
	if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, "attachment") || !strings.Contains(got, "calls-") {
		t.Fatalf("Content-Disposition = %q, want csv attachment", got)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "id,name,contact,category,status,assigned_user,created_at,updated_at") {
		t.Fatalf("csv missing header: %q", body)
	}
	if !strings.Contains(body, "'=cmd") || !strings.Contains(body, "11999999999") || !strings.Contains(body, app.CategoryFinancial) {
		t.Fatalf("csv formula cells were not neutralized: %q", body)
	}
	total, err := store.CountAuditEvents(t.Context(), app.AuditCallExportCSV)
	if err != nil {
		t.Fatalf("count csv audit: %v", err)
	}
	if total != 1 {
		t.Fatalf("csv audit events = %d, want 1", total)
	}
}

func TestAuditCategoryAndInternalSLA(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password-123"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := httpapi.New(store)

	rec := httptest.NewRecorder()
	req := jsonRequest(http.MethodPost, global.APIPrefix+"/calls", app.CreateCallInput{
		Name:        "Invalid Category",
		Contact:     "11987654321",
		Category:    "outro",
		Description: "Categoria invalida.",
	})
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST invalid category = %d, want 400", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = jsonRequest(http.MethodPost, global.APIPrefix+"/calls", app.CreateCallInput{
		Name: "Invalid Phone", Contact: "1198765432", Category: app.CategoryAccess, Description: "Telefone incompleto.",
	})
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST invalid phone = %d, want 400", rec.Code)
	}

	call := createCustomCall(t, mux, app.CreateCallInput{
		Name:        "Financeiro User",
		Contact:     "11987654321",
		Category:    app.CategoryFinancial,
		Description: "Preciso de segunda via.",
	})
	_ = createCustomCall(t, mux, app.CreateCallInput{
		Name:        "Acesso User",
		Contact:     "11987654321",
		Category:    app.CategoryAccess,
		Description: "Nao consigo entrar.",
	})

	dev := loginUser(t, mux, "dev@example.com", "dev-password-123")
	if total, err := store.CountAuditEvents(t.Context(), app.AuditUserLogin); err != nil || total != 1 {
		t.Fatalf("login audit total=%d err=%v, want 1 nil", total, err)
	}
	agent := createUser(t, mux, dev.Token, app.CreateUserInput{
		Name:     "SLA Agent",
		Email:    "sla-agent@example.com",
		Password: "agent-password-123",
		Role:     app.RoleAgent,
	})
	if total, err := store.CountAuditEvents(t.Context(), app.AuditUserCreate); err != nil || total != 1 {
		t.Fatalf("create user audit total=%d err=%v, want 1 nil", total, err)
	}

	rec = httptest.NewRecorder()
	req = authedRequest(http.MethodGet, global.APIPrefix+"/admin/calls?category=financeiro", nil, dev.Token)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET by category = %d: %s", rec.Code, rec.Body.String())
	}
	var listResponse struct {
		Calls []app.Call `json:"calls"`
	}
	decodeResponse(t, rec, &listResponse)
	if len(listResponse.Calls) != 1 || listResponse.Calls[0].Category != app.CategoryFinancial {
		t.Fatalf("category filtered calls = %#v", listResponse.Calls)
	}
	if listResponse.Calls[0].SLADueAt == nil {
		t.Fatalf("sla due is nil")
	}

	agentSession := loginUser(t, mux, "sla-agent@example.com", "agent-password-123")
	rec = httptest.NewRecorder()
	req = authedRequest(http.MethodPost, global.APIPrefix+"/admin/calls/"+call.ID+"/assign", map[string]string{}, agentSession.Token)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("assign call = %d: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = authedRequest(http.MethodPost, global.APIPrefix+"/admin/calls/"+call.ID+"/messages", map[string]string{"text": "Resolvido."}, agentSession.Token)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("message call = %d: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = authedRequest(http.MethodPatch, global.APIPrefix+"/admin/calls/"+call.ID, map[string]string{"status": app.StatusClosed}, agentSession.Token)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("close call = %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = authedRequest(http.MethodGet, global.APIPrefix+"/admin/calls/"+call.ID, nil, agentSession.Token)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET admin detail = %d: %s", rec.Code, rec.Body.String())
	}
	var detail app.CallDetail
	decodeResponse(t, rec, &detail)
	if detail.Call.ResolvedAt == nil || detail.Call.ResolutionMinutes == nil {
		t.Fatalf("resolution fields missing: %#v", detail.Call)
	}
	seenAudit := map[string]bool{}
	for _, event := range detail.AuditEvents {
		seenAudit[event.Action] = true
	}
	for _, action := range []string{app.AuditCallAssign, app.AuditCallMessage, app.AuditCallStatusChange} {
		if !seenAudit[action] {
			t.Fatalf("missing audit action %s in %#v", action, detail.AuditEvents)
		}
	}
	if detail.AuditEvents[0].ActorUserID == nil || *detail.AuditEvents[0].ActorUserID != agent.ID {
		t.Fatalf("first audit actor = %#v, want %q", detail.AuditEvents[0].ActorUserID, agent.ID)
	}

	rec = httptest.NewRecorder()
	publicTarget := global.APIPrefix + "/calls/" + call.ID
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, publicTarget, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET public detail = %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, hidden := range []string{"sla_due_at", "resolved_at", "resolution_minutes", "audit_events", "category"} {
		if strings.Contains(body, hidden) {
			t.Fatalf("public response leaked %s: %s", hidden, body)
		}
	}

	rec = httptest.NewRecorder()
	req = authedRequest(http.MethodGet, global.APIPrefix+"/admin/dashboard", nil, dev.Token)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET dashboard = %d: %s", rec.Code, rec.Body.String())
	}
	var dashboard app.Dashboard
	decodeResponse(t, rec, &dashboard)
	if dashboard.AverageResolutionMinutes == nil {
		t.Fatalf("average resolution minutes is nil")
	}
}

func TestInternalNoteReopenAndListScopes(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password-123"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := httpapi.New(store)

	dev := loginUser(t, mux, "dev@example.com", "dev-password-123")
	_ = createUser(t, mux, dev.Token, app.CreateUserInput{
		Name:     "Agent A",
		Email:    "scope-a@example.com",
		Password: "agent-a-password-123",
		Role:     app.RoleAgent,
	})
	agentB := createUser(t, mux, dev.Token, app.CreateUserInput{
		Name:     "Agent B",
		Email:    "scope-b@example.com",
		Password: "agent-b-password-123",
		Role:     app.RoleAgent,
	})
	sessionA := loginUser(t, mux, "scope-a@example.com", "agent-a-password-123")
	sessionB := loginUser(t, mux, "scope-b@example.com", "agent-b-password-123")

	t.Run("manager lists users and agent cannot", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := authedRequest(http.MethodGet, global.APIPrefix+"/admin/users", nil, dev.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET users as manager = %d: %s", rec.Code, rec.Body.String())
		}
		var response struct {
			Users []app.User `json:"users"`
		}
		decodeResponse(t, rec, &response)
		if len(response.Users) != 3 {
			t.Fatalf("users len = %d, want 3", len(response.Users))
		}

		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodGet, global.APIPrefix+"/admin/users", nil, sessionA.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("GET users as agent = %d, want 401", rec.Code)
		}
	})

	callA := createCustomCall(t, mux, app.CreateCallInput{
		Name:        "Mine A",
		Contact:     "11987654321",
		Category:    app.CategoryTechnical,
		Description: "Chamado A.",
	})
	callB := createCustomCall(t, mux, app.CreateCallInput{
		Name:        "Mine B",
		Contact:     "11987654322",
		Category:    app.CategoryFinancial,
		Description: "Chamado B.",
	})
	available := createCustomCall(t, mux, app.CreateCallInput{
		Name:        "Available",
		Contact:     "11987654323",
		Category:    app.CategoryAccess,
		Description: "Chamado disponivel.",
	})

	postAuthed(t, mux, global.APIPrefix+"/admin/calls/"+callA.ID+"/assign", sessionA.Token)
	postAuthed(t, mux, global.APIPrefix+"/admin/calls/"+callB.ID+"/assign", sessionB.Token)

	t.Run("agent default and all scopes only show owned calls", func(t *testing.T) {
		for _, target := range []string{global.APIPrefix + "/admin/calls", global.APIPrefix + "/admin/calls?scope=all"} {
			rec := httptest.NewRecorder()
			req := authedRequest(http.MethodGet, target, nil, sessionA.Token)
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s = %d: %s", target, rec.Code, rec.Body.String())
			}
			var response struct {
				Calls []app.Call `json:"calls"`
			}
			decodeResponse(t, rec, &response)
			if len(response.Calls) != 1 || response.Calls[0].ID != callA.ID {
				t.Fatalf("scope %s calls = %#v, want only %s", target, response.Calls, callA.ID)
			}
		}
	})

	t.Run("agent available scope shows open unassigned calls", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := authedRequest(http.MethodGet, global.APIPrefix+"/admin/calls?scope=available", nil, sessionA.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET available = %d: %s", rec.Code, rec.Body.String())
		}
		var response struct {
			Calls []app.Call `json:"calls"`
		}
		decodeResponse(t, rec, &response)
		if len(response.Calls) != 1 || response.Calls[0].ID != available.ID {
			t.Fatalf("available calls = %#v, want only %s", response.Calls, available.ID)
		}
	})

	t.Run("manager filters by assignee", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := authedRequest(http.MethodGet, global.APIPrefix+"/admin/calls?assigned_user_id="+agentB.ID, nil, dev.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET assigned filter = %d: %s", rec.Code, rec.Body.String())
		}
		var response struct {
			Calls []app.Call `json:"calls"`
		}
		decodeResponse(t, rec, &response)
		if len(response.Calls) != 1 || response.Calls[0].ID != callB.ID {
			t.Fatalf("assigned filter calls = %#v, want only %s", response.Calls, callB.ID)
		}
	})

	t.Run("internal note is private and permissioned", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := authedRequest(http.MethodPatch, global.APIPrefix+"/admin/calls/"+callA.ID+"/internal-note", map[string]string{"internal_note": "Nota privada"}, sessionA.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("PATCH note as owner = %d: %s", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodPatch, global.APIPrefix+"/admin/calls/"+callA.ID+"/internal-note", map[string]string{"internal_note": "Outra nota"}, sessionB.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("PATCH note as other agent = %d, want 401", rec.Code)
		}

		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodPatch, global.APIPrefix+"/admin/calls/"+callA.ID+"/internal-note", map[string]string{"internal_note": "Nota gerente"}, dev.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("PATCH note as manager = %d: %s", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodGet, global.APIPrefix+"/admin/calls/"+callA.ID, nil, sessionA.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET note detail = %d: %s", rec.Code, rec.Body.String())
		}
		var detail app.CallDetail
		decodeResponse(t, rec, &detail)
		if detail.Call.InternalNote != "Nota gerente" {
			t.Fatalf("internal note = %q, want manager note", detail.Call.InternalNote)
		}
		if !hasAuditAction(detail.AuditEvents, app.AuditCallInternalNote) {
			t.Fatalf("missing internal note audit in %#v", detail.AuditEvents)
		}

		rec = httptest.NewRecorder()
		publicTarget := global.APIPrefix + "/calls/" + callA.ID
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, publicTarget, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET public with note = %d: %s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if strings.Contains(body, "internal_note") || strings.Contains(body, "Nota gerente") {
			t.Fatalf("public response leaked internal note: %s", body)
		}
	})

	t.Run("reopen follows owner and manager rules", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := authedRequest(http.MethodPost, global.APIPrefix+"/admin/calls/"+available.ID+"/reopen", map[string]string{}, dev.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST reopen open call = %d, want 400", rec.Code)
		}

		closeCall(t, mux, callB.ID, sessionB.Token)
		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodPost, global.APIPrefix+"/admin/calls/"+callB.ID+"/reopen", map[string]string{}, sessionA.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("POST reopen as other agent = %d, want 401", rec.Code)
		}

		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodPost, global.APIPrefix+"/admin/calls/"+callB.ID+"/reopen", map[string]string{}, dev.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST reopen as manager = %d: %s", rec.Code, rec.Body.String())
		}

		closeCall(t, mux, callA.ID, sessionA.Token)
		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodPost, global.APIPrefix+"/admin/calls/"+callA.ID+"/reopen", map[string]string{}, sessionA.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST reopen as owner = %d: %s", rec.Code, rec.Body.String())
		}
		var response struct {
			Call app.Call `json:"call"`
		}
		decodeResponse(t, rec, &response)
		if response.Call.Status != app.StatusInProgress {
			t.Fatalf("reopened status = %q, want %q", response.Call.Status, app.StatusInProgress)
		}
		if response.Call.ResolvedAt != nil || response.Call.ResolutionMinutes != nil {
			t.Fatalf("reopened resolution fields = %#v %#v, want nil", response.Call.ResolvedAt, response.Call.ResolutionMinutes)
		}

		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodGet, global.APIPrefix+"/admin/calls/"+callA.ID, nil, sessionA.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET reopened detail = %d: %s", rec.Code, rec.Body.String())
		}
		var detail app.CallDetail
		decodeResponse(t, rec, &detail)
		if !hasAuditAction(detail.AuditEvents, app.AuditCallReopen) {
			t.Fatalf("missing reopen audit in %#v", detail.AuditEvents)
		}
		foundSystemMessage := false
		for _, message := range detail.Messages {
			if message.Author == app.AuthorSystem && strings.Contains(message.Text, "reaberto") {
				foundSystemMessage = true
			}
		}
		if !foundSystemMessage {
			t.Fatalf("missing system reopen message in %#v", detail.Messages)
		}
	})
}

func TestOnlyDevCanDeleteCalls(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password-123"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := httpapi.New(store)
	dev := loginUser(t, mux, "dev@example.com", "dev-password-123")
	manager := createUser(t, mux, dev.Token, app.CreateUserInput{
		Name: "Gerente", Email: "manager@example.com", Password: "manager-password-123", Role: app.RoleManager,
	})
	managerSession := loginUser(t, mux, manager.Email, "manager-password-123")
	call := createCall(t, mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodDelete, global.APIPrefix+"/admin/calls/"+call.ID, nil, managerSession.Token))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("manager DELETE call = %d, want 401", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodDelete, global.APIPrefix+"/admin/calls/"+call.ID, app.DeleteUserInput{CurrentPassword: "dev-password-123"}, dev.Token))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("dev DELETE call = %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, global.APIPrefix+"/calls/"+call.ID, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET deleted call = %d, want 404", rec.Code)
	}
}

func TestHelpRequestAllowsSharedAssignmentAndBlocksUnassignedMessage(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password-123"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := httpapi.New(store)
	dev := loginUser(t, mux, "dev@example.com", "dev-password-123")
	owner := createUser(t, mux, dev.Token, app.CreateUserInput{
		Name: "Owner Agent", Email: "owner@example.com", Password: "owner-password-123", Role: app.RoleAgent,
	})
	helper := createUser(t, mux, dev.Token, app.CreateUserInput{
		Name: "Helper Agent", Email: "helper@example.com", Password: "helper-password-123", Role: app.RoleAgent,
	})
	ownerSession := loginUser(t, mux, owner.Email, "owner-password-123")
	helperSession := loginUser(t, mux, helper.Email, "helper-password-123")
	call := createCall(t, mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodPost, global.APIPrefix+"/admin/calls/"+call.ID+"/messages", map[string]string{"text": "Sem assumir."}, helperSession.Token))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unassigned message = %d, want 401", rec.Code)
	}

	postAuthed(t, mux, global.APIPrefix+"/admin/calls/"+call.ID+"/assign", ownerSession.Token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodPost, global.APIPrefix+"/admin/calls/"+call.ID+"/request-help", map[string]string{"reason": "Preciso de apoio tecnico."}, ownerSession.Token))
	if rec.Code != http.StatusOK {
		t.Fatalf("request help = %d: %s", rec.Code, rec.Body.String())
	}
	var helpResponse struct {
		Call app.Call `json:"call"`
	}
	decodeResponse(t, rec, &helpResponse)
	if helpResponse.Call.HelpRequestedAt == nil || helpResponse.Call.HelpRequestedByID == nil || *helpResponse.Call.HelpRequestedByID != owner.ID {
		t.Fatalf("help marker = %#v", helpResponse.Call)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodGet, global.APIPrefix+"/admin/calls?scope=available", nil, helperSession.Token))
	if rec.Code != http.StatusOK {
		t.Fatalf("helper available calls = %d: %s", rec.Code, rec.Body.String())
	}
	var listResponse struct {
		Calls []app.Call `json:"calls"`
	}
	decodeResponse(t, rec, &listResponse)
	if len(listResponse.Calls) != 1 || listResponse.Calls[0].ID != call.ID || listResponse.Calls[0].HelpRequestedAt == nil {
		t.Fatalf("available help calls = %#v, want highlighted %s", listResponse.Calls, call.ID)
	}

	postAuthed(t, mux, global.APIPrefix+"/admin/calls/"+call.ID+"/assign", helperSession.Token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodGet, global.APIPrefix+"/admin/dashboard", nil, helperSession.Token))
	if rec.Code != http.StatusOK {
		t.Fatalf("helper dashboard = %d: %s", rec.Code, rec.Body.String())
	}
	var helperDashboard app.Dashboard
	decodeResponse(t, rec, &helperDashboard)
	if len(helperDashboard.OpenByCategory) != 1 || helperDashboard.OpenByCategory[0].Category != app.CategoryAccess || helperDashboard.OpenByCategory[0].Total != 1 {
		t.Fatalf("helper dashboard categories = %#v, want shared active call", helperDashboard.OpenByCategory)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodPost, global.APIPrefix+"/admin/calls/"+call.ID+"/messages", map[string]string{"text": "Entrei para ajudar."}, helperSession.Token))
	if rec.Code != http.StatusCreated {
		t.Fatalf("helper message = %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodGet, global.APIPrefix+"/admin/calls/"+call.ID, nil, ownerSession.Token))
	if rec.Code != http.StatusOK {
		t.Fatalf("detail after help = %d: %s", rec.Code, rec.Body.String())
	}
	var detail app.CallDetail
	decodeResponse(t, rec, &detail)
	if len(detail.Participants) != 2 {
		t.Fatalf("participants = %#v, want owner and helper", detail.Participants)
	}
	if !hasAuditAction(detail.AuditEvents, app.AuditCallHelpRequest) {
		t.Fatalf("missing help request audit in %#v", detail.AuditEvents)
	}
}

type createCallResponse struct {
	ID string `json:"id"`
}

func TestUserManagementHierarchyAndLifecycle(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev-users@example.com", "dev-password-123"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := httpapi.New(store)
	dev := loginUser(t, mux, "dev-users@example.com", "dev-password-123")
	manager := createUser(t, mux, dev.Token, app.CreateUserInput{
		Name: "Gerente", Email: "manager-users@example.com", Password: "manager-password-123", Role: app.RoleManager,
	})
	managerSession := loginUser(t, mux, manager.Email, "manager-password-123")
	agent := createUser(t, mux, managerSession.Token, app.CreateUserInput{
		Name: "Atendente", Email: "agent-users@example.com", Password: "agent-password-123", Role: app.RoleAgent,
	})
	agentSession := loginUser(t, mux, agent.Email, "agent-password-123")

	t.Run("agent cannot see users and manager cannot escalate roles", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, authedRequest(http.MethodGet, global.APIPrefix+"/admin/users", nil, agentSession.Token))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("agent GET users = %d, want 401", rec.Code)
		}

		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, authedRequest(http.MethodPost, global.APIPrefix+"/admin/users", app.CreateUserInput{
			Name: "Novo gerente", Email: "new-manager@example.com", Password: "another-password-123", Role: app.RoleManager,
		}, managerSession.Token))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("manager creates manager = %d, want 401", rec.Code)
		}

		active := true
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, authedRequest(http.MethodPatch, global.APIPrefix+"/admin/users/"+agent.ID, app.UpdateUserInput{
			Name: "Atendente Editado", Email: agent.Email, Role: app.RoleManager, Active: &active, CurrentPassword: "manager-password-123",
		}, managerSession.Token))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("manager promotes agent = %d, want 401", rec.Code)
		}

		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, authedRequest(http.MethodDelete, global.APIPrefix+"/admin/users/"+agent.ID, app.DeleteUserInput{CurrentPassword: "manager-password-123"}, managerSession.Token))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("manager deletes agent = %d, want 401", rec.Code)
		}
	})

	t.Run("manager edits agents", func(t *testing.T) {
		active := true
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, authedRequest(http.MethodPatch, global.APIPrefix+"/admin/users/"+agent.ID, app.UpdateUserInput{
			Name: "Atendente Editado", Email: agent.Email, Role: app.RoleAgent, Active: &active,
		}, managerSession.Token))
		if rec.Code != http.StatusOK {
			t.Fatalf("manager edits agent = %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("disable revokes sessions and dev can restore then delete", func(t *testing.T) {
		inactive := false
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, authedRequest(http.MethodPatch, global.APIPrefix+"/admin/users/"+agent.ID, app.UpdateUserInput{
			Name: "Atendente Editado", Email: agent.Email, Role: app.RoleAgent, Active: &inactive,
			DisabledReason: "Desligamento", CurrentPassword: "dev-password-123",
		}, dev.Token))
		if rec.Code != http.StatusOK {
			t.Fatalf("dev disables agent = %d: %s", rec.Code, rec.Body.String())
		}
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, authedRequest(http.MethodGet, global.APIPrefix+"/admin/me", nil, agentSession.Token))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("disabled agent session = %d, want 401", rec.Code)
		}

		active := true
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, authedRequest(http.MethodPatch, global.APIPrefix+"/admin/users/"+agent.ID, app.UpdateUserInput{
			Name: "Atendente Editado", Email: agent.Email, Role: app.RoleAgent, Active: &active,
		}, dev.Token))
		if rec.Code != http.StatusOK {
			t.Fatalf("dev enables agent = %d: %s", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, authedRequest(http.MethodDelete, global.APIPrefix+"/admin/users/"+agent.ID, app.DeleteUserInput{CurrentPassword: "dev-password-123"}, dev.Token))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("dev deletes agent = %d: %s", rec.Code, rec.Body.String())
		}
		users, err := store.ListUsers(t.Context(), dev.User)
		if err != nil {
			t.Fatalf("list users: %v", err)
		}
		for _, user := range users {
			if user.ID == agent.ID {
				t.Fatalf("soft-deleted user remains in active directory")
			}
		}
	})

	t.Run("dev resets privileged MFA and revokes sessions", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, authedRequest(http.MethodPost, global.APIPrefix+"/admin/users/"+manager.ID+"/reset-mfa", app.DeleteUserInput{CurrentPassword: "dev-password-123"}, dev.Token))
		if rec.Code != http.StatusOK {
			t.Fatalf("reset manager MFA = %d: %s", rec.Code, rec.Body.String())
		}
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, authedRequest(http.MethodGet, global.APIPrefix+"/admin/me", nil, managerSession.Token))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("manager session after MFA reset = %d, want 401", rec.Code)
		}
	})
}

func TestPrivilegedLoginRequiresTOTPAfterEnrollment(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	const email = "mfa-dev@example.com"
	const password = "dev-password-123"
	if err := store.BootstrapDevUser(t.Context(), "Dev MFA", email, password); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := httpapi.New(store)
	_ = loginUser(t, mux, email, password)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, jsonRequest(http.MethodPost, global.APIPrefix+"/admin/login", app.LoginInput{Email: email, Password: password}))
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "mfa required") {
		t.Fatalf("login without TOTP = %d: %s", rec.Code, rec.Body.String())
	}
	secret, ok := testMFASecrets.Load(email)
	if !ok {
		t.Fatal("missing enrolled test MFA secret")
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, jsonRequest(http.MethodPost, global.APIPrefix+"/admin/login", app.LoginInput{
		Email: email, Password: password, TOTPCode: testTOTPCode(secret.(string), time.Now().UTC()),
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("login with TOTP = %d: %s", rec.Code, rec.Body.String())
	}
}

func createCall(t *testing.T, handler http.Handler) createCallResponse {
	t.Helper()
	return createCustomCall(t, handler, app.CreateCallInput{
		Name:        "Go User",
		Contact:     "11987654321",
		Category:    app.CategoryAccess,
		Description: "Preciso de ajuda com meu acesso.",
	})
}

func createCustomCall(t *testing.T, handler http.Handler, input app.CreateCallInput) createCallResponse {
	t.Helper()
	rec := httptest.NewRecorder()
	req := jsonRequest(http.MethodPost, global.APIPrefix+"/calls", input)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /calls = %d: %s", rec.Code, rec.Body.String())
	}
	var response createCallResponse
	decodeResponse(t, rec, &response)
	return response
}

func loginUser(t *testing.T, handler http.Handler, email, password string) app.Session {
	t.Helper()
	session, _ := loginUserWithCookie(t, handler, email, password)
	return session
}

var testMFASecrets sync.Map

func loginUserWithCookie(t *testing.T, handler http.Handler, email, password string) (app.Session, *http.Cookie) {
	t.Helper()
	input := app.LoginInput{Email: email, Password: password}
	if secret, ok := testMFASecrets.Load(strings.ToLower(email)); ok {
		input.TOTPCode = testTOTPCode(secret.(string), time.Now().UTC())
	}
	rec := httptest.NewRecorder()
	req := jsonRequest(http.MethodPost, global.APIPrefix+"/admin/login", input)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /admin/login = %d: %s", rec.Code, rec.Body.String())
	}
	var session app.Session
	decodeResponse(t, rec, &session)
	var cookie *http.Cookie
	for _, candidate := range rec.Result().Cookies() {
		if candidate.Name == global.SessionCookieName {
			cookie = candidate
			break
		}
	}
	if cookie == nil {
		t.Fatalf("login did not set %s cookie", global.SessionCookieName)
	}
	if session.User.MustChangePassword {
		change := httptest.NewRecorder()
		handler.ServeHTTP(change, authedRequest(http.MethodPost, global.APIPrefix+"/admin/me/password", app.ChangePasswordInput{
			CurrentPassword: password,
			NewPassword:     password,
		}, session.Token))
		if change.Code != http.StatusOK {
			t.Fatalf("POST /admin/me/password = %d: %s", change.Code, change.Body.String())
		}
		var response struct {
			User app.User `json:"user"`
		}
		decodeResponse(t, change, &response)
		session.User = response.User
	}
	if app.RequiresMFA(session.User) && !session.User.MFAEnabled {
		setupRec := httptest.NewRecorder()
		handler.ServeHTTP(setupRec, authedRequest(http.MethodPost, global.APIPrefix+"/admin/mfa/setup", map[string]string{}, session.Token))
		if setupRec.Code != http.StatusOK {
			t.Fatalf("POST /admin/mfa/setup = %d: %s", setupRec.Code, setupRec.Body.String())
		}
		var setup app.MFASetup
		decodeResponse(t, setupRec, &setup)
		testMFASecrets.Store(strings.ToLower(email), setup.Secret)
		confirmRec := httptest.NewRecorder()
		handler.ServeHTTP(confirmRec, authedRequest(http.MethodPost, global.APIPrefix+"/admin/mfa/confirm", app.MFAConfirmInput{
			Code: testTOTPCode(setup.Secret, time.Now().UTC()),
		}, session.Token))
		if confirmRec.Code != http.StatusOK {
			t.Fatalf("POST /admin/mfa/confirm = %d: %s", confirmRec.Code, confirmRec.Body.String())
		}
		var response struct {
			User app.User `json:"user"`
		}
		decodeResponse(t, confirmRec, &response)
		session.User = response.User
	}
	return session, cookie
}

func testTOTPCode(secret string, now time.Time) string {
	decoded, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	message := make([]byte, 8)
	binary.BigEndian.PutUint64(message, uint64(now.Unix()/30))
	mac := hmac.New(sha1.New, decoded)
	_, _ = mac.Write(message)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := (uint32(sum[offset])&0x7f)<<24 | uint32(sum[offset+1])<<16 | uint32(sum[offset+2])<<8 | uint32(sum[offset+3])
	return fmt.Sprintf("%06d", value%1_000_000)
}

func createUser(t *testing.T, handler http.Handler, token string, input app.CreateUserInput) app.User {
	t.Helper()
	rec := httptest.NewRecorder()
	req := authedRequest(http.MethodPost, global.APIPrefix+"/admin/users", input, token)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /admin/users = %d: %s", rec.Code, rec.Body.String())
	}
	var response struct {
		User app.User `json:"user"`
	}
	decodeResponse(t, rec, &response)
	return response.User
}

func postAuthed(t *testing.T, handler http.Handler, target, token string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := authedRequest(http.MethodPost, target, map[string]string{}, token)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST %s = %d: %s", target, rec.Code, rec.Body.String())
	}
}

func closeCall(t *testing.T, handler http.Handler, id, token string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := authedRequest(http.MethodPatch, global.APIPrefix+"/admin/calls/"+id, map[string]string{"status": app.StatusClosed}, token)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("close %s = %d: %s", id, rec.Code, rec.Body.String())
	}
}

func hasAuditAction(events []app.AuditEvent, action string) bool {
	for _, event := range events {
		if event.Action == action {
			return true
		}
	}
	return false
}

func jsonRequest(method, target string, body any) *http.Request {
	payload, _ := json.Marshal(body)
	req := httptest.NewRequest(method, target, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func authedRequest(method, target string, body any, token string) *http.Request {
	var req *http.Request
	if body == nil {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = jsonRequest(method, target, body)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

func decodeResponse(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.NewDecoder(rec.Body).Decode(dst); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, rec.Body.String())
	}
}

func loginDirect(t *testing.T, store *app.Store, email, password string) app.Session {
	t.Helper()
	session, err := store.Login(t.Context(), app.LoginInput{Email: email, Password: password})
	if err != nil {
		t.Fatalf("login direct: %v", err)
	}
	return session
}

func assertSecurityHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	expected := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "same-origin",
	}
	for name, value := range expected {
		if got := rec.Header().Get(name); got != value {
			t.Fatalf("%s = %q, want %q", name, got, value)
		}
	}
	if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") {
		t.Fatalf("Content-Security-Policy = %q, want frame-ancestors directive", got)
	}
}
