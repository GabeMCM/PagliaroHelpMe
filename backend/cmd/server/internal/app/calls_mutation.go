package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"
)

func (store *Store) AddMessage(ctx context.Context, callID, text, author string) (Message, error) {
	callID = strings.TrimSpace(callID)
	text = strings.TrimSpace(text)
	if author == "" {
		author = AuthorAdmin
	}
	if author != AuthorAdmin && author != AuthorSystem {
		return Message{}, errors.New("invalid author")
	}
	if err := ValidateCallID(callID); err != nil {
		return Message{}, err
	}
	if err := ValidateMessageText(text); err != nil {
		return Message{}, err
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Message{}, err
	}
	defer rollbackUnlessCommitted(tx)

	message, err := store.addMessageTx(ctx, tx, callID, text, author)
	if err != nil {
		return Message{}, err
	}
	if err := tx.Commit(); err != nil {
		return Message{}, err
	}

	go store.NotifyClient(callID, "new_message", message.ID)
	return message, nil
}

func (store *Store) addMessageTx(ctx context.Context, tx *sql.Tx, callID, text, author string) (Message, error) {
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM calls WHERE id = `+store.bind(1), callID).Scan(&exists); err != nil {
		return Message{}, err
	}
	if exists == 0 {
		return Message{}, ErrNotFound
	}

	message := Message{
		ID:        generateID("MSG"),
		CallID:    callID,
		Author:    author,
		Text:      text,
		Timestamp: nowISO(),
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO messages(id, call_id, author, text, timestamp) VALUES(`+
		store.bind(1)+`,`+store.bind(2)+`,`+store.bind(3)+`,`+store.bind(4)+`,`+store.bind(5)+`)`, message.ID, message.CallID, message.Author, message.Text, message.Timestamp)
	if err != nil {
		return Message{}, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE calls SET updated_at = `+store.bind(1)+` WHERE id = `+store.bind(2), message.Timestamp, callID)
	if err != nil {
		return Message{}, err
	}
	return message, nil
}

func (store *Store) AddMessageForUser(ctx context.Context, viewer User, callID, text string) (Message, error) {
	call, err := store.GetCall(ctx, callID)
	if err != nil {
		return Message{}, err
	}
	if ok, err := store.canAnswerCall(ctx, viewer, call); err != nil {
		return Message{}, err
	} else if !ok {
		return Message{}, ErrUnauthorized
	}
	text = strings.TrimSpace(text)
	if err := ValidateMessageText(text); err != nil {
		return Message{}, err
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Message{}, err
	}
	defer rollbackUnlessCommitted(tx)

	message, err := store.addMessageTx(ctx, tx, callID, text, AuthorAdmin)
	if err != nil {
		return Message{}, err
	}
	if err := store.RecordAuditEventTx(ctx, tx, viewer.ID, callID, AuditCallMessage, map[string]string{
		"message_id": message.ID,
	}); err != nil {
		return Message{}, err
	}
	if err := tx.Commit(); err != nil {
		return Message{}, err
	}
	go store.NotifyClient(callID, "new_message", message.ID)
	return message, nil
}

func (store *Store) UpdateStatus(ctx context.Context, id, status string) (Call, error) {
	id = strings.TrimSpace(id)
	status = strings.TrimSpace(status)
	if err := ValidateCallID(id); err != nil {
		return Call{}, err
	}
	if err := ValidateStatus(status); err != nil {
		return Call{}, err
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Call{}, err
	}
	defer rollbackUnlessCommitted(tx)

	call, err := store.updateStatusTx(ctx, tx, id, status)
	if err != nil {
		return Call{}, err
	}
	if err := tx.Commit(); err != nil {
		return Call{}, err
	}

	go store.NotifyClient(id, "status_change", status)
	return call, nil
}

func (store *Store) updateStatusTx(ctx context.Context, tx *sql.Tx, id, status string) (Call, error) {
	call, err := scanCall(tx.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id))
	if errors.Is(err, sql.ErrNoRows) {
		return Call{}, ErrNotFound
	}
	if err != nil {
		return Call{}, err
	}
	if !CanTransitionStatus(call.Status, status) {
		return Call{}, ErrInvalidTransition
	}

	updatedAt := nowISO()
	args := []any{status, updatedAt}
	query := `UPDATE calls SET status = ` + store.bind(1) + `, updated_at = ` + store.bind(2)
	if status == StatusClosed {
		resolvedAt := updatedAt
		resolutionMinutes := resolutionMinutes(call.CreatedAt, resolvedAt)
		args = append(args, resolvedAt, resolutionMinutes)
		query += `, resolved_at = ` + store.bind(len(args)-1) + `, resolution_minutes = ` + store.bind(len(args))
	}
	args = append(args, id)
	query += ` WHERE id = ` + store.bind(len(args))
	_, err = tx.ExecContext(ctx, query, args...)
	if err != nil {
		return Call{}, err
	}

	call.Status = status
	call.UpdatedAt = &updatedAt
	if status == StatusClosed {
		resolvedAt := updatedAt
		resolutionMinutes := resolutionMinutes(call.CreatedAt, resolvedAt)
		call.ResolvedAt = &resolvedAt
		call.ResolutionMinutes = &resolutionMinutes
	}
	return call, nil
}

func (store *Store) UpdateStatusForUser(ctx context.Context, viewer User, id, status string) (Call, error) {
	id = strings.TrimSpace(id)
	status = strings.TrimSpace(status)
	if err := ValidateCallID(id); err != nil {
		return Call{}, err
	}
	if err := ValidateStatus(status); err != nil {
		return Call{}, err
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Call{}, err
	}
	defer rollbackUnlessCommitted(tx)

	call, err := scanCall(tx.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id))
	if errors.Is(err, sql.ErrNoRows) {
		return Call{}, ErrNotFound
	}
	if err != nil {
		return Call{}, err
	}
	if !CanManageAll(viewer) {
		var isParticipant int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM call_participants WHERE call_id = `+store.bind(1)+` AND user_id = `+store.bind(2), id, viewer.ID).Scan(&isParticipant); err != nil {
			return Call{}, err
		}
		if isParticipant == 0 {
			return Call{}, ErrUnauthorized
		}
	}
	updated, err := store.updateStatusTx(ctx, tx, id, status)
	if err != nil {
		return Call{}, err
	}
	if err := store.RecordAuditEventTx(ctx, tx, viewer.ID, id, AuditCallStatusChange, map[string]string{
		"from": call.Status,
		"to":   status,
	}); err != nil {
		return Call{}, err
	}
	if err := tx.Commit(); err != nil {
		return Call{}, err
	}
	go store.NotifyClient(id, "status_change", status)
	return updated, nil
}

func (store *Store) UpdateInternalNoteForUser(ctx context.Context, viewer User, id, note string) (Call, error) {
	id = strings.TrimSpace(id)
	note = strings.TrimSpace(note)
	if err := ValidateCallID(id); err != nil {
		return Call{}, err
	}
	if err := ValidateInternalNote(note); err != nil {
		return Call{}, err
	}
	call, err := store.GetCall(ctx, id)
	if err != nil {
		return Call{}, err
	}
	if ok, err := store.canOperateCall(ctx, viewer, call); err != nil {
		return Call{}, err
	} else if !ok {
		return Call{}, ErrUnauthorized
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Call{}, err
	}
	defer rollbackUnlessCommitted(tx)

	updatedAt := nowISO()
	_, err = tx.ExecContext(ctx, `UPDATE calls SET internal_note = `+store.bind(1)+`, updated_at = `+store.bind(2)+` WHERE id = `+store.bind(3), note, updatedAt, id)
	if err != nil {
		return Call{}, err
	}
	updated, err := scanCall(tx.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id))
	if err != nil {
		return Call{}, err
	}
	if err := store.RecordAuditEventTx(ctx, tx, viewer.ID, id, AuditCallInternalNote, nil); err != nil {
		return Call{}, err
	}
	if err := tx.Commit(); err != nil {
		return Call{}, err
	}
	return updated, nil
}

func (store *Store) ReopenCallForUser(ctx context.Context, viewer User, id string) (Call, error) {
	if err := ValidateCallID(id); err != nil {
		return Call{}, err
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Call{}, err
	}
	defer rollbackUnlessCommitted(tx)

	call, err := scanCall(tx.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id))
	if errors.Is(err, sql.ErrNoRows) {
		return Call{}, ErrNotFound
	}
	if err != nil {
		return Call{}, err
	}
	if call.Status != StatusClosed {
		return Call{}, errors.New("only closed calls can be reopened")
	}
	if !CanManageAll(viewer) {
		var isParticipant int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM call_participants WHERE call_id = `+store.bind(1)+` AND user_id = `+store.bind(2), id, viewer.ID).Scan(&isParticipant); err != nil {
			return Call{}, err
		}
		if isParticipant == 0 {
			return Call{}, ErrUnauthorized
		}
	}

	updatedAt := nowISO()
	_, err = tx.ExecContext(ctx, `UPDATE calls SET status = `+store.bind(1)+`, resolved_at = NULL, resolution_minutes = NULL, updated_at = `+store.bind(2)+` WHERE id = `+store.bind(3), StatusInProgress, updatedAt, id)
	if err != nil {
		return Call{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO messages(id, call_id, author, text, timestamp) VALUES(`+
		store.bind(1)+`,`+store.bind(2)+`,`+store.bind(3)+`,`+store.bind(4)+`,`+store.bind(5)+`)`,
		generateID("MSG"), id, AuthorSystem, "Chamado reaberto.", updatedAt)
	if err != nil {
		return Call{}, err
	}
	updated, err := scanCall(tx.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id))
	if err != nil {
		return Call{}, err
	}
	if err := store.RecordAuditEventTx(ctx, tx, viewer.ID, id, AuditCallReopen, nil); err != nil {
		return Call{}, err
	}
	if err := tx.Commit(); err != nil {
		return Call{}, err
	}
	go store.NotifyClient(id, "status_change", StatusInProgress)
	return updated, nil
}

func (store *Store) AssignCall(ctx context.Context, viewer User, id string) (Call, error) {
	if err := ValidateCallID(id); err != nil {
		return Call{}, err
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Call{}, err
	}
	defer rollbackUnlessCommitted(tx)

	updatedAt := nowISO()
	result, err := tx.ExecContext(ctx, `UPDATE calls SET assigned_user_id = `+store.bind(1)+`, status = `+store.bind(2)+`, updated_at = `+store.bind(3)+` WHERE id = `+store.bind(4)+` AND status <> `+store.bind(5)+` AND assigned_user_id IS NULL`, viewer.ID, StatusInProgress, updatedAt, id, StatusClosed)
	if err != nil {
		return Call{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Call{}, err
	}

	if affected == 0 {
		call, getErr := scanCall(tx.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id))
		if errors.Is(getErr, sql.ErrNoRows) {
			return Call{}, ErrNotFound
		}
		if getErr != nil {
			return Call{}, getErr
		}
		if call.Status == StatusClosed {
			return Call{}, errors.New("closed calls cannot be assigned")
		}
		if call.AssignedUserID != nil && *call.AssignedUserID == viewer.ID {
			if err := store.insertCallParticipant(ctx, tx, id, viewer.ID, updatedAt); err != nil {
				return Call{}, err
			}
		} else if call.HelpRequestedAt != nil || CanManageAll(viewer) {
			if err := store.insertCallParticipant(ctx, tx, id, viewer.ID, updatedAt); err != nil {
				return Call{}, err
			}
			_, err = tx.ExecContext(ctx, `UPDATE calls SET help_requested_at = NULL, help_requested_by_user_id = NULL, help_request_reason = '', updated_at = `+store.bind(1)+` WHERE id = `+store.bind(2), updatedAt, id)
			if err != nil {
				return Call{}, err
			}
		} else {
			return Call{}, errors.New("call is already assigned")
		}
	} else {
		if err := store.insertCallParticipant(ctx, tx, id, viewer.ID, updatedAt); err != nil {
			return Call{}, err
		}
	}

	call, err := scanCall(tx.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id))
	if err != nil {
		return Call{}, err
	}
	if err := store.RecordAuditEventTx(ctx, tx, viewer.ID, id, AuditCallAssign, map[string]string{
		"assigned_user_id": viewer.ID,
	}); err != nil {
		return Call{}, err
	}
	if err := tx.Commit(); err != nil {
		return Call{}, err
	}
	return call, nil
}

func (store *Store) RequestHelpForUser(ctx context.Context, viewer User, id, reason string) (Call, error) {
	id = strings.TrimSpace(id)
	reason = strings.TrimSpace(reason)
	if err := ValidateCallID(id); err != nil {
		return Call{}, err
	}
	if utf8.RuneCountInString(reason) > 1000 {
		return Call{}, errors.New("help request reason must have at most 1000 characters")
	}

	call, err := store.GetCall(ctx, id)
	if err != nil {
		return Call{}, err
	}
	if call.Status == StatusClosed {
		return Call{}, errors.New("closed calls cannot request help")
	}
	if ok, err := store.isParticipant(ctx, id, viewer.ID); err != nil {
		return Call{}, err
	} else if !ok {
		return Call{}, ErrUnauthorized
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Call{}, err
	}
	defer rollbackUnlessCommitted(tx)

	updatedAt := nowISO()
	_, err = tx.ExecContext(ctx, `UPDATE calls SET help_requested_at = `+store.bind(1)+`, help_requested_by_user_id = `+store.bind(2)+`, help_request_reason = `+store.bind(3)+`, updated_at = `+store.bind(4)+` WHERE id = `+store.bind(5), updatedAt, viewer.ID, reason, updatedAt, id)
	if err != nil {
		return Call{}, err
	}
	if err := store.RecordAuditEventTx(ctx, tx, viewer.ID, id, AuditCallHelpRequest, map[string]string{
		"reason": reason,
	}); err != nil {
		return Call{}, err
	}
	updated, err := scanCall(tx.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id))
	if err != nil {
		return Call{}, err
	}
	if err := tx.Commit(); err != nil {
		return Call{}, err
	}
	return updated, nil
}

func (store *Store) DeleteCallForDev(ctx context.Context, viewer User, id string) error {
	if viewer.Role != RoleDev {
		return ErrUnauthorized
	}
	if err := ValidateCallID(id); err != nil {
		return err
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackUnlessCommitted(tx)
	for _, table := range []string{"messages", "audit_events", "call_participants"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE call_id = `+store.bind(1), id); err != nil {
			return err
		}
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM calls WHERE id = `+store.bind(1), id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

func (store *Store) insertCallParticipant(ctx context.Context, tx *sql.Tx, callID, userID, createdAt string) error {
	if store.dialect == dialectPostgres {
		_, err := tx.ExecContext(ctx, `INSERT INTO call_participants(call_id, user_id, created_at) VALUES(`+store.bind(1)+`,`+store.bind(2)+`,`+store.bind(3)+`) ON CONFLICT DO NOTHING`, callID, userID, createdAt)
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO call_participants(call_id, user_id, created_at) VALUES(`+store.bind(1)+`,`+store.bind(2)+`,`+store.bind(3)+`)`, callID, userID, createdAt)
	return err
}

func (store *Store) isParticipant(ctx context.Context, callID, userID string) (bool, error) {
	var exists int
	err := store.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM call_participants WHERE call_id = `+store.bind(1)+` AND user_id = `+store.bind(2), callID, userID).Scan(&exists)
	return exists > 0, err
}

func (store *Store) canViewCall(ctx context.Context, viewer User, call Call) (bool, error) {
	if CanManageAll(viewer) {
		return true, nil
	}
	if call.Status == StatusOpen && call.AssignedUserID == nil {
		return true, nil
	}
	if call.HelpRequestedAt != nil && call.Status != StatusClosed {
		return true, nil
	}
	return store.isParticipant(ctx, call.ID, viewer.ID)
}

func (store *Store) canOperateCall(ctx context.Context, viewer User, call Call) (bool, error) {
	if CanManageAll(viewer) {
		return true, nil
	}
	return store.isParticipant(ctx, call.ID, viewer.ID)
}

func (store *Store) canAnswerCall(ctx context.Context, viewer User, call Call) (bool, error) {
	if call.Status == StatusClosed {
		return false, nil
	}
	return store.isParticipant(ctx, call.ID, viewer.ID)
}
