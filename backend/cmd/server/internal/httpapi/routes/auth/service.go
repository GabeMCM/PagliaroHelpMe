package auth

import (
	"context"

	"example.com/pagliaro/cmd/server/internal/app"
)

type service struct{ repository repository }

func (service service) login(ctx context.Context, input app.LoginInput) (app.Session, error) {
	return service.repository.Login(ctx, input)
}

func (service service) logout(ctx context.Context, token string) error {
	return service.repository.Logout(ctx, token)
}

func (service service) recordFailure(ctx context.Context, userID, email, reason string) {
	_ = service.repository.RecordFailedLogin(ctx, userID, email, reason)
}
