package admincalls

import (
	"context"

	"example.com/pagliaro/cmd/server/internal/app"
)

type repository interface {
	ListCallsForUser(context.Context, app.User, app.ListCallsFilter) ([]app.Call, error)
	BuildCallsCSVForUser(context.Context, app.User, app.ListCallsFilter) (string, []byte, error)
	GetCallDetailForUser(context.Context, app.User, string) (app.CallDetail, error)
	UpdateStatusForUser(context.Context, app.User, string, string) (app.Call, error)
	AddMessageForUser(context.Context, app.User, string, string) (app.Message, error)
	AssignCall(context.Context, app.User, string) (app.Call, error)
	RequestHelpForUser(context.Context, app.User, string, string) (app.Call, error)
	UpdateInternalNoteForUser(context.Context, app.User, string, string) (app.Call, error)
	ReopenCallForUser(context.Context, app.User, string) (app.Call, error)
	VerifyUserPassword(context.Context, string, string) error
	DeleteCallForDev(context.Context, app.User, string) error
}
