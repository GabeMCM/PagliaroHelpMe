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

func (store *Store) BootstrapDevUser(ctx context.Context, name, email, password string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	password = strings.TrimSpace(password)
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
	_, err := store.createUser(ctx, CreateUserInput{
		Name:     name,
		Email:    email,
		Password: password,
		Role:     RoleDev,
	})
	return err
}

func (store *Store) CreateUser(ctx context.Context, actor User, input CreateUserInput) (User, error) {
	if !CanCreateUser(actor) {
		return User{}, ErrUnauthorized
	}
	created, err := store.createUser(ctx, input)
	if err != nil {
		return User{}, err
	}
	if err := store.RecordAuditEvent(ctx, actor.ID, "", AuditUserCreate, map[string]string{
		"created_user_id": created.ID,
		"email":           created.Email,
		"role":            created.Role,
	}); err != nil {
		return User{}, err
	}
	return created, nil
}

func (store *Store) createUser(ctx context.Context, input CreateUserInput) (User, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.Password = strings.TrimSpace(input.Password)
	input.Role = strings.TrimSpace(input.Role)
	if err := ValidateCreateUser(input); err != nil {
		return User{}, err
	}

	hash, err := hashPassword(input.Password)
	if err != nil {
		return User{}, err
	}

	user := User{
		ID:        generateID("USR"),
		Name:      input.Name,
		Email:     input.Email,
		Role:      input.Role,
		CreatedAt: nowISO(),
	}

	_, err = store.db.ExecContext(ctx, `INSERT INTO users(id, name, email, role, password_hash, created_at) VALUES(`+
		store.bind(1)+`,`+store.bind(2)+`,`+store.bind(3)+`,`+store.bind(4)+`,`+store.bind(5)+`,`+store.bind(6)+`)`,
		user.ID, user.Name, user.Email, user.Role, hash, user.CreatedAt)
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
	password := strings.TrimSpace(input.Password)
	if email == "" || password == "" {
		return Session{}, ErrUnauthorized
	}

	var user User
	var hash string
	row := store.db.QueryRowContext(ctx, `SELECT id,name,email,role,password_hash,created_at FROM users WHERE email = `+store.bind(1), email)
	err := row.Scan(&user.ID, &user.Name, &user.Email, &user.Role, &hash, &user.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrUnauthorized
	}
	if err != nil {
		return Session{}, err
	}
	if !checkPassword(hash, password) {
		return Session{}, ErrUnauthorized
	}

	token, err := randomToken(32)
	if err != nil {
		return Session{}, err
	}
	tokenHash := hashToken(token)
	expiresAt := time.Now().UTC().Add(sessionDuration).Format(time.RFC3339)
	_, err = store.db.ExecContext(ctx, `INSERT INTO sessions(token_hash, user_id, expires_at, created_at) VALUES(`+
		store.bind(1)+`,`+store.bind(2)+`,`+store.bind(3)+`,`+store.bind(4)+`)`,
		tokenHash, user.ID, expiresAt, nowISO())
	if err != nil {
		return Session{}, err
	}
	if err := store.RecordAuditEvent(ctx, user.ID, "", AuditUserLogin, nil); err != nil {
		return Session{}, err
	}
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
SELECT users.id, users.name, users.email, users.role, users.created_at
FROM sessions
JOIN users ON users.id = sessions.user_id
WHERE sessions.token_hash = `+store.bind(1)+` AND sessions.expires_at > `+store.bind(2)+` AND sessions.revoked_at IS NULL`,
		tokenHash, now)

	var user User
	err := row.Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.CreatedAt)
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
