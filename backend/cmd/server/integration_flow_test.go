package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func TestPublicLoginOwnershipAndDashboardFlow(t *testing.T) {
	handler := newIntegrationHandler(t)
	assertHealthAndNoFrontend(t, handler)
	call := createCall(t, handler)
	assertPublicCallID(t, call.ID)
	assertPublicTracking(t, handler, call.ID)
	assertDashboardRequiresSession(t, handler)

	dev := loginUser(t, handler, "dev@example.com", "dev-password-123")
	assertCookieSessionFlow(t, handler)
	agent, agentSession, otherSession := createFlowAgents(t, handler, dev.Token)
	assertAgentCanSeeAvailableCall(t, handler, agentSession.Token)
	assertAgentCanAssignCall(t, handler, call.ID, agent.ID, agentSession.Token)
	assertOtherAgentCannotAccessCall(t, handler, call.ID, otherSession.Token)
	assertOtherAgentCannotAssignCall(t, handler, call.ID, otherSession.Token)
	assertAgentCanResolveCall(t, handler, call.ID, agentSession.Token)
	assertDashboardResolution(t, handler, dev.Token)
	assertLogoutRevokesSession(t, handler, dev.Token)
}

func newIntegrationHandler(t *testing.T) http.Handler {
	t.Helper()
	store, err := app.OpenStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.BootstrapDevUser(t.Context(), "Dev", "dev@example.com", "dev-password-123"); err != nil {
		t.Fatalf("bootstrap dev: %v", err)
	}
	return httpapi.New(store)
}

func assertHealthAndNoFrontend(t *testing.T, handler http.Handler) {
	t.Helper()
	rec := serve(handler, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz = %d, want 200", rec.Code)
	}
	assertSecurityHeaders(t, rec)
	rec = serve(handler, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET / = %d, want 404", rec.Code)
	}
}

func assertPublicCallID(t *testing.T, id string) {
	t.Helper()
	if !strings.HasPrefix(id, "CH-") {
		t.Fatalf("id = %q, want CH- prefix", id)
	}
	if len(id) < 20 {
		t.Fatalf("id = %q, want high-entropy public id", id)
	}
}

func assertPublicTracking(t *testing.T, handler http.Handler, callID string) {
	t.Helper()
	rec := serve(handler, httptest.NewRequest(http.MethodGet, global.APIPrefix+"/calls/"+callID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /calls/{id} = %d: %s", rec.Code, rec.Body.String())
	}
	var detail app.CallDetail
	decodeResponse(t, rec, &detail)
	if detail.Call.ID != callID {
		t.Fatalf("detail id = %q, want %q", detail.Call.ID, callID)
	}
	if detail.Call.Contact != "" {
		t.Fatalf("public detail leaked contact %q", detail.Call.Contact)
	}
	rec = serve(handler, httptest.NewRequest(http.MethodGet, global.APIPrefix+"/calls/CH-"+strings.Repeat("A", 26), nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET missing public detail = %d, want 404", rec.Code)
	}
}

func assertDashboardRequiresSession(t *testing.T, handler http.Handler) {
	t.Helper()
	rec := serve(handler, httptest.NewRequest(http.MethodGet, global.APIPrefix+"/admin/dashboard", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /admin/dashboard = %d, want 401", rec.Code)
	}
}

func assertCookieSessionFlow(t *testing.T, handler http.Handler) {
	t.Helper()
	session, cookie := loginUserWithCookie(t, handler, "dev@example.com", "dev-password-123")
	if !cookie.HttpOnly || cookie.Path != "/" || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("session cookie flags = HttpOnly:%v Path:%q SameSite:%v", cookie.HttpOnly, cookie.Path, cookie.SameSite)
	}
	req := httptest.NewRequest(http.MethodGet, global.APIPrefix+"/admin/me", nil)
	req.AddCookie(cookie)
	rec := serve(handler, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /admin/me with cookie = %d: %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, global.APIPrefix+"/admin/logout", nil)
	req.AddCookie(cookie)
	rec = serve(handler, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /admin/logout with cookie = %d: %s", rec.Code, rec.Body.String())
	}
	assertSessionCookieCleared(t, rec)
	rec = serve(handler, authedRequest(http.MethodGet, global.APIPrefix+"/admin/me", nil, session.Token))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /admin/me after cookie logout = %d, want 401", rec.Code)
	}
}

func assertSessionCookieCleared(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == global.SessionCookieName && cookie.MaxAge < 0 {
			return
		}
	}
	t.Fatal("logout did not clear session cookie")
}

func createFlowAgents(t *testing.T, handler http.Handler, devToken string) (app.User, app.Session, app.Session) {
	t.Helper()
	agent := createUser(t, handler, devToken, app.CreateUserInput{Name: "Atendente", Email: "atendente@example.com", Password: "agent-password-123", Role: app.RoleAgent})
	createUser(t, handler, devToken, app.CreateUserInput{Name: "Outro Atendente", Email: "outro@example.com", Password: "other-password-123", Role: app.RoleAgent})
	return agent, loginUser(t, handler, "atendente@example.com", "agent-password-123"), loginUser(t, handler, "outro@example.com", "other-password-123")
}

func assertAgentCanSeeAvailableCall(t *testing.T, handler http.Handler, token string) {
	t.Helper()
	rec := serve(handler, authedRequest(http.MethodGet, global.APIPrefix+"/admin/calls?status=aberto&scope=available", nil, token))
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
}

func assertAgentCanAssignCall(t *testing.T, handler http.Handler, callID, agentID, token string) {
	t.Helper()
	rec := serve(handler, authedRequest(http.MethodPost, global.APIPrefix+"/admin/calls/"+callID+"/assign", map[string]string{}, token))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST assign = %d: %s", rec.Code, rec.Body.String())
	}
	var response struct {
		Call app.Call `json:"call"`
	}
	decodeResponse(t, rec, &response)
	if response.Call.AssignedUserID == nil || *response.Call.AssignedUserID != agentID {
		t.Fatalf("assigned user = %#v, want %q", response.Call.AssignedUserID, agentID)
	}
	if response.Call.Status != app.StatusInProgress {
		t.Fatalf("status = %q, want %q", response.Call.Status, app.StatusInProgress)
	}
}

func assertOtherAgentCannotAccessCall(t *testing.T, handler http.Handler, callID, token string) {
	t.Helper()
	rec := serve(handler, authedRequest(http.MethodGet, global.APIPrefix+"/admin/calls/"+callID, nil, token))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET assigned call as other agent = %d, want 401", rec.Code)
	}
}

func assertOtherAgentCannotAssignCall(t *testing.T, handler http.Handler, callID, token string) {
	t.Helper()
	rec := serve(handler, authedRequest(http.MethodPost, global.APIPrefix+"/admin/calls/"+callID+"/assign", map[string]string{}, token))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST assign as other agent = %d, want 400", rec.Code)
	}
}

func assertAgentCanResolveCall(t *testing.T, handler http.Handler, callID, token string) {
	t.Helper()
	rec := serve(handler, authedRequest(http.MethodPost, global.APIPrefix+"/admin/calls/"+callID+"/messages", map[string]string{"text": "Resolvido."}, token))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST message = %d: %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, authedRequest(http.MethodPatch, global.APIPrefix+"/admin/calls/"+callID, map[string]string{"status": app.StatusClosed}, token))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH close = %d: %s", rec.Code, rec.Body.String())
	}
}

func assertDashboardResolution(t *testing.T, handler http.Handler, token string) {
	t.Helper()
	rec := serve(handler, authedRequest(http.MethodGet, global.APIPrefix+"/admin/dashboard", nil, token))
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
}

func assertLogoutRevokesSession(t *testing.T, handler http.Handler, token string) {
	t.Helper()
	rec := serve(handler, authedRequest(http.MethodPost, global.APIPrefix+"/admin/logout", map[string]string{}, token))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /admin/logout = %d: %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, authedRequest(http.MethodGet, global.APIPrefix+"/admin/me", nil, token))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /admin/me after logout = %d, want 401", rec.Code)
	}
}

func serve(handler http.Handler, request *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}
