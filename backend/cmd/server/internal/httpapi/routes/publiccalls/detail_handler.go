package publiccalls

import (
	"net/http"
	"strings"

	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func (h handler) handleDetail(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, global.APIPrefix+"/calls/")
	if id == "" || strings.Contains(id, "/") {
		global.NotFound(w)
		return
	}
	if r.Method != http.MethodGet {
		global.MethodNotAllowed(w)
		return
	}
	detail, err := h.service.detail(r.Context(), id)
	if err != nil {
		global.WriteDomainError(w, err)
		return
	}
	global.WriteJSON(w, http.StatusOK, detail)
}
