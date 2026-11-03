package publiccalls

import (
	"context"
	"example.com/pagliaro/cmd/server/internal/app"
)

type repository interface {
	CreateCall(context.Context, app.CreateCallInput) (app.Call, error)
	GetPublicCallDetail(context.Context, string) (app.CallDetail, error)
}
