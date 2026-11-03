package admincalls

import (
	"net/http"
	"strconv"

	"example.com/pagliaro/cmd/server/internal/app"
)

func filterFromRequest(r *http.Request) app.ListCallsFilter {
	query := r.URL.Query()
	limit, _ := strconv.Atoi(query.Get("limit"))
	offset, _ := strconv.Atoi(query.Get("offset"))
	return app.ListCallsFilter{Status: query.Get("status"), Category: query.Get("category"), AssignedUserID: query.Get("assigned_user_id"), Scope: query.Get("scope"), From: query.Get("from"), To: query.Get("to"), Query: query.Get("q"), Limit: limit, Offset: offset}
}
