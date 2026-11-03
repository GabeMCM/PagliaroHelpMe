package users

import (
	"net/http"
	"strconv"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func (h handler) handleCollection(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		h.list(w, r, actor)
		return
	}
	if r.Method == http.MethodPost {
		h.create(w, r, actor)
		return
	}
	global.MethodNotAllowed(w)
}

func (h handler) list(w http.ResponseWriter, r *http.Request, actor app.User) {
	query := r.URL.Query()
	limit, _ := strconv.Atoi(query.Get("limit"))
	offset, _ := strconv.Atoi(query.Get("offset"))
	result, err := h.service.list(r.Context(), actor, app.ListUsersFilter{Query: query.Get("q"), Limit: limit, Offset: offset})
	if err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.WriteJSON(w, http.StatusOK, result)
}

func (h handler) create(w http.ResponseWriter, r *http.Request, actor app.User) {
	var input app.CreateUserInput
	if err := global.DecodeBody(r, &input); err != nil {
		global.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	created, err := h.service.create(r.Context(), actor, input)
	if err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.WriteJSON(w, http.StatusCreated, map[string]app.User{"user": created})
}
