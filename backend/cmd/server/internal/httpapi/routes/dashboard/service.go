package dashboard

import (
	"context"

	"example.com/pagliaro/cmd/server/internal/app"
)

type service struct{ repository repository }

func (service service) dashboard(ctx context.Context, user app.User) (app.Dashboard, error) {
	return service.repository.Dashboard(ctx, user)
}
