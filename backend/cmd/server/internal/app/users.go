package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func userColumns(prefix string) string {
	if prefix != "" {
		prefix += "."
	}
	columns := []string{
		"id", "name", "email", "role", "active", "must_change_password", "mfa_enabled",
		"created_by_user_id", "disabled_by_user_id", "disabled_reason", "created_at", "updated_at",
		"last_login_at", "disabled_at",
	}
	for index := range columns {
		columns[index] = prefix + columns[index]
	}
	return strings.Join(columns, ",")
}

func scanUser(scanner rowScanner) (User, error) {
	var user User
	var createdBy, disabledBy, updatedAt, lastLoginAt, disabledAt sql.NullString
	err := scanner.Scan(
		&user.ID, &user.Name, &user.Email, &user.Role, &user.Active, &user.MustChangePassword,
		&user.MFAEnabled, &createdBy, &disabledBy, &user.DisabledReason, &user.CreatedAt,
		&updatedAt, &lastLoginAt, &disabledAt,
	)
	if err != nil {
		return User{}, err
	}
	user.CreatedByUserID = stringPointer(createdBy)
	user.DisabledByUserID = stringPointer(disabledBy)
	user.UpdatedAt = stringPointer(updatedAt)
	user.LastLoginAt = stringPointer(lastLoginAt)
	user.DisabledAt = stringPointer(disabledAt)
	return user, nil
}

func stringPointer(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func (store *Store) userByID(ctx context.Context, id string, includeDeleted bool) (User, error) {
	query := `SELECT ` + userColumns("") + ` FROM users WHERE id = ` + store.bind(1)
	if !includeDeleted {
		query += ` AND deleted_at IS NULL`
	}
	user, err := scanUser(store.db.QueryRowContext(ctx, query, strings.TrimSpace(id)))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return user, err
}

func (store *Store) ListUsersPage(ctx context.Context, actor User, filter ListUsersFilter) (UserList, error) {
	if !CanManageAll(actor) {
		return UserList{}, ErrUnauthorized
	}
	filter.Query = strings.TrimSpace(filter.Query)
	if filter.Limit <= 0 {
		filter.Limit = 100
	}
	if filter.Limit > 200 {
		filter.Limit = 200
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	where := ` WHERE deleted_at IS NULL`
	args := []any{}
	if filter.Query != "" {
		term := "%" + strings.ToLower(filter.Query) + "%"
		args = append(args, term)
		namePlaceholder := store.bind(len(args))
		args = append(args, term)
		emailPlaceholder := store.bind(len(args))
		where += ` AND (LOWER(name) LIKE ` + namePlaceholder + ` OR LOWER(email) LIKE ` + emailPlaceholder + `)`
	}
	var total int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM users`+where, args...).Scan(&total); err != nil {
		return UserList{}, err
	}
	args = append(args, filter.Limit, filter.Offset)
	query := `SELECT ` + userColumns("") + ` FROM users` + where + ` ORDER BY active DESC, name ASC, email ASC LIMIT ` +
		store.bind(len(args)-1) + ` OFFSET ` + store.bind(len(args))
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return UserList{}, err
	}
	defer rows.Close()

	users := make([]User, 0, filter.Limit)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return UserList{}, err
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return UserList{}, err
	}
	return UserList{Users: users, Total: total, HasMore: filter.Offset+len(users) < total}, nil
}

func (store *Store) UpdateUser(ctx context.Context, actor User, id string, input UpdateUserInput) (User, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.Role = strings.TrimSpace(input.Role)
	input.DisabledReason = strings.TrimSpace(input.DisabledReason)
	if err := ValidateUpdateUser(input); err != nil {
		return User{}, err
	}
	target, err := store.userByID(ctx, id, false)
	if err != nil {
		return User{}, err
	}
	if !CanEditUser(actor, target) || !CanCreateUserRole(actor, input.Role) {
		return User{}, ErrUnauthorized
	}
	active := target.Active
	if input.Active != nil {
		active = *input.Active
	}
	roleChanged := input.Role != target.Role
	activeChanged := active != target.Active
	if actor.ID == target.ID && (roleChanged || !active) {
		return User{}, errors.New("cannot demote or disable your own user")
	}
	if target.Role == RoleDev && (input.Role != RoleDev || !active) {
		if err := store.ensureAnotherActiveDev(ctx, target.ID); err != nil {
			return User{}, err
		}
	}
	sensitive := roleChanged || (activeChanged && !active) || (actor.ID == target.ID && input.Email != target.Email)
	if sensitive {
		if err := store.VerifyUserPassword(ctx, actor.ID, input.CurrentPassword); err != nil {
			return User{}, err
		}
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer rollbackUnlessCommitted(tx)
	now := nowISO()
	disabledAt := nullString("")
	disabledBy := nullString("")
	reason := ""
	if !active {
		disabledAt = nullString(now)
		disabledBy = nullString(actor.ID)
		reason = input.DisabledReason
	}
	_, err = tx.ExecContext(ctx, `UPDATE users SET name = `+store.bind(1)+`, email = `+store.bind(2)+`, role = `+store.bind(3)+`, active = `+store.bind(4)+`, updated_at = `+store.bind(5)+`, disabled_at = `+store.bind(6)+`, disabled_by_user_id = `+store.bind(7)+`, disabled_reason = `+store.bind(8)+` WHERE id = `+store.bind(9)+` AND deleted_at IS NULL`,
		input.Name, input.Email, input.Role, active, now, disabledAt, disabledBy, reason, target.ID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return User{}, errors.New("email already exists")
		}
		return User{}, err
	}
	if roleChanged || !active {
		if err := revokeSessionsTx(ctx, store, tx, target.ID, ""); err != nil {
			return User{}, err
		}
	}
	action := AuditUserUpdate
	if activeChanged && active {
		action = AuditUserEnable
	} else if activeChanged {
		action = AuditUserDisable
	}
	if err := store.RecordAuditEventTx(ctx, tx, actor.ID, "", action, map[string]string{
		"target_user_id": target.ID,
		"old_role":       target.Role,
		"new_role":       input.Role,
	}); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return store.userByID(ctx, target.ID, false)
}

func (store *Store) DeleteUser(ctx context.Context, actor User, id, currentPassword string) error {
	if !CanDeleteUser(actor) || actor.ID == strings.TrimSpace(id) {
		return ErrUnauthorized
	}
	target, err := store.userByID(ctx, id, false)
	if err != nil {
		return err
	}
	if err := store.VerifyUserPassword(ctx, actor.ID, currentPassword); err != nil {
		return err
	}
	if target.Role == RoleDev {
		if err := store.ensureAnotherActiveDev(ctx, target.ID); err != nil {
			return err
		}
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackUnlessCommitted(tx)
	now := nowISO()
	archivedEmail := "deleted-" + strings.ToLower(target.ID) + "@pagliaro.invalid"
	result, err := tx.ExecContext(ctx, `UPDATE users SET email = `+store.bind(1)+`, active = `+store.bind(2)+`, deleted_at = `+store.bind(3)+`, disabled_at = `+store.bind(4)+`, disabled_by_user_id = `+store.bind(5)+`, disabled_reason = `+store.bind(6)+`, updated_at = `+store.bind(7)+` WHERE id = `+store.bind(8)+` AND deleted_at IS NULL`,
		archivedEmail, false, now, now, actor.ID, "Acesso excluido", now, target.ID)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	if err := revokeSessionsTx(ctx, store, tx, target.ID, ""); err != nil {
		return err
	}
	if err := store.RecordAuditEventTx(ctx, tx, actor.ID, "", AuditUserDelete, map[string]string{
		"target_user_id": target.ID,
		"email":          target.Email,
		"role":           target.Role,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (store *Store) ResetUserPassword(ctx context.Context, actor User, id string, input ResetPasswordInput) error {
	target, err := store.userByID(ctx, id, false)
	if err != nil {
		return err
	}
	if actor.ID == target.ID || !CanEditUser(actor, target) {
		return ErrUnauthorized
	}
	if err := store.VerifyUserPassword(ctx, actor.ID, input.CurrentPassword); err != nil {
		return err
	}
	if err := ValidatePassword(input.NewPassword); err != nil {
		return err
	}
	hash, err := hashPassword(input.NewPassword)
	if err != nil {
		return err
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackUnlessCommitted(tx)
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = `+store.bind(1)+`, must_change_password = `+store.bind(2)+`, updated_at = `+store.bind(3)+` WHERE id = `+store.bind(4), hash, true, nowISO(), target.ID); err != nil {
		return err
	}
	if err := revokeSessionsTx(ctx, store, tx, target.ID, ""); err != nil {
		return err
	}
	if err := store.RecordAuditEventTx(ctx, tx, actor.ID, "", AuditUserPasswordReset, map[string]string{"target_user_id": target.ID}); err != nil {
		return err
	}
	return tx.Commit()
}

func (store *Store) ResetUserMFA(ctx context.Context, actor User, id, currentPassword string) error {
	target, err := store.userByID(ctx, id, false)
	if err != nil {
		return err
	}
	if actor.ID == target.ID || !CanEditUser(actor, target) {
		return ErrUnauthorized
	}
	if err := store.VerifyUserPassword(ctx, actor.ID, currentPassword); err != nil {
		return err
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackUnlessCommitted(tx)
	if _, err := tx.ExecContext(ctx, `UPDATE users SET mfa_enabled = `+store.bind(1)+`, totp_secret = NULL, updated_at = `+store.bind(2)+` WHERE id = `+store.bind(3), false, nowISO(), target.ID); err != nil {
		return err
	}
	if err := revokeSessionsTx(ctx, store, tx, target.ID, ""); err != nil {
		return err
	}
	if err := store.RecordAuditEventTx(ctx, tx, actor.ID, "", AuditUserMFAReset, map[string]string{"target_user_id": target.ID}); err != nil {
		return err
	}
	return tx.Commit()
}

func (store *Store) ChangeOwnPassword(ctx context.Context, actor User, currentToken string, input ChangePasswordInput) (User, error) {
	if err := store.VerifyUserPassword(ctx, actor.ID, input.CurrentPassword); err != nil {
		return User{}, err
	}
	if err := ValidatePassword(input.NewPassword); err != nil {
		return User{}, err
	}
	hash, err := hashPassword(input.NewPassword)
	if err != nil {
		return User{}, err
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer rollbackUnlessCommitted(tx)
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = `+store.bind(1)+`, must_change_password = `+store.bind(2)+`, updated_at = `+store.bind(3)+` WHERE id = `+store.bind(4), hash, false, nowISO(), actor.ID); err != nil {
		return User{}, err
	}
	if err := revokeSessionsTx(ctx, store, tx, actor.ID, hashToken(currentToken)); err != nil {
		return User{}, err
	}
	if err := store.RecordAuditEventTx(ctx, tx, actor.ID, "", AuditUserPasswordChange, nil); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return store.userByID(ctx, actor.ID, false)
}

func (store *Store) VerifyUserPassword(ctx context.Context, userID, password string) error {
	if password == "" {
		return errors.New("current password is required")
	}
	var hash string
	if err := store.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = `+store.bind(1)+` AND active = `+store.bind(2)+` AND deleted_at IS NULL`, userID, true).Scan(&hash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnauthorized
		}
		return err
	}
	if !checkPassword(hash, password) {
		return errors.New("current password is invalid")
	}
	return nil
}

func (store *Store) ListUserSessions(ctx context.Context, actor User, currentToken string) ([]UserSession, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT token_hash, expires_at, created_at FROM sessions WHERE user_id = `+store.bind(1)+` AND expires_at > `+store.bind(2)+` AND revoked_at IS NULL ORDER BY created_at DESC`, actor.ID, nowISO())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	currentHash := hashToken(currentToken)
	sessions := []UserSession{}
	for rows.Next() {
		var session UserSession
		if err := rows.Scan(&session.ID, &session.ExpiresAt, &session.CreatedAt); err != nil {
			return nil, err
		}
		session.Current = session.ID == currentHash
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

func (store *Store) RevokeUserSession(ctx context.Context, actor User, sessionID string) error {
	result, err := store.db.ExecContext(ctx, `UPDATE sessions SET revoked_at = `+store.bind(1)+` WHERE token_hash = `+store.bind(2)+` AND user_id = `+store.bind(3)+` AND revoked_at IS NULL`, nowISO(), strings.TrimSpace(sessionID), actor.ID)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return store.RecordAuditEvent(ctx, actor.ID, "", AuditUserSessionRevoke, map[string]string{"session_id": sessionID[:min(12, len(sessionID))]})
}

func revokeSessionsTx(ctx context.Context, store *Store, tx *sql.Tx, userID, exceptTokenHash string) error {
	query := `UPDATE sessions SET revoked_at = ` + store.bind(1) + ` WHERE user_id = ` + store.bind(2) + ` AND revoked_at IS NULL`
	args := []any{nowISO(), userID}
	if exceptTokenHash != "" {
		args = append(args, exceptTokenHash)
		query += ` AND token_hash <> ` + store.bind(3)
	}
	_, err := tx.ExecContext(ctx, query, args...)
	return err
}

func (store *Store) ensureAnotherActiveDev(ctx context.Context, excludingUserID string) error {
	var count int
	err := store.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM users WHERE role = `+store.bind(1)+` AND active = `+store.bind(2)+` AND deleted_at IS NULL AND id <> `+store.bind(3), RoleDev, true, excludingUserID).Scan(&count)
	if err != nil {
		return err
	}
	if count == 0 {
		return errors.New("last active developer cannot be disabled or demoted")
	}
	return nil
}

func (store *Store) RecordFailedLogin(ctx context.Context, actorUserID, email, reason string) error {
	return store.RecordAuditEvent(ctx, actorUserID, "", AuditUserLoginFailed, map[string]string{
		"email":  strings.ToLower(strings.TrimSpace(email)),
		"reason": reason,
	})
}
