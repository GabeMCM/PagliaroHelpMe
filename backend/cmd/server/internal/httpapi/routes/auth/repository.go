package auth

import (
	"context"
	"example.com/pagliaro/cmd/server/internal/app"
)

type repository interface {
	Login(context.Context, app.LoginInput) (app.Session, error)
	Logout(context.Context, string) error
	RecordFailedLogin(context.Context, string, string, string) error
}
