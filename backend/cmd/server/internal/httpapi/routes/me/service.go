package me

import (
	"context"

	"example.com/pagliaro/cmd/server/internal/app"
)

type service struct{ repository repository }

func (service service) changePassword(ctx context.Context, user app.User, token string, input app.ChangePasswordInput) (app.User, error) {
	return service.repository.ChangeOwnPassword(ctx, user, token, input)
}

func (service service) sessions(ctx context.Context, user app.User, token string) ([]app.UserSession, error) {
	return service.repository.ListUserSessions(ctx, user, token)
}

func (service service) revokeSession(ctx context.Context, user app.User, id string) error {
	return service.repository.RevokeUserSession(ctx, user, id)
}

func (service service) beginMFA(ctx context.Context, user app.User) (app.MFASetup, error) {
	return service.repository.BeginMFASetup(ctx, user)
}

func (service service) confirmMFA(ctx context.Context, user app.User, input app.MFAConfirmInput) (app.User, error) {
	return service.repository.ConfirmMFASetup(ctx, user, input.Code)
}
