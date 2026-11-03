package dashboard

import (
	"context"
	"example.com/pagliaro/cmd/server/internal/app"
)

type repository interface {
	Dashboard(context.Context, app.User) (app.Dashboard, error)
}
