package publiccalls

import (
	"context"

	"example.com/pagliaro/cmd/server/internal/app"
)

type service struct {
	repository repository
}

func (service service) create(ctx context.Context, input app.CreateCallInput) (app.Call, error) {
	return service.repository.CreateCall(ctx, input)
}

func (service service) detail(ctx context.Context, id string) (app.CallDetail, error) {
	return service.repository.GetPublicCallDetail(ctx, id)
}
