package app

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"database/sql"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	totpIssuer = "Pagliaro Help Me"
	totpStep   = 30 * time.Second
)

func RequiresMFA(user User) bool {
	return user.Role == RoleManager || user.Role == RoleDev
}

func (store *Store) BeginMFASetup(ctx context.Context, actor User) (MFASetup, error) {
	if actor.MustChangePassword {
		return MFASetup{}, ErrSecuritySetupRequired
	}
	if actor.MFAEnabled {
		return MFASetup{}, errors.New("mfa is already enabled")
	}
	secretBytes := make([]byte, 20)
	if _, err := rand.Read(secretBytes); err != nil {
		return MFASetup{}, err
	}
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secretBytes)
	if _, err := store.db.ExecContext(ctx, `UPDATE users SET totp_secret = `+store.bind(1)+`, updated_at = `+store.bind(2)+` WHERE id = `+store.bind(3)+` AND active = `+store.bind(4)+` AND deleted_at IS NULL`, secret, nowISO(), actor.ID, true); err != nil {
		return MFASetup{}, err
	}
	label := totpIssuer + ":" + actor.Email
	values := url.Values{
		"secret":    {secret},
		"issuer":    {totpIssuer},
		"algorithm": {"SHA1"},
		"digits":    {"6"},
		"period":    {"30"},
	}
	return MFASetup{
		Secret:     secret,
		Account:    actor.Email,
		Issuer:     totpIssuer,
		OTPAuthURL: "otpauth://totp/" + url.PathEscape(label) + "?" + values.Encode(),
	}, nil
}

func (store *Store) ConfirmMFASetup(ctx context.Context, actor User, code string) (User, error) {
	if actor.MustChangePassword {
		return User{}, ErrSecuritySetupRequired
	}
	var secret sql.NullString
	if err := store.db.QueryRowContext(ctx, `SELECT totp_secret FROM users WHERE id = `+store.bind(1)+` AND active = `+store.bind(2)+` AND deleted_at IS NULL`, actor.ID, true).Scan(&secret); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrUnauthorized
		}
		return User{}, err
	}
	if !secret.Valid || !verifyTOTP(secret.String, code, time.Now().UTC()) {
		return User{}, errors.New("invalid mfa code")
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer rollbackUnlessCommitted(tx)
	if _, err := tx.ExecContext(ctx, `UPDATE users SET mfa_enabled = `+store.bind(1)+`, updated_at = `+store.bind(2)+` WHERE id = `+store.bind(3), true, nowISO(), actor.ID); err != nil {
		return User{}, err
	}
	if err := store.RecordAuditEventTx(ctx, tx, actor.ID, "", AuditUserMFASetup, nil); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return store.userByID(ctx, actor.ID, false)
}

func verifyTOTP(secret, rawCode string, now time.Time) bool {
	code := strings.ReplaceAll(strings.TrimSpace(rawCode), " ", "")
	if len(code) != 6 {
		return false
	}
	for _, char := range code {
		if char < '0' || char > '9' {
			return false
		}
	}
	for offset := int64(-1); offset <= 1; offset++ {
		if hmac.Equal([]byte(totpCode(secret, now.Unix()/int64(totpStep/time.Second)+offset)), []byte(code)) {
			return true
		}
	}
	return false
}

func totpCode(secret string, counter int64) string {
	decoded, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil {
		return ""
	}
	message := make([]byte, 8)
	binary.BigEndian.PutUint64(message, uint64(counter))
	mac := hmac.New(sha1.New, decoded)
	_, _ = mac.Write(message)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := (uint32(sum[offset])&0x7f)<<24 |
		uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 |
		uint32(sum[offset+3])
	return fmt.Sprintf("%06d", value%1_000_000)
}
