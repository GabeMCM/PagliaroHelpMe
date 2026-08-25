package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"example.com/pagliaro/internal/app"
)

func TestPublicLoginOwnershipAndDashboardFlow(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}

	mux := newServer(store, "../../static")

	t.Run("serves public create page and admin page on dedicated path", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET / = %d, want 200", rec.Code)
		}
		assertSecurityHeaders(t, rec)
		if !strings.Contains(rec.Body.String(), `href="/admin"`) {
			t.Fatalf("public page does not link to admin login")
		}

		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /admin = %d, want 200", rec.Code)
		}
		assertSecurityHeaders(t, rec)
	})

	call := createCall(t, mux)
	if !strings.HasPrefix(call.ID, "CH-") {
		t.Fatalf("id = %q, want CH- prefix", call.ID)
	}
	if len(call.ID) < 20 {
		t.Fatalf("id = %q, want high-entropy public id", call.ID)
	}

	t.Run("tracks public detail", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/calls/"+call.ID, nil)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /calls/{id} = %d: %s", rec.Code, rec.Body.String())
		}
		var detail app.CallDetail
		decodeResponse(t, rec, &detail)
		if detail.Call.ID != call.ID {
			t.Fatalf("detail id = %q, want %q", detail.Call.ID, call.ID)
		}

		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/calls/CH-"+strings.Repeat("A", 26), nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET missing public detail = %d, want 404", rec.Code)
		}
	})

	t.Run("rejects dashboard without session", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("GET /admin/dashboard = %d, want 401", rec.Code)
		}
	})

	dev := loginUser(t, mux, "dev@example.com", "dev-password")
	agent := createUser(t, mux, dev.Token, app.CreateUserInput{
		Name:     "Atendente",
		Email:    "atendente@example.com",
		Password: "agent-password",
		Role:     app.RoleAgent,
	})
	secondAgent := createUser(t, mux, dev.Token, app.CreateUserInput{
		Name:     "Outro Atendente",
		Email:    "outro@example.com",
		Password: "other-password",
		Role:     app.RoleAgent,
	})
	_ = secondAgent

	agentSession := loginUser(t, mux, "atendente@example.com", "agent-password")
	otherSession := loginUser(t, mux, "outro@example.com", "other-password")

	t.Run("agent sees open unassigned calls", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := authedRequest(http.MethodGet, "/admin/calls?status=aberto&scope=available", nil, agentSession.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /admin/calls = %d: %s", rec.Code, rec.Body.String())
		}
		var response struct {
			Calls []app.Call `json:"calls"`
		}
		decodeResponse(t, rec, &response)
		if len(response.Calls) != 1 {
			t.Fatalf("calls len = %d, want 1", len(response.Calls))
		}
	})

	t.Run("agent assigns call to self", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := authedRequest(http.MethodPost, "/admin/calls/"+call.ID+"/assign", map[string]string{}, agentSession.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST assign = %d: %s", rec.Code, rec.Body.String())
		}
		var response struct {
			Call app.Call `json:"call"`
		}
		decodeResponse(t, rec, &response)
		if response.Call.AssignedUserID == nil || *response.Call.AssignedUserID != agent.ID {
			t.Fatalf("assigned user = %#v, want %q", response.Call.AssignedUserID, agent.ID)
		}
		if response.Call.Status != app.StatusInProgress {
			t.Fatalf("status = %q, want %q", response.Call.Status, app.StatusInProgress)
		}
	})

	t.Run("other agent cannot access assigned call", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := authedRequest(http.MethodGet, "/admin/calls/"+call.ID, nil, otherSession.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("GET assigned call as other agent = %d, want 401", rec.Code)
		}
	})

	t.Run("other agent cannot assign an already assigned call", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := authedRequest(http.MethodPost, "/admin/calls/"+call.ID+"/assign", map[string]string{}, otherSession.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST assign as other agent = %d, want 400", rec.Code)
		}
	})

	t.Run("assigned agent responds and closes call", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := authedRequest(http.MethodPost, "/admin/calls/"+call.ID+"/messages", map[string]string{"text": "Resolvido."}, agentSession.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST message = %d: %s", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodPatch, "/admin/calls/"+call.ID, map[string]string{"status": app.StatusClosed}, agentSession.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("PATCH close = %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("manager role sees resolved totals by user", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := authedRequest(http.MethodGet, "/admin/dashboard", nil, dev.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET dashboard = %d: %s", rec.Code, rec.Body.String())
		}
		var dashboard app.Dashboard
		decodeResponse(t, rec, &dashboard)
		if dashboard.ResolvedTotal != 1 {
			t.Fatalf("resolved total = %d, want 1", dashboard.ResolvedTotal)
		}
		if len(dashboard.ResolvedByUser) != 1 || dashboard.ResolvedByUser[0].Email != "atendente@example.com" {
			t.Fatalf("resolved by user = %#v", dashboard.ResolvedByUser)
		}
	})

	t.Run("logout revokes the session server-side", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := authedRequest(http.MethodPost, "/admin/logout", map[string]string{}, dev.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /admin/logout = %d: %s", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodGet, "/admin/me", nil, dev.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("GET /admin/me after logout = %d, want 401", rec.Code)
		}
	})
}

func TestSameContactCanOpenMultipleCalls(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	mux := newServer(store, "../../static")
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
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := newServer(store, "../../static")
	dev := loginUser(t, mux, "dev@example.com", "dev-password")
	openCall := createCall(t, mux)
	inProgressCall := createCustomCall(t, mux, app.CreateCallInput{
		Name: "Outro cliente", Contact: "11987654322", Category: app.CategoryTechnical, Description: "Chamado em tratamento.",
	})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodPost, "/admin/calls/"+inProgressCall.ID+"/assign", map[string]string{}, dev.Token))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST assign = %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodGet, "/admin/calls?scope=all", nil, dev.Token))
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
	mux := newServer(store, "../../static")

	t.Run("applies security headers to API responses", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := jsonRequest(http.MethodPost, "/calls", app.CreateCallInput{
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
			req := jsonRequest(http.MethodPost, "/admin/login", app.LoginInput{
				Email:    "none@example.com",
				Password: "wrong-password",
			})
			req.Header.Set("X-Forwarded-For", "203.0.113.10")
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
			req := jsonRequest(http.MethodPost, "/calls", app.CreateCallInput{
				Name:        "Flood Test",
				Contact:     "11987654321",
				Category:    app.CategoryGeneral,
				Description: "Teste de limite.",
			})
			req.Header.Set("X-Forwarded-For", "203.0.113.20")
			mux.ServeHTTP(rec, req)
			if i < 10 && rec.Code != http.StatusCreated {
				t.Fatalf("create attempt %d = %d, want 201", i+1, rec.Code)
			}
			if i == 10 && rec.Code != http.StatusTooManyRequests {
				t.Fatalf("create attempt %d = %d, want 429", i+1, rec.Code)
			}
		}

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/track", nil)
		req.Header.Set("X-Forwarded-For", "203.0.113.20")
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /track after create limit = %d, want 200", rec.Code)
		}
	})
}

func TestAssignCallIsAtomic(t *testing.T) {
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	devSession := loginDirect(t, store, "dev@example.com", "dev-password")
	agentA, err := store.CreateUser(t.Context(), devSession.User, app.CreateUserInput{
		Name:     "Agent A",
		Email:    "agent-a@example.com",
		Password: "agent-a-password",
		Role:     app.RoleAgent,
	})
	if err != nil {
		t.Fatalf("create agent A: %v", err)
	}
	agentB, err := store.CreateUser(t.Context(), devSession.User, app.CreateUserInput{
		Name:     "Agent B",
		Email:    "agent-b@example.com",
		Password: "agent-b-password",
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
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := newServer(store, "../../static")
	session := loginUser(t, mux, "dev@example.com", "dev-password")
	createCustomCall(t, mux, app.CreateCallInput{
		Name:        "=cmd",
		Contact:     "11999999999",
		Category:    app.CategoryFinancial,
		Description: "Exportacao segura.",
	})

	rec := httptest.NewRecorder()
	req := authedRequest(http.MethodGet, "/admin/calls?export=csv", nil, session.Token)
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
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := newServer(store, "../../static")

	rec := httptest.NewRecorder()
	req := jsonRequest(http.MethodPost, "/calls", app.CreateCallInput{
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
	req = jsonRequest(http.MethodPost, "/calls", app.CreateCallInput{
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

	dev := loginUser(t, mux, "dev@example.com", "dev-password")
	if total, err := store.CountAuditEvents(t.Context(), app.AuditUserLogin); err != nil || total != 1 {
		t.Fatalf("login audit total=%d err=%v, want 1 nil", total, err)
	}
	agent := createUser(t, mux, dev.Token, app.CreateUserInput{
		Name:     "SLA Agent",
		Email:    "sla-agent@example.com",
		Password: "agent-password",
		Role:     app.RoleAgent,
	})
	if total, err := store.CountAuditEvents(t.Context(), app.AuditUserCreate); err != nil || total != 1 {
		t.Fatalf("create user audit total=%d err=%v, want 1 nil", total, err)
	}

	rec = httptest.NewRecorder()
	req = authedRequest(http.MethodGet, "/admin/calls?category=financeiro", nil, dev.Token)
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

	agentSession := loginUser(t, mux, "sla-agent@example.com", "agent-password")
	rec = httptest.NewRecorder()
	req = authedRequest(http.MethodPost, "/admin/calls/"+call.ID+"/assign", map[string]string{}, agentSession.Token)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("assign call = %d: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = authedRequest(http.MethodPost, "/admin/calls/"+call.ID+"/messages", map[string]string{"text": "Resolvido."}, agentSession.Token)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("message call = %d: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = authedRequest(http.MethodPatch, "/admin/calls/"+call.ID, map[string]string{"status": app.StatusClosed}, agentSession.Token)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("close call = %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = authedRequest(http.MethodGet, "/admin/calls/"+call.ID, nil, agentSession.Token)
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
	publicTarget := "/calls/" + call.ID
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
	req = authedRequest(http.MethodGet, "/admin/dashboard", nil, dev.Token)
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
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := newServer(store, "../../static")

	dev := loginUser(t, mux, "dev@example.com", "dev-password")
	_ = createUser(t, mux, dev.Token, app.CreateUserInput{
		Name:     "Agent A",
		Email:    "scope-a@example.com",
		Password: "agent-a-password",
		Role:     app.RoleAgent,
	})
	agentB := createUser(t, mux, dev.Token, app.CreateUserInput{
		Name:     "Agent B",
		Email:    "scope-b@example.com",
		Password: "agent-b-password",
		Role:     app.RoleAgent,
	})
	sessionA := loginUser(t, mux, "scope-a@example.com", "agent-a-password")
	sessionB := loginUser(t, mux, "scope-b@example.com", "agent-b-password")

	t.Run("manager lists users and agent cannot", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := authedRequest(http.MethodGet, "/admin/users", nil, dev.Token)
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
		req = authedRequest(http.MethodGet, "/admin/users", nil, sessionA.Token)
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

	postAuthed(t, mux, "/admin/calls/"+callA.ID+"/assign", sessionA.Token)
	postAuthed(t, mux, "/admin/calls/"+callB.ID+"/assign", sessionB.Token)

	t.Run("agent default and all scopes only show owned calls", func(t *testing.T) {
		for _, target := range []string{"/admin/calls", "/admin/calls?scope=all"} {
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
		req := authedRequest(http.MethodGet, "/admin/calls?scope=available", nil, sessionA.Token)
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
		req := authedRequest(http.MethodGet, "/admin/calls?assigned_user_id="+agentB.ID, nil, dev.Token)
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
		req := authedRequest(http.MethodPatch, "/admin/calls/"+callA.ID+"/internal-note", map[string]string{"internal_note": "Nota privada"}, sessionA.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("PATCH note as owner = %d: %s", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodPatch, "/admin/calls/"+callA.ID+"/internal-note", map[string]string{"internal_note": "Outra nota"}, sessionB.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("PATCH note as other agent = %d, want 401", rec.Code)
		}

		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodPatch, "/admin/calls/"+callA.ID+"/internal-note", map[string]string{"internal_note": "Nota gerente"}, dev.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("PATCH note as manager = %d: %s", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodGet, "/admin/calls/"+callA.ID, nil, sessionA.Token)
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
		publicTarget := "/calls/" + callA.ID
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
		req := authedRequest(http.MethodPost, "/admin/calls/"+available.ID+"/reopen", map[string]string{}, dev.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST reopen open call = %d, want 400", rec.Code)
		}

		closeCall(t, mux, callB.ID, sessionB.Token)
		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodPost, "/admin/calls/"+callB.ID+"/reopen", map[string]string{}, sessionA.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("POST reopen as other agent = %d, want 401", rec.Code)
		}

		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodPost, "/admin/calls/"+callB.ID+"/reopen", map[string]string{}, dev.Token)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST reopen as manager = %d: %s", rec.Code, rec.Body.String())
		}

		closeCall(t, mux, callA.ID, sessionA.Token)
		rec = httptest.NewRecorder()
		req = authedRequest(http.MethodPost, "/admin/calls/"+callA.ID+"/reopen", map[string]string{}, sessionA.Token)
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
		req = authedRequest(http.MethodGet, "/admin/calls/"+callA.ID, nil, sessionA.Token)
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
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := newServer(store, "../../static")
	dev := loginUser(t, mux, "dev@example.com", "dev-password")
	manager := createUser(t, mux, dev.Token, app.CreateUserInput{
		Name: "Gerente", Email: "manager@example.com", Password: "manager-password", Role: app.RoleManager,
	})
	managerSession := loginUser(t, mux, manager.Email, "manager-password")
	call := createCall(t, mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodDelete, "/admin/calls/"+call.ID, nil, managerSession.Token))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("manager DELETE call = %d, want 401", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodDelete, "/admin/calls/"+call.ID, nil, dev.Token))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("dev DELETE call = %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/calls/"+call.ID, nil))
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
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	mux := newServer(store, "../../static")
	dev := loginUser(t, mux, "dev@example.com", "dev-password")
	owner := createUser(t, mux, dev.Token, app.CreateUserInput{
		Name: "Owner Agent", Email: "owner@example.com", Password: "owner-password", Role: app.RoleAgent,
	})
	helper := createUser(t, mux, dev.Token, app.CreateUserInput{
		Name: "Helper Agent", Email: "helper@example.com", Password: "helper-password", Role: app.RoleAgent,
	})
	ownerSession := loginUser(t, mux, owner.Email, "owner-password")
	helperSession := loginUser(t, mux, helper.Email, "helper-password")
	call := createCall(t, mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodPost, "/admin/calls/"+call.ID+"/messages", map[string]string{"text": "Sem assumir."}, helperSession.Token))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unassigned message = %d, want 401", rec.Code)
	}

	postAuthed(t, mux, "/admin/calls/"+call.ID+"/assign", ownerSession.Token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodPost, "/admin/calls/"+call.ID+"/request-help", map[string]string{"reason": "Preciso de apoio tecnico."}, ownerSession.Token))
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
	mux.ServeHTTP(rec, authedRequest(http.MethodGet, "/admin/calls?scope=available", nil, helperSession.Token))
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

	postAuthed(t, mux, "/admin/calls/"+call.ID+"/assign", helperSession.Token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodPost, "/admin/calls/"+call.ID+"/messages", map[string]string{"text": "Entrei para ajudar."}, helperSession.Token))
	if rec.Code != http.StatusCreated {
		t.Fatalf("helper message = %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, authedRequest(http.MethodGet, "/admin/calls/"+call.ID, nil, ownerSession.Token))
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
	req := jsonRequest(http.MethodPost, "/calls", input)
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
	rec := httptest.NewRecorder()
	req := jsonRequest(http.MethodPost, "/admin/login", app.LoginInput{Email: email, Password: password})
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /admin/login = %d: %s", rec.Code, rec.Body.String())
	}
	var session app.Session
	decodeResponse(t, rec, &session)
	return session
}

func createUser(t *testing.T, handler http.Handler, token string, input app.CreateUserInput) app.User {
	t.Helper()
	rec := httptest.NewRecorder()
	req := authedRequest(http.MethodPost, "/admin/users", input, token)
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
	req := authedRequest(http.MethodPatch, "/admin/calls/"+id, map[string]string{"status": app.StatusClosed}, token)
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
