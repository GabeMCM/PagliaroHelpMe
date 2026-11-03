package global

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"example.com/pagliaro/cmd/server/internal/app"
)

func DecodeBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		if err := r.ParseForm(); err != nil {
			return err
		}
		switch target := dst.(type) {
		case *app.CreateCallInput:
			target.Name = r.FormValue("name")
			target.Contact = r.FormValue("contact")
			target.Description = r.FormValue("description")
			target.Category = r.FormValue("category")
			return nil
		default:
			return errors.New("form body is not supported for this endpoint")
		}
	}

	body := io.LimitReader(r.Body, 1<<20)
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("empty body")
		}
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("body must contain a single JSON object")
	}
	return nil
}

func WriteDomainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, app.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not found")
	case errors.Is(err, app.ErrInvalidTransition):
		WriteError(w, http.StatusBadRequest, "invalid status transition")
	case errors.Is(err, app.ErrMFARequired):
		WriteError(w, http.StatusForbidden, "mfa required")
	case errors.Is(err, app.ErrSecuritySetupRequired):
		WriteError(w, http.StatusForbidden, "security setup required")
	case errors.Is(err, app.ErrUnauthorized):
		WriteError(w, http.StatusUnauthorized, "unauthorized")
	default:
		if isClientDomainError(err) {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("internal error: %v", err)
		WriteError(w, http.StatusInternalServerError, "internal error")
	}
}

func isClientDomainError(err error) bool {
	message := err.Error()
	return strings.HasPrefix(message, "invalid ") ||
		strings.HasPrefix(message, "only ") ||
		strings.HasPrefix(message, "closed ") ||
		strings.Contains(message, " is required") ||
		strings.Contains(message, " must ") ||
		strings.Contains(message, " cannot ") ||
		message == "valid email is required" ||
		message == "email already exists" ||
		message == "password is too common" ||
		message == "current password is required" ||
		message == "current password is invalid" ||
		message == "invalid mfa code" ||
		message == "mfa is already enabled" ||
		message == "last active developer cannot be disabled or demoted" ||
		message == "call is already assigned"
}

func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, map[string]string{"error": message})
}

func MethodNotAllowed(w http.ResponseWriter) {
	WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func NotFound(w http.ResponseWriter) {
	WriteError(w, http.StatusNotFound, "not found")
}
