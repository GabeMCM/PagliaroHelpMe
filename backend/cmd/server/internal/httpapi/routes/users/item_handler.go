package users

import (
	"net/http"
	"strings"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func (h handler) handleItem(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.auth.RequireUser(w, r)
	if !ok {
		return
	}
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, global.APIPrefix+"/admin/users/"), "/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		global.NotFound(w)
		return
	}
	id := parts[0]
	if len(parts) == 1 {
		h.handleUser(w, r, actor, id)
		return
	}
	if len(parts) == 2 && parts[1] == "reset-password" && r.Method == http.MethodPost {
		h.resetPassword(w, r, actor, id)
		return
	}
	if len(parts) == 2 && parts[1] == "reset-mfa" && r.Method == http.MethodPost {
		h.resetMFA(w, r, actor, id)
		return
	}
	global.NotFound(w)
}

func (h handler) handleUser(w http.ResponseWriter, r *http.Request, actor app.User, id string) {
	switch r.Method {
	case http.MethodPatch:
		h.update(w, r, actor, id)
	case http.MethodDelete:
		h.delete(w, r, actor, id)
	default:
		global.MethodNotAllowed(w)
	}
}

func (h handler) update(w http.ResponseWriter, r *http.Request, actor app.User, id string) {
	var input app.UpdateUserInput
	if err := global.DecodeBody(r, &input); err != nil {
		global.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	updated, err := h.service.update(r.Context(), actor, id, input)
	if err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.WriteJSON(w, http.StatusOK, map[string]app.User{"user": updated})
}

func (h handler) delete(w http.ResponseWriter, r *http.Request, actor app.User, id string) {
	var input app.DeleteUserInput
	if err := global.DecodeBody(r, &input); err != nil {
		global.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.service.delete(r.Context(), actor, id, input.CurrentPassword); err != nil {
		global.WriteDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handler) resetPassword(w http.ResponseWriter, r *http.Request, actor app.User, id string) {
	var input app.ResetPasswordInput
	if err := global.DecodeBody(r, &input); err != nil {
		global.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.service.resetPassword(r.Context(), actor, id, input); err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h handler) resetMFA(w http.ResponseWriter, r *http.Request, actor app.User, id string) {
	var input app.DeleteUserInput
	if err := global.DecodeBody(r, &input); err != nil {
		global.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.service.resetMFA(r.Context(), actor, id, input.CurrentPassword); err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
