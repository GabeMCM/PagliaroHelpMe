package users

import (
	"context"

	"example.com/pagliaro/cmd/server/internal/app"
)

type repository interface {
	ListUsersPage(context.Context, app.User, app.ListUsersFilter) (app.UserList, error)
	CreateUser(context.Context, app.User, app.CreateUserInput) (app.User, error)
	UpdateUser(context.Context, app.User, string, app.UpdateUserInput) (app.User, error)
	DeleteUser(context.Context, app.User, string, string) error
	ResetUserPassword(context.Context, app.User, string, app.ResetPasswordInput) error
	ResetUserMFA(context.Context, app.User, string, string) error
}
