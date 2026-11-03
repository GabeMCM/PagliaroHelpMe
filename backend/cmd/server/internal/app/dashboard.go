package app

import (
	"context"
	"database/sql"
)

func (store *Store) ListUsers(ctx context.Context, actor User) ([]User, error) {
	result, err := store.ListUsersPage(ctx, actor, ListUsersFilter{Limit: 200})
	return result.Users, err
}

func (store *Store) Dashboard(ctx context.Context, viewer User) (Dashboard, error) {
	var dashboard Dashboard
	var totalQuery string
	var byUserQuery string
	var categoryQuery string
	var overdueQuery string
	var averageQuery string
	var args []any

	if CanManageAll(viewer) {
		totalQuery = `SELECT COUNT(1) FROM calls WHERE status = ` + store.bind(1)
		byUserQuery = `
SELECT users.id, users.name, users.email, COUNT(calls.id)
FROM calls
JOIN users ON users.id = calls.assigned_user_id
WHERE calls.status = ` + store.bind(1) + `
GROUP BY users.id, users.name, users.email
ORDER BY COUNT(calls.id) DESC, users.name ASC`
		categoryQuery = `
SELECT category, COUNT(1)
FROM calls
WHERE status <> ` + store.bind(1) + `
GROUP BY category
ORDER BY COUNT(1) DESC, category ASC`
		overdueQuery = `SELECT COUNT(1) FROM calls WHERE status <> ` + store.bind(1) + ` AND sla_due_at IS NOT NULL AND sla_due_at < ` + store.bind(2)
		averageQuery = `SELECT AVG(resolution_minutes) FROM calls WHERE status = ` + store.bind(1) + ` AND resolution_minutes IS NOT NULL`
		args = []any{StatusClosed}
	} else {
		totalQuery = `
SELECT COUNT(1)
FROM calls
WHERE calls.status = ` + store.bind(1) + `
  AND EXISTS (SELECT 1 FROM call_participants cp WHERE cp.call_id = calls.id AND cp.user_id = ` + store.bind(2) + `)`
		byUserQuery = `
SELECT users.id, users.name, users.email, COUNT(calls.id)
FROM users
JOIN call_participants cp ON cp.user_id = users.id
JOIN calls ON calls.id = cp.call_id
WHERE calls.status = ` + store.bind(1) + ` AND users.id = ` + store.bind(2) + `
GROUP BY users.id, users.name, users.email`
		categoryQuery = `
SELECT category, COUNT(1)
FROM calls
WHERE status <> ` + store.bind(1) + `
  AND EXISTS (SELECT 1 FROM call_participants cp WHERE cp.call_id = calls.id AND cp.user_id = ` + store.bind(2) + `)
GROUP BY category
ORDER BY COUNT(1) DESC, category ASC`
		overdueQuery = `
SELECT COUNT(1)
FROM calls
WHERE status <> ` + store.bind(1) + `
  AND EXISTS (SELECT 1 FROM call_participants cp WHERE cp.call_id = calls.id AND cp.user_id = ` + store.bind(2) + `)
  AND sla_due_at IS NOT NULL
  AND sla_due_at < ` + store.bind(3)
		averageQuery = `
SELECT AVG(resolution_minutes)
FROM calls
WHERE status = ` + store.bind(1) + `
  AND EXISTS (SELECT 1 FROM call_participants cp WHERE cp.call_id = calls.id AND cp.user_id = ` + store.bind(2) + `)
  AND resolution_minutes IS NOT NULL`
		args = []any{StatusClosed, viewer.ID}
	}

	if err := store.db.QueryRowContext(ctx, totalQuery, args...).Scan(&dashboard.ResolvedTotal); err != nil {
		return Dashboard{}, err
	}
	rows, err := store.db.QueryContext(ctx, byUserQuery, args...)
	if err != nil {
		return Dashboard{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var row ResolvedByUserRow
		if err := rows.Scan(&row.UserID, &row.Name, &row.Email, &row.Total); err != nil {
			return Dashboard{}, err
		}
		dashboard.ResolvedByUser = append(dashboard.ResolvedByUser, row)
	}
	if err := rows.Err(); err != nil {
		return Dashboard{}, err
	}

	categoryRows, err := store.db.QueryContext(ctx, categoryQuery, args...)
	if err != nil {
		return Dashboard{}, err
	}
	defer categoryRows.Close()
	for categoryRows.Next() {
		var row CategoryCountRow
		if err := categoryRows.Scan(&row.Category, &row.Total); err != nil {
			return Dashboard{}, err
		}
		dashboard.OpenByCategory = append(dashboard.OpenByCategory, row)
	}
	if err := categoryRows.Err(); err != nil {
		return Dashboard{}, err
	}

	overdueArgs := append([]any{}, args...)
	overdueArgs = append(overdueArgs, nowISO())
	if err := store.db.QueryRowContext(ctx, overdueQuery, overdueArgs...).Scan(&dashboard.OverdueOpen); err != nil {
		return Dashboard{}, err
	}
	var average sql.NullFloat64
	if err := store.db.QueryRowContext(ctx, averageQuery, args...).Scan(&average); err != nil {
		return Dashboard{}, err
	}
	if average.Valid {
		dashboard.AverageResolutionMinutes = &average.Float64
	}
	return dashboard, nil
}
