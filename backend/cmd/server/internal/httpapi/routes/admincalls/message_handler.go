package admincalls

import (
	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
	"net/http"
)

func (h handler) handleMessage(w http.ResponseWriter, r *http.Request, user app.User, id string) {
	if r.Method != http.MethodPost {
		global.MethodNotAllowed(w)
		return
	}
	var input struct {
		Text string `json:"text"`
	}
	if err := global.DecodeBody(r, &input); err != nil {
		global.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	message, err := h.service.message(r.Context(), user, id, input.Text)
	if err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.WriteJSON(w, http.StatusCreated, map[string]app.Message{"message": message})
}
