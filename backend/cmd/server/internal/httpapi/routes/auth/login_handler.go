package auth

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func (h handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		global.MethodNotAllowed(w)
		return
	}
	var input app.LoginInput
	if err := global.DecodeBody(r, &input); err != nil {
		global.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	account := strings.ToLower(strings.TrimSpace(input.Email))
	if allowed, retryAfter := h.guard.Allow(account); !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retryAfter.Seconds()))))
		h.service.recordFailure(r.Context(), "", account, "account_throttled")
		global.WriteError(w, http.StatusTooManyRequests, "account temporarily locked")
		return
	}
	session, err := h.service.login(r.Context(), input)
	if err != nil {
		h.recordLoginError(account, err)
		global.WriteDomainError(w, err)
		return
	}
	h.guard.Reset(account)
	global.SetSessionCookie(w, r, session)
	global.WriteJSON(w, http.StatusOK, session)
}

func (h handler) recordLoginError(account string, err error) {
	if errors.Is(err, app.ErrMFARequired) {
		h.guard.Reset(account)
		return
	}
	if errors.Is(err, app.ErrUnauthorized) {
		h.guard.Fail(account)
	}
}
