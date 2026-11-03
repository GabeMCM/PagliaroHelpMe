package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"crypto/pbkdf2"
)

const (
	passwordIterations = 210_000
	passwordKeyLength  = 32
	sessionDuration    = 12 * time.Hour
)

var ErrUnauthorized = errors.New("unauthorized")
var ErrMFARequired = errors.New("mfa required")
var ErrSecuritySetupRequired = errors.New("security setup required")

func (store *Store) BootstrapDevUser(ctx context.Context, name, email, password string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return nil
	}

	var count int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	if strings.TrimSpace(name) == "" {
		name = "Dev"
	}
	created, err := store.createUser(ctx, CreateUserInput{
		Name:     name,
		Email:    email,
		Password: password,
		Role:     RoleDev,
	})
	if err != nil {
		return err
	}
	_, err = store.db.ExecContext(ctx, `UPDATE users SET must_change_password = `+store.bind(1)+` WHERE id = `+store.bind(2), false, created.ID)
	return err
}

func (store *Store) CreateUser(ctx context.Context, actor User, input CreateUserInput) (User, error) {
	input.Role = strings.TrimSpace(input.Role)
	if !CanCreateUser(actor) || !CanCreateUserRole(actor, input.Role) {
		return User{}, ErrUnauthorized
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer rollbackUnlessCommitted(tx)

	created, err := store.createUserWithExecer(ctx, tx, input, actor.ID)
	if err != nil {
		return User{}, err
	}
	if err := store.RecordAuditEventTx(ctx, tx, actor.ID, "", AuditUserCreate, map[string]string{
		"created_user_id": created.ID,
		"email":           created.Email,
		"role":            created.Role,
	}); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return created, nil
}

func (store *Store) createUser(ctx context.Context, input CreateUserInput) (User, error) {
	return store.createUserWithExecer(ctx, store.db, input, "")
}

func (store *Store) createUserWithExecer(ctx context.Context, execer sqlExecer, input CreateUserInput, createdByUserID string) (User, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.Role = strings.TrimSpace(input.Role)
	if err := ValidateCreateUser(input); err != nil {
		return User{}, err
	}

	hash, err := hashPassword(input.Password)
	if err != nil {
		return User{}, err
	}

	user := User{
		ID:                 generateID("USR"),
		Name:               input.Name,
		Email:              input.Email,
		Role:               input.Role,
		Active:             true,
		MustChangePassword: true,
		CreatedAt:          nowISO(),
	}
	if createdByUserID != "" {
		user.CreatedByUserID = &createdByUserID
	}

	_, err = execer.ExecContext(ctx, `INSERT INTO users(id, name, email, role, password_hash, active, must_change_password, mfa_enabled, created_by_user_id, created_at) VALUES(`+
		store.bind(1)+`,`+store.bind(2)+`,`+store.bind(3)+`,`+store.bind(4)+`,`+store.bind(5)+`,`+store.bind(6)+`,`+store.bind(7)+`,`+store.bind(8)+`,`+store.bind(9)+`,`+store.bind(10)+`)`,
		user.ID, user.Name, user.Email, user.Role, hash, true, true, false, nullString(createdByUserID), user.CreatedAt)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return User{}, errors.New("email already exists")
		}
		return User{}, err
	}
	return user, nil
}

func (store *Store) Login(ctx context.Context, input LoginInput) (Session, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	userID, err := store.authenticateLogin(ctx, email, input.Password, input.TOTPCode)
	if err != nil {
		return Session{}, err
	}

	user, err := store.userByID(ctx, userID, false)
	if err != nil {
		return Session{}, err
	}
	return store.createLoginSession(ctx, user)
}

func (store *Store) authenticateLogin(ctx context.Context, email, password, totpCode string) (string, error) {
	if email == "" || password == "" {
		_ = store.RecordFailedLogin(ctx, "", email, "missing_credentials")
		return "", ErrUnauthorized
	}

	var userID string
	var hash string
	var totpSecret sql.NullString
	var mfaEnabled bool
	row := store.db.QueryRowContext(ctx, `SELECT id,password_hash,mfa_enabled,totp_secret FROM users WHERE email = `+store.bind(1)+` AND active = `+store.bind(2)+` AND deleted_at IS NULL`, email, true)
	err := row.Scan(&userID, &hash, &mfaEnabled, &totpSecret)
	if errors.Is(err, sql.ErrNoRows) {
		_ = store.RecordFailedLogin(ctx, "", email, "invalid_credentials")
		return "", ErrUnauthorized
	}
	if err != nil {
		return "", err
	}
	if !checkPassword(hash, password) {
		_ = store.RecordFailedLogin(ctx, userID, email, "invalid_credentials")
		return "", ErrUnauthorized
	}
	if mfaEnabled {
		if strings.TrimSpace(totpCode) == "" {
			return "", ErrMFARequired
		}
		if !verifyTOTP(totpSecret.String, totpCode, time.Now().UTC()) {
			_ = store.RecordFailedLogin(ctx, userID, email, "invalid_mfa")
			return "", ErrUnauthorized
		}
	}
	return userID, nil
}

func (store *Store) createLoginSession(ctx context.Context, user User) (Session, error) {
	token, err := randomToken(32)
	if err != nil {
		return Session{}, err
	}
	tokenHash := hashToken(token)
	expiresAt := time.Now().UTC().Add(sessionDuration).Format(time.RFC3339)
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Session{}, err
	}
	defer rollbackUnlessCommitted(tx)

	createdAt := nowISO()
	_, err = tx.ExecContext(ctx, `INSERT INTO sessions(token_hash, user_id, expires_at, created_at) VALUES(`+
		store.bind(1)+`,`+store.bind(2)+`,`+store.bind(3)+`,`+store.bind(4)+`)`,
		tokenHash, user.ID, expiresAt, createdAt)
	if err != nil {
		return Session{}, err
	}
	if err := store.RecordAuditEventTx(ctx, tx, user.ID, "", AuditUserLogin, nil); err != nil {
		return Session{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET last_login_at = `+store.bind(1)+` WHERE id = `+store.bind(2), createdAt, user.ID); err != nil {
		return Session{}, err
	}
	if err := tx.Commit(); err != nil {
		return Session{}, err
	}
	user.LastLoginAt = &createdAt
	return Session{Token: token, ExpiresAt: expiresAt, User: user}, nil
}

func (store *Store) UserBySession(ctx context.Context, token string) (User, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return User{}, ErrUnauthorized
	}
	now := nowISO()
	tokenHash := hashToken(token)
	row := store.db.QueryRowContext(ctx, `
SELECT `+userColumns("users")+`
FROM sessions
JOIN users ON users.id = sessions.user_id
WHERE sessions.token_hash = `+store.bind(1)+` AND sessions.expires_at > `+store.bind(2)+` AND sessions.revoked_at IS NULL
  AND users.active = `+store.bind(3)+` AND users.deleted_at IS NULL`,
		tokenHash, now, true)

	user, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUnauthorized
	}
	return user, err
}

func (store *Store) Logout(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return ErrUnauthorized
	}
	_, err := store.db.ExecContext(ctx, `UPDATE sessions SET revoked_at = `+store.bind(1)+` WHERE token_hash = `+store.bind(2), nowISO(), hashToken(token))
	return err
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func HashSessionToken(token string) string {
	return hashToken(token)
}

func tokenMatchesHash(expectedHash, token string) bool {
	actualHash := hashToken(strings.TrimSpace(token))
	return subtle.ConstantTimeCompare([]byte(expectedHash), []byte(actualHash)) == 1
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, passwordKeyLength)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(
		"pbkdf2_sha256$%d$%s$%s",
		passwordIterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

func checkPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return false
	}
	actual, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(expected))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func randomToken(size int) (string, error) {
	token := make([]byte, size)
	if _, err := io.ReadFull(rand.Reader, token); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(token), nil
}
