package auth

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func (h handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		global.MethodNotAllowed(w)
		return
	}
	token, ok := global.SessionToken(r)
	if !ok {
		global.WriteError(w, http.StatusUnauthorized, "login required")
		return
	}
	if err := h.service.logout(r.Context(), token); err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.ClearSessionCookie(w, r)
	global.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
