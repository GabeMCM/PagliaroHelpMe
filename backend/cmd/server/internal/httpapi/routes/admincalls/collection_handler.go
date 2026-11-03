package admincalls

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func (h handler) handleCollection(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != global.APIPrefix+"/admin/calls" {
		global.NotFound(w)
		return
	}
	user, ok := h.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		global.MethodNotAllowed(w)
		return
	}
	if r.URL.Query().Get("export") == "csv" {
		h.export(w, r, user)
		return
	}
	calls, err := h.service.list(r.Context(), user, filterFromRequest(r))
	if err != nil {
		global.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	global.WriteJSON(w, http.StatusOK, map[string]any{"calls": calls})
}

func (h handler) export(w http.ResponseWriter, r *http.Request, user app.User) {
	filename, data, err := h.service.export(r.Context(), user, filterFromRequest(r))
	if err != nil {
		global.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	header := w.Header()
	header.Set("Content-Type", "text/csv; charset=utf-8")
	header.Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	header.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
