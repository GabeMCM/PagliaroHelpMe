package publiccalls

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func (h handler) handleCreate(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != global.APIPrefix+"/calls" {
		global.NotFound(w)
		return
	}
	if r.Method != http.MethodPost {
		global.MethodNotAllowed(w)
		return
	}

	var input app.CreateCallInput
	if err := global.DecodeBody(r, &input); err != nil {
		global.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	call, err := h.service.create(r.Context(), input)
	if err != nil {
		global.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	global.WriteJSON(w, http.StatusCreated, map[string]string{"id": call.ID})
}
