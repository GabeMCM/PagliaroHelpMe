package me

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func (h handler) handleMFASetup(w http.ResponseWriter, r *http.Request) {
	user, ok := h.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		global.MethodNotAllowed(w)
		return
	}
	setup, err := h.service.beginMFA(r.Context(), user)
	if err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.WriteJSON(w, http.StatusOK, setup)
}

func (h handler) handleMFAConfirm(w http.ResponseWriter, r *http.Request) {
	user, ok := h.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		global.MethodNotAllowed(w)
		return
	}
	var input app.MFAConfirmInput
	if err := global.DecodeBody(r, &input); err != nil {
		global.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	updated, err := h.service.confirmMFA(r.Context(), user, input)
	if err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.WriteJSON(w, http.StatusOK, map[string]app.User{"user": updated})
}
