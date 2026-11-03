package app

import (
	"bytes"
	"context"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (store *Store) ExportCallsCSV(ctx context.Context, filter ListCallsFilter) (string, error) {
	filter.Limit = 50
	calls, err := store.ListCalls(ctx, filter)
	if err != nil {
		return "", err
	}
	return store.writeCallsCSV(calls)
}

func (store *Store) ExportCallsCSVForUser(ctx context.Context, viewer User, filter ListCallsFilter) (string, error) {
	filter.Limit = 50
	calls, err := store.ListCallsForUser(ctx, viewer, filter)
	if err != nil {
		return "", err
	}
	return store.writeCallsCSV(calls)
}

func (store *Store) BuildCallsCSVForUser(ctx context.Context, viewer User, filter ListCallsFilter) (string, []byte, error) {
	filter.Limit = 50
	calls, err := store.ListCallsForUser(ctx, viewer, filter)
	if err != nil {
		return "", nil, err
	}
	var buffer bytes.Buffer
	if err := writeCallsCSV(&buffer, calls); err != nil {
		return "", nil, err
	}
	filename := "calls-" + time.Now().UTC().Format("20060102T150405Z") + ".csv"
	if err := store.RecordAuditEvent(ctx, viewer.ID, "", AuditCallExportCSV, map[string]any{
		"status":   filter.Status,
		"category": filter.Category,
		"query":    filter.Query,
		"rows":     len(calls),
	}); err != nil {
		return "", nil, err
	}
	return filename, buffer.Bytes(), nil
}

func (store *Store) writeCallsCSV(calls []Call) (string, error) {
	if err := os.MkdirAll(store.exportDir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(store.exportDir, "calls-"+time.Now().UTC().Format("20060102T150405Z")+".csv")

	file, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	if err := writeCallsCSV(file, calls); err != nil {
		return "", err
	}
	return path, nil
}

func writeCallsCSV(out io.Writer, calls []Call) error {
	writer := csv.NewWriter(out)
	if err := writer.Write([]string{"id", "name", "contact", "category", "status", "assigned_user", "created_at", "updated_at"}); err != nil {
		return err
	}
	for _, call := range calls {
		updatedAt := ""
		if call.UpdatedAt != nil {
			updatedAt = *call.UpdatedAt
		}
		if err := writer.Write([]string{
			safeCSVCell(call.ID),
			safeCSVCell(call.Name),
			safeCSVCell(call.Contact),
			safeCSVCell(call.Category),
			safeCSVCell(call.Status),
			safeCSVCell(assignedUserName(call)),
			safeCSVCell(call.CreatedAt),
			safeCSVCell(updatedAt),
		}); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func safeCSVCell(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return value
	}
	switch value[0] {
	case '=', '+', '-', '@':
		return "'" + value
	default:
		return value
	}
}

func assignedUserName(call Call) string {
	if call.AssignedUserName == nil {
		return ""
	}
	return *call.AssignedUserName
}
