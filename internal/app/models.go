package app

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	StatusOpen       = "aberto"
	StatusInProgress = "em_tratamento"
	StatusClosed     = "encerrado"

	AuthorAdmin  = "admin"
	AuthorSystem = "system"

	RoleAgent   = "atendente"
	RoleManager = "gerente"
	RoleDev     = "dev"

	CategoryAccess        = "acesso"
	CategoryFinancial     = "financeiro"
	CategoryTechnical     = "tecnico"
	CategoryGeneral       = "suporte_geral"
	defaultCallCategory   = CategoryGeneral
	defaultSLAHoursAccess = 8

	ScopeAvailable = "available"
	ScopeMine      = "mine"
	ScopeAll       = "all"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrInvalidTransition = errors.New("invalid status transition")
)

type Call struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	Contact           string  `json:"contact"`
	Description       string  `json:"description"`
	InternalNote      string  `json:"internal_note,omitempty"`
	Category          string  `json:"category,omitempty"`
	Status            string  `json:"status"`
	AssignedUserID    *string `json:"assigned_user_id,omitempty"`
	AssignedUserName  *string `json:"assigned_user_name,omitempty"`
	HelpRequestedAt   *string `json:"help_requested_at,omitempty"`
	HelpRequestedByID *string `json:"help_requested_by_user_id,omitempty"`
	HelpRequestedBy   *string `json:"help_requested_by_user_name,omitempty"`
	HelpRequestReason string  `json:"help_request_reason,omitempty"`
	SLADueAt          *string `json:"sla_due_at,omitempty"`
	ResolvedAt        *string `json:"resolved_at,omitempty"`
	ResolutionMinutes *int    `json:"resolution_minutes,omitempty"`
	CreatedAt         string  `json:"created_at"`
	UpdatedAt         *string `json:"updated_at,omitempty"`
}

type CallParticipant struct {
	CallID    string `json:"call_id"`
	UserID    string `json:"user_id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	CreatedAt string `json:"created_at"`
}

type Message struct {
	ID        string `json:"id"`
	CallID    string `json:"call_id"`
	Author    string `json:"author"`
	Text      string `json:"text"`
	Timestamp string `json:"timestamp"`
}

type CallDetail struct {
	Call         Call              `json:"call"`
	Messages     []Message         `json:"messages"`
	Participants []CallParticipant `json:"participants,omitempty"`
	AuditEvents  []AuditEvent      `json:"audit_events,omitempty"`
}

type CreateCallInput struct {
	Name        string `json:"name"`
	Contact     string `json:"contact"`
	Description string `json:"description"`
	Category    string `json:"category"`
}

type User struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	CreatedAt string `json:"created_at"`
}

type CreateUserInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Session struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
	User      User   `json:"user"`
}

type Dashboard struct {
	ResolvedTotal            int                 `json:"resolved_total"`
	ResolvedByUser           []ResolvedByUserRow `json:"resolved_by_user"`
	OpenByCategory           []CategoryCountRow  `json:"open_by_category"`
	OverdueOpen              int                 `json:"overdue_open"`
	AverageResolutionMinutes *float64            `json:"average_resolution_minutes,omitempty"`
}

type ResolvedByUserRow struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Total  int    `json:"total"`
}

type CategoryCountRow struct {
	Category string `json:"category"`
	Total    int    `json:"total"`
}

type AuditEvent struct {
	ID            string  `json:"id"`
	ActorUserID   *string `json:"actor_user_id,omitempty"`
	ActorUserName *string `json:"actor_user_name,omitempty"`
	CallID        *string `json:"call_id,omitempty"`
	Action        string  `json:"action"`
	Metadata      string  `json:"metadata,omitempty"`
	CreatedAt     string  `json:"created_at"`
}

type ListCallsFilter struct {
	Status         string
	Category       string
	AssignedUserID string
	Scope          string
	From           string
	To             string
	Query          string
	Limit          int
	Offset         int
}

func (input CreateCallInput) normalized() CreateCallInput {
	return CreateCallInput{
		Name:        strings.TrimSpace(input.Name),
		Contact:     strings.TrimSpace(input.Contact),
		Description: strings.TrimSpace(input.Description),
		Category:    strings.TrimSpace(input.Category),
	}
}

func ValidateCreateCall(input CreateCallInput) error {
	input = input.normalized()
	if input.Name == "" {
		return errors.New("name is required")
	}
	if utf8.RuneCountInString(input.Name) > 200 {
		return errors.New("name must have at most 200 characters")
	}
	if input.Contact == "" {
		return errors.New("contact is required")
	}
	if len(input.Contact) != 11 {
		return errors.New("contact must contain exactly 11 digits")
	}
	for _, char := range input.Contact {
		if char < '0' || char > '9' {
			return errors.New("contact must contain exactly 11 digits")
		}
	}
	if input.Description == "" {
		return errors.New("description is required")
	}
	if utf8.RuneCountInString(input.Description) > 1000 {
		return errors.New("description must have at most 1000 characters")
	}
	if input.Category == "" {
		return errors.New("category is required")
	}
	if err := ValidateCategory(input.Category); err != nil {
		return err
	}
	return nil
}

func ValidateMessageText(text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("text is required")
	}
	if utf8.RuneCountInString(text) > 2000 {
		return errors.New("text must have at most 2000 characters")
	}
	return nil
}

func ValidateInternalNote(note string) error {
	if utf8.RuneCountInString(strings.TrimSpace(note)) > 4000 {
		return errors.New("internal_note must have at most 4000 characters")
	}
	return nil
}

func ValidateStatus(status string) error {
	switch status {
	case StatusOpen, StatusInProgress, StatusClosed:
		return nil
	default:
		return fmt.Errorf("invalid status %q", status)
	}
}

func ValidateRole(role string) error {
	switch role {
	case RoleAgent, RoleManager, RoleDev:
		return nil
	default:
		return fmt.Errorf("invalid role %q", role)
	}
}

func ValidateCategory(category string) error {
	switch category {
	case CategoryAccess, CategoryFinancial, CategoryTechnical, CategoryGeneral:
		return nil
	default:
		return fmt.Errorf("invalid category %q", category)
	}
}

func CanManageAll(user User) bool {
	return user.Role == RoleManager || user.Role == RoleDev
}

func CanCreateUser(user User) bool {
	return CanManageAll(user)
}

func ValidateCreateUser(input CreateUserInput) error {
	input.Name = strings.TrimSpace(input.Name)
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.Password = strings.TrimSpace(input.Password)
	input.Role = strings.TrimSpace(input.Role)
	if input.Name == "" {
		return errors.New("name is required")
	}
	if utf8.RuneCountInString(input.Name) > 120 {
		return errors.New("name must have at most 120 characters")
	}
	if input.Email == "" || !strings.Contains(input.Email, "@") {
		return errors.New("valid email is required")
	}
	if utf8.RuneCountInString(input.Email) > 200 {
		return errors.New("email must have at most 200 characters")
	}
	if utf8.RuneCountInString(input.Password) < 8 {
		return errors.New("password must have at least 8 characters")
	}
	if err := ValidateRole(input.Role); err != nil {
		return err
	}
	return nil
}

func CanTransitionStatus(from, to string) bool {
	if from == to {
		return true
	}
	switch from {
	case StatusOpen:
		return to == StatusInProgress
	case StatusInProgress:
		return to == StatusClosed
	default:
		return false
	}
}

func ValidateCallID(id string) error {
	if !strings.HasPrefix(id, "CH-") || len(id) < 7 || strings.Contains(id, " ") {
		return errors.New("invalid call id")
	}
	return nil
}

func IsPublicCallID(id string) bool {
	if len(id) != len("CH-")+26 || !strings.HasPrefix(id, "CH-") {
		return false
	}
	for _, char := range id[len("CH-"):] {
		if !(char >= 'A' && char <= 'Z') && !(char >= '2' && char <= '7') {
			return false
		}
	}
	return true
}

func ValidateListFilter(filter ListCallsFilter) error {
	if filter.Status != "" {
		if err := ValidateStatus(filter.Status); err != nil {
			return err
		}
	}
	if filter.Category != "" {
		if err := ValidateCategory(filter.Category); err != nil {
			return err
		}
	}
	if filter.Scope != "" {
		switch filter.Scope {
		case ScopeAvailable, ScopeMine, ScopeAll:
		default:
			return fmt.Errorf("invalid scope %q", filter.Scope)
		}
	}
	if strings.Contains(filter.AssignedUserID, " ") {
		return errors.New("invalid assigned_user_id")
	}
	if filter.From != "" {
		if _, err := parseTime(filter.From); err != nil {
			return errors.New("from must be ISO 8601 or YYYY-MM-DD")
		}
	}
	if filter.To != "" {
		if _, err := parseTime(filter.To); err != nil {
			return errors.New("to must be ISO 8601 or YYYY-MM-DD")
		}
	}
	return nil
}

func parseTime(value string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02", value)
}
