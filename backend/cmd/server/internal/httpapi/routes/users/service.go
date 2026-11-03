package users

import (
	"context"

	"example.com/pagliaro/cmd/server/internal/app"
)

type service struct{ repository repository }

func (s service) list(ctx context.Context, actor app.User, filter app.ListUsersFilter) (app.UserList, error) {
	return s.repository.ListUsersPage(ctx, actor, filter)
}
func (s service) create(ctx context.Context, actor app.User, input app.CreateUserInput) (app.User, error) {
	return s.repository.CreateUser(ctx, actor, input)
}
func (s service) update(ctx context.Context, actor app.User, id string, input app.UpdateUserInput) (app.User, error) {
	return s.repository.UpdateUser(ctx, actor, id, input)
}
func (s service) delete(ctx context.Context, actor app.User, id, password string) error {
	return s.repository.DeleteUser(ctx, actor, id, password)
}
func (s service) resetPassword(ctx context.Context, actor app.User, id string, input app.ResetPasswordInput) error {
	return s.repository.ResetUserPassword(ctx, actor, id, input)
}
func (s service) resetMFA(ctx context.Context, actor app.User, id, password string) error {
	return s.repository.ResetUserMFA(ctx, actor, id, password)
}
