package admincalls

import (
	"net/http"
	"strings"

	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func (h handler) handleItem(w http.ResponseWriter, r *http.Request) {
	user, ok := h.auth.RequireUser(w, r)
	if !ok {
		return
	}
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, global.APIPrefix+"/admin/calls/"), "/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		global.NotFound(w)
		return
	}
	id := parts[0]
	if len(parts) == 1 {
		h.handleDetail(w, r, user, id)
		return
	}
	if len(parts) != 2 {
		global.NotFound(w)
		return
	}
	switch parts[1] {
	case "messages":
		h.handleMessage(w, r, user, id)
	case "assign":
		h.handleAssign(w, r, user, id)
	case "request-help":
		h.handleHelp(w, r, user, id)
	case "internal-note":
		h.handleInternalNote(w, r, user, id)
	case "reopen":
		h.handleReopen(w, r, user, id)
	default:
		global.NotFound(w)
	}
}
