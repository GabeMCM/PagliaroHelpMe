package me

import (
	"context"

	"example.com/pagliaro/cmd/server/internal/app"
)

type repository interface {
	ChangeOwnPassword(context.Context, app.User, string, app.ChangePasswordInput) (app.User, error)
	ListUserSessions(context.Context, app.User, string) ([]app.UserSession, error)
	RevokeUserSession(context.Context, app.User, string) error
	BeginMFASetup(context.Context, app.User) (app.MFASetup, error)
	ConfirmMFASetup(context.Context, app.User, string) (app.User, error)
}
