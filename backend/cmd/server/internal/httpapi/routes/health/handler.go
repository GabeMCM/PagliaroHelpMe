package health

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

func handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		global.MethodNotAllowed(w)
		return
	}
	global.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
