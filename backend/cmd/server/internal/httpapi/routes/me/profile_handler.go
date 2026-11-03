package me

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func (h handler) handleProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := h.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		global.MethodNotAllowed(w)
		return
	}
	global.WriteJSON(w, http.StatusOK, map[string]app.User{"user": user})
}
