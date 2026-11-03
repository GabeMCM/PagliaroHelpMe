package me

import (
	"net/http"
	"strings"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func (h handler) handleSessions(w http.ResponseWriter, r *http.Request) {
	user, ok := h.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		global.MethodNotAllowed(w)
		return
	}
	token, _ := global.SessionToken(r)
	sessions, err := h.service.sessions(r.Context(), user, token)
	if err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.WriteJSON(w, http.StatusOK, map[string][]app.UserSession{"sessions": sessions})
}

func (h handler) handleSessionByID(w http.ResponseWriter, r *http.Request) {
	user, ok := h.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodDelete {
		global.MethodNotAllowed(w)
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, global.APIPrefix+"/admin/me/sessions/"), "/")
	if id == "" || strings.Contains(id, "/") {
		global.NotFound(w)
		return
	}
	if err := h.service.revokeSession(r.Context(), user, id); err != nil {
		global.WriteDomainError(w, err)
		return
	}
	if token, _ := global.SessionToken(r); app.HashSessionToken(token) == id {
		global.ClearSessionCookie(w, r)
	}
	w.WriteHeader(http.StatusNoContent)
}
