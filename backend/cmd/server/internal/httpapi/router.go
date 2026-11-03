package httpapi

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
	"example.com/pagliaro/cmd/server/internal/httpapi/routes/admincalls"
	"example.com/pagliaro/cmd/server/internal/httpapi/routes/auth"
	"example.com/pagliaro/cmd/server/internal/httpapi/routes/dashboard"
	"example.com/pagliaro/cmd/server/internal/httpapi/routes/health"
	"example.com/pagliaro/cmd/server/internal/httpapi/routes/me"
	"example.com/pagliaro/cmd/server/internal/httpapi/routes/publiccalls"
	"example.com/pagliaro/cmd/server/internal/httpapi/routes/users"
)

func New(store *app.Store) http.Handler {
	mux := http.NewServeMux()
	authenticator := global.Authenticator{Store: store}
	health.Register(mux)
	publiccalls.Register(mux, store)
	auth.Register(mux, store)
	me.Register(mux, store, authenticator)
	users.Register(mux, store, authenticator)
	dashboard.Register(mux, store, authenticator)
	admincalls.Register(mux, store, authenticator)
	return global.Wrap(mux)
}
