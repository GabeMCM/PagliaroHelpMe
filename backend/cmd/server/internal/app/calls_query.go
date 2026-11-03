package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"errors"
	"io"
	"math/big"
	"strconv"
	"strings"
	"time"
)

func (store *Store) CreateCall(ctx context.Context, input CreateCallInput) (Call, error) {
	input = input.normalized()
	if err := ValidateCreateCall(input); err != nil {
		return Call{}, err
	}
	callID, err := generatePublicCallID()
	if err != nil {
		return Call{}, err
	}
	createdAt := time.Now().UTC()
	slaDueAt := slaDueAt(createdAt, input.Category)
	slaDueAtText := slaDueAt.Format(time.RFC3339)

	call := Call{
		ID:          callID,
		Name:        input.Name,
		Contact:     input.Contact,
		Description: input.Description,
		Category:    input.Category,
		Status:      StatusOpen,
		SLADueAt:    &slaDueAtText,
		CreatedAt:   createdAt.Format(time.RFC3339),
	}

	_, err = store.db.ExecContext(
		ctx,
		`INSERT INTO calls(id, name, contact, description, category, status, sla_due_at, created_at) VALUES(`+
			store.bind(1)+`,`+store.bind(2)+`,`+store.bind(3)+`,`+store.bind(4)+`,`+store.bind(5)+`,`+store.bind(6)+`,`+store.bind(7)+`,`+store.bind(8)+`)`,
		call.ID,
		call.Name,
		call.Contact,
		call.Description,
		call.Category,
		call.Status,
		slaDueAtText,
		call.CreatedAt,
	)
	if err != nil {
		return Call{}, err
	}
	return call, nil
}

func (store *Store) GetPublicCallDetail(ctx context.Context, id string) (CallDetail, error) {
	if !IsPublicCallID(id) {
		return CallDetail{}, ErrNotFound
	}
	detail, err := store.GetCallDetail(ctx, id)
	if err != nil {
		return CallDetail{}, err
	}
	detail.Call.Contact = ""
	detail.Call.Category = ""
	detail.Call.InternalNote = ""
	detail.Call.SLADueAt = nil
	detail.Call.ResolvedAt = nil
	detail.Call.ResolutionMinutes = nil
	detail.Call.HelpRequestedAt = nil
	detail.Call.HelpRequestedByID = nil
	detail.Call.HelpRequestedBy = nil
	detail.Call.HelpRequestReason = ""
	detail.Participants = nil
	return detail, nil
}

func (store *Store) GetCall(ctx context.Context, id string) (Call, error) {
	if err := ValidateCallID(id); err != nil {
		return Call{}, err
	}
	row := store.db.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id)
	call, err := scanCall(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Call{}, ErrNotFound
	}
	return call, err
}

func (store *Store) GetCallDetail(ctx context.Context, id string) (CallDetail, error) {
	call, err := store.GetCall(ctx, id)
	if err != nil {
		return CallDetail{}, err
	}
	messages, err := store.ListMessages(ctx, id)
	if err != nil {
		return CallDetail{}, err
	}
	return CallDetail{Call: call, Messages: messages}, nil
}

func (store *Store) GetCallDetailForUser(ctx context.Context, viewer User, id string) (CallDetail, error) {
	detail, err := store.GetCallDetail(ctx, id)
	if err != nil {
		return CallDetail{}, err
	}
	if ok, err := store.canViewCall(ctx, viewer, detail.Call); err != nil {
		return CallDetail{}, err
	} else if !ok {
		return CallDetail{}, ErrUnauthorized
	}
	participants, err := store.ListCallParticipants(ctx, id)
	if err != nil {
		return CallDetail{}, err
	}
	auditEvents, err := store.ListAuditEventsForCall(ctx, id)
	if err != nil {
		return CallDetail{}, err
	}
	detail.Participants = participants
	detail.AuditEvents = auditEvents
	return detail, nil
}

func (store *Store) ListCallParticipants(ctx context.Context, callID string) ([]CallParticipant, error) {
	if err := ValidateCallID(callID); err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `
SELECT call_participants.call_id, users.id, users.name, users.email, users.role, call_participants.created_at
FROM call_participants
JOIN users ON users.id = call_participants.user_id
WHERE call_participants.call_id = `+store.bind(1)+`
ORDER BY call_participants.created_at ASC, users.name ASC`, callID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	participants := []CallParticipant{}
	for rows.Next() {
		var participant CallParticipant
		if err := rows.Scan(&participant.CallID, &participant.UserID, &participant.Name, &participant.Email, &participant.Role, &participant.CreatedAt); err != nil {
			return nil, err
		}
		participants = append(participants, participant)
	}
	return participants, rows.Err()
}

func (store *Store) ListMessages(ctx context.Context, callID string) ([]Message, error) {
	if err := ValidateCallID(callID); err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT id,call_id,author,text,timestamp FROM messages WHERE call_id = `+store.bind(1)+` ORDER BY timestamp ASC`, callID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := []Message{}
	for rows.Next() {
		var message Message
		if err := rows.Scan(&message.ID, &message.CallID, &message.Author, &message.Text, &message.Timestamp); err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, rows.Err()
}

func (store *Store) ListCalls(ctx context.Context, filter ListCallsFilter) ([]Call, error) {
	if err := ValidateListFilter(filter); err != nil {
		return nil, err
	}
	if filter.Limit <= 0 || filter.Limit > 50 {
		filter.Limit = 50
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	query := store.callSelectSQL()
	clauses := []string{}
	args := []any{}

	if filter.Status != "" {
		args = append(args, filter.Status)
		clauses = append(clauses, "calls.status = "+store.bind(len(args)))
	}
	if filter.Category != "" {
		args = append(args, filter.Category)
		clauses = append(clauses, "calls.category = "+store.bind(len(args)))
	}
	if filter.AssignedUserID != "" {
		args = append(args, filter.AssignedUserID, filter.AssignedUserID)
		clauses = append(clauses, "(calls.assigned_user_id = "+store.bind(len(args)-1)+" OR EXISTS (SELECT 1 FROM call_participants cp WHERE cp.call_id = calls.id AND cp.user_id = "+store.bind(len(args))+"))")
	}
	switch filter.Scope {
	case ScopeAvailable:
		clauses = append(clauses, "((calls.status = '"+StatusOpen+"' AND calls.assigned_user_id IS NULL) OR (calls.status <> '"+StatusClosed+"' AND calls.help_requested_at IS NOT NULL))")
	case ScopeMine:
		// Sem usuario logado aqui; managers usam assigned_user_id para filtrar por responsável.
	case ScopeAll, "":
	}
	if filter.From != "" {
		args = append(args, normalizeFilterTime(filter.From, false))
		clauses = append(clauses, "calls.created_at >= "+store.bind(len(args)))
	}
	if filter.To != "" {
		args = append(args, normalizeFilterTime(filter.To, true))
		clauses = append(clauses, "calls.created_at <= "+store.bind(len(args)))
	}
	if strings.TrimSpace(filter.Query) != "" {
		like := "%" + strings.TrimSpace(filter.Query) + "%"
		args = append(args, like, like, like, like)
		clauses = append(clauses, "(calls.id LIKE "+store.bind(len(args)-3)+" OR calls.name LIKE "+store.bind(len(args)-2)+" OR calls.contact LIKE "+store.bind(len(args)-1)+" OR calls.description LIKE "+store.bind(len(args))+")")
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY CASE WHEN calls.help_requested_at IS NOT NULL THEN 0 ELSE 1 END, calls.created_at DESC LIMIT ? OFFSET ?"
	args = append(args, filter.Limit, filter.Offset)
	query = strings.ReplaceAll(query, "LIMIT ? OFFSET ?", "LIMIT "+store.bind(len(args)-1)+" OFFSET "+store.bind(len(args)))

	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	calls := []Call{}
	for rows.Next() {
		call, err := scanCall(rows)
		if err != nil {
			return nil, err
		}
		calls = append(calls, call)
	}
	return calls, rows.Err()
}

func (store *Store) ListCallsForUser(ctx context.Context, viewer User, filter ListCallsFilter) ([]Call, error) {
	if CanManageAll(viewer) {
		if filter.Scope == ScopeMine {
			filter.AssignedUserID = viewer.ID
		}
		return store.ListCalls(ctx, filter)
	}
	if err := ValidateListFilter(filter); err != nil {
		return nil, err
	}
	if filter.Limit <= 0 || filter.Limit > 50 {
		filter.Limit = 50
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	query := store.callSelectSQL()
	args := []any{}
	clauses := []string{}

	scope := filter.Scope
	if scope == "" || scope == ScopeAll {
		scope = ScopeMine
	}
	switch scope {
	case ScopeAvailable:
		args = append(args, viewer.ID)
		clauses = append(clauses, "((calls.status = '"+StatusOpen+"' AND calls.assigned_user_id IS NULL) OR (calls.status <> '"+StatusClosed+"' AND calls.help_requested_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM call_participants cp WHERE cp.call_id = calls.id AND cp.user_id = "+store.bind(len(args))+")))")
	case ScopeMine:
		args = append(args, viewer.ID, viewer.ID)
		clauses = append(clauses, "(calls.assigned_user_id = "+store.bind(len(args)-1)+" OR EXISTS (SELECT 1 FROM call_participants cp WHERE cp.call_id = calls.id AND cp.user_id = "+store.bind(len(args))+"))")
	default:
		return nil, errors.New("invalid scope")
	}

	if filter.Status != "" {
		args = append(args, filter.Status)
		clauses = append(clauses, "calls.status = "+store.bind(len(args)))
	}
	if filter.Category != "" {
		args = append(args, filter.Category)
		clauses = append(clauses, "calls.category = "+store.bind(len(args)))
	}
	if filter.From != "" {
		args = append(args, normalizeFilterTime(filter.From, false))
		clauses = append(clauses, "calls.created_at >= "+store.bind(len(args)))
	}
	if filter.To != "" {
		args = append(args, normalizeFilterTime(filter.To, true))
		clauses = append(clauses, "calls.created_at <= "+store.bind(len(args)))
	}
	if strings.TrimSpace(filter.Query) != "" {
		like := "%" + strings.TrimSpace(filter.Query) + "%"
		args = append(args, like, like, like, like)
		clauses = append(clauses, "(calls.id LIKE "+store.bind(len(args)-3)+" OR calls.name LIKE "+store.bind(len(args)-2)+" OR calls.contact LIKE "+store.bind(len(args)-1)+" OR calls.description LIKE "+store.bind(len(args))+")")
	}
	query += " WHERE " + strings.Join(clauses, " AND ")
	args = append(args, filter.Limit, filter.Offset)
	query += " ORDER BY CASE WHEN calls.help_requested_at IS NOT NULL THEN 0 ELSE 1 END, calls.created_at DESC LIMIT " + store.bind(len(args)-1) + " OFFSET " + store.bind(len(args))

	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	calls := []Call{}
	for rows.Next() {
		call, err := scanCall(rows)
		if err != nil {
			return nil, err
		}
		calls = append(calls, call)
	}
	return calls, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCall(row rowScanner) (Call, error) {
	var call Call
	var updatedAt sql.NullString
	var assignedUserID sql.NullString
	var assignedUserName sql.NullString
	var helpRequestedAt sql.NullString
	var helpRequestedByID sql.NullString
	var helpRequestedBy sql.NullString
	var helpRequestReason sql.NullString
	var slaDueAt sql.NullString
	var resolvedAt sql.NullString
	var resolutionMinutes sql.NullInt64
	err := row.Scan(&call.ID, &call.Name, &call.Contact, &call.Description, &call.InternalNote, &call.Category, &call.Status, &assignedUserID, &assignedUserName, &helpRequestedAt, &helpRequestedByID, &helpRequestedBy, &helpRequestReason, &slaDueAt, &resolvedAt, &resolutionMinutes, &call.CreatedAt, &updatedAt)
	if assignedUserID.Valid {
		call.AssignedUserID = &assignedUserID.String
	}
	if assignedUserName.Valid {
		call.AssignedUserName = &assignedUserName.String
	}
	if helpRequestedAt.Valid {
		call.HelpRequestedAt = &helpRequestedAt.String
	}
	if helpRequestedByID.Valid {
		call.HelpRequestedByID = &helpRequestedByID.String
	}
	if helpRequestedBy.Valid {
		call.HelpRequestedBy = &helpRequestedBy.String
	}
	if helpRequestReason.Valid {
		call.HelpRequestReason = helpRequestReason.String
	}
	if slaDueAt.Valid {
		call.SLADueAt = &slaDueAt.String
	}
	if resolvedAt.Valid {
		call.ResolvedAt = &resolvedAt.String
	}
	if resolutionMinutes.Valid {
		value := int(resolutionMinutes.Int64)
		call.ResolutionMinutes = &value
	}
	if updatedAt.Valid {
		call.UpdatedAt = &updatedAt.String
	}
	return call, err
}

func generateID(prefix string) string {
	timestamp := strings.ToUpper(strconv.FormatInt(time.Now().UnixNano(), 36))
	n, err := rand.Int(rand.Reader, big.NewInt(1679616))
	if err != nil {
		n = big.NewInt(time.Now().UnixNano() % 1679616)
	}
	suffix := strings.ToUpper(strconv.FormatInt(n.Int64(), 36))
	if len(suffix) < 4 {
		suffix = strings.Repeat("0", 4-len(suffix)) + suffix
	}
	return prefix + "-" + timestamp + "-" + suffix
}

func generatePublicCallID() (string, error) {
	value := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, value); err != nil {
		return "", err
	}
	return "CH-" + strings.TrimRight(base32.StdEncoding.EncodeToString(value), "="), nil
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func normalizeFilterTime(value string, endOfDay bool) string {
	parsed, err := parseTime(value)
	if err != nil {
		return value
	}
	if len(value) == len("2006-01-02") && endOfDay {
		parsed = parsed.Add(24*time.Hour - time.Nanosecond)
	}
	return parsed.UTC().Format(time.RFC3339)
}

func slaDueAt(createdAt time.Time, category string) time.Time {
	switch category {
	case CategoryAccess:
		return createdAt.Add(defaultSLAHoursAccess * time.Hour)
	case CategoryFinancial:
		return createdAt.Add(16 * time.Hour)
	case CategoryTechnical, CategoryGeneral:
		return createdAt.Add(24 * time.Hour)
	default:
		return createdAt.Add(24 * time.Hour)
	}
}

func resolutionMinutes(createdAt, resolvedAt string) int {
	created, err := time.Parse(time.RFC3339, createdAt)
	if err != nil {
		return 0
	}
	resolved, err := time.Parse(time.RFC3339, resolvedAt)
	if err != nil {
		return 0
	}
	minutes := int(resolved.Sub(created).Minutes())
	if minutes < 0 {
		return 0
	}
	return minutes
}

func rollbackUnlessCommitted(tx *sql.Tx) {
	_ = tx.Rollback()
}

func (store *Store) callSelectSQL() string {
	return `SELECT calls.id,calls.name,calls.contact,calls.description,calls.internal_note,calls.category,calls.status,calls.assigned_user_id,assigned_user.name,calls.help_requested_at,calls.help_requested_by_user_id,help_user.name,calls.help_request_reason,calls.sla_due_at,calls.resolved_at,calls.resolution_minutes,calls.created_at,calls.updated_at FROM calls LEFT JOIN users assigned_user ON assigned_user.id = calls.assigned_user_id LEFT JOIN users help_user ON help_user.id = calls.help_requested_by_user_id`
}
