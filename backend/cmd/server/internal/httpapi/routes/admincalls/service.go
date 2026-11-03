package admincalls

import (
	"context"

	"example.com/pagliaro/cmd/server/internal/app"
)

type service struct{ repository repository }

func (s service) list(ctx context.Context, user app.User, filter app.ListCallsFilter) ([]app.Call, error) {
	return s.repository.ListCallsForUser(ctx, user, filter)
}
func (s service) export(ctx context.Context, user app.User, filter app.ListCallsFilter) (string, []byte, error) {
	return s.repository.BuildCallsCSVForUser(ctx, user, filter)
}
func (s service) detail(ctx context.Context, user app.User, id string) (app.CallDetail, error) {
	return s.repository.GetCallDetailForUser(ctx, user, id)
}
func (s service) status(ctx context.Context, user app.User, id, status string) (app.Call, error) {
	return s.repository.UpdateStatusForUser(ctx, user, id, status)
}
func (s service) message(ctx context.Context, user app.User, id, text string) (app.Message, error) {
	return s.repository.AddMessageForUser(ctx, user, id, text)
}
func (s service) assign(ctx context.Context, user app.User, id string) (app.Call, error) {
	return s.repository.AssignCall(ctx, user, id)
}
func (s service) requestHelp(ctx context.Context, user app.User, id, reason string) (app.Call, error) {
	return s.repository.RequestHelpForUser(ctx, user, id, reason)
}
func (s service) internalNote(ctx context.Context, user app.User, id, note string) (app.Call, error) {
	return s.repository.UpdateInternalNoteForUser(ctx, user, id, note)
}
func (s service) reopen(ctx context.Context, user app.User, id string) (app.Call, error) {
	return s.repository.ReopenCallForUser(ctx, user, id)
}

func (s service) delete(ctx context.Context, user app.User, id, password string) error {
	if user.Role != app.RoleDev {
		return app.ErrUnauthorized
	}
	if err := s.repository.VerifyUserPassword(ctx, user.ID, password); err != nil {
		return err
	}
	return s.repository.DeleteCallForDev(ctx, user, id)
}
