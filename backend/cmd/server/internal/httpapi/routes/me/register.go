package me

import (
	"net/http"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi/global"
)

type handler struct {
	service service
	auth    global.Authenticator
}

func Register(mux *http.ServeMux, store *app.Store, auth global.Authenticator) {
	h := handler{service: service{repository: store}, auth: auth}
	mux.HandleFunc(global.APIPrefix+"/admin/me", h.handleProfile)
	mux.HandleFunc(global.APIPrefix+"/admin/me/password", h.handlePassword)
	mux.HandleFunc(global.APIPrefix+"/admin/me/sessions", h.handleSessions)
	mux.HandleFunc(global.APIPrefix+"/admin/me/sessions/", h.handleSessionByID)
	mux.HandleFunc(global.APIPrefix+"/admin/mfa/setup", h.handleMFASetup)
	mux.HandleFunc(global.APIPrefix+"/admin/mfa/confirm", h.handleMFAConfirm)
}
