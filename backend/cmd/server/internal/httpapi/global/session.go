package global

import (
	"net/http"
	"strings"
	"time"

	"example.com/pagliaro/cmd/server/internal/app"
)

const (
	APIPrefix         = "/api/v1"
	SessionCookieName = "pagliaro_session"
)

type Authenticator struct {
	Store *app.Store
}

func (auth Authenticator) RequireUser(w http.ResponseWriter, r *http.Request) (app.User, bool) {
	token, ok := SessionToken(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "login required")
		return app.User{}, false
	}
	user, err := auth.Store.UserBySession(r.Context(), token)
	if err != nil {
		WriteDomainError(w, err)
		return app.User{}, false
	}
	securityRoute := r.URL.Path == APIPrefix+"/admin/me" ||
		r.URL.Path == APIPrefix+"/admin/logout" ||
		r.URL.Path == APIPrefix+"/admin/me/password" ||
		r.URL.Path == APIPrefix+"/admin/mfa/setup" ||
		r.URL.Path == APIPrefix+"/admin/mfa/confirm"
	if !securityRoute && (user.MustChangePassword || (app.RequiresMFA(user) && !user.MFAEnabled)) {
		WriteError(w, http.StatusForbidden, "security setup required")
		return app.User{}, false
	}
	return user, true
}

func SessionToken(r *http.Request) (string, bool) {
	if token, ok := bearerToken(r); ok {
		return token, true
	}
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil {
		return "", false
	}
	token := strings.TrimSpace(cookie.Value)
	return token, token != ""
}

func bearerToken(r *http.Request) (string, bool) {
	const prefix = "Bearer "
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, prefix) {
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(auth, prefix))
	return token, token != ""
}

func SetSessionCookie(w http.ResponseWriter, r *http.Request, session app.Session) {
	expiresAt, err := time.Parse(time.RFC3339, session.ExpiresAt)
	if err != nil {
		expiresAt = time.Now().UTC().Add(12 * time.Hour)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    session.Token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		HttpOnly: true,
		Secure:   IsHTTPS(r),
		SameSite: http.SameSiteStrictMode,
	})
}

func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   IsHTTPS(r),
		SameSite: http.SameSiteStrictMode,
	})
}

func IsHTTPS(r *http.Request) bool {
	return r.TLS != nil ||
		(isTrustedProxyIP(remoteIPFromAddress(r.RemoteAddr)) &&
			strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
}
