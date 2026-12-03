package asset

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

const (
	tableReminder = "zzz_fin_reminder"

	reminderColumns = `id, kind, subject_id, ref_type, ref_id, title, content, due_date, priority, status,
		channel, dedup_key, payload::text, read_at, created_at`
)

func scanReminder(row rowScanner) (*Reminder, error) {
	var r Reminder
	var subjectID, refID sql.NullInt64
	var dueDate sql.NullTime
	var payload string
	var readAt sql.NullTime
	if err := row.Scan(&r.ID, &r.Kind, &subjectID, &r.RefType, &refID, &r.Title, &r.Content, &dueDate,
		&r.Priority, &r.Status, &r.Channel, &r.DedupKey, &payload, &readAt, &r.CreatedAt); err != nil {
		return nil, err
	}
	if subjectID.Valid {
		r.SubjectID = &subjectID.Int64
	}
	if refID.Valid {
		r.RefID = &refID.Int64
	}
	if dueDate.Valid {
		r.DueDate = &dueDate.Time
	}
	if strings.TrimSpace(payload) != "" {
		r.Payload = json.RawMessage(payload)
	}
	if readAt.Valid {
		r.ReadAt = &readAt.Time
	}
	return &r, nil
}

// CreateReminderIfAbsent 按 dedup_key 幂等创建提醒。
func (r *Repository) CreateReminderIfAbsent(ctx context.Context, reminder *Reminder) (bool, error) {
	payload := "{}"
	if len(reminder.Payload) > 0 {
		payload = string(reminder.Payload)
	}
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableReminder+`
		(kind, subject_id, ref_type, ref_id, title, content, due_date, priority, status, channel, dedup_key, payload)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb)
		ON CONFLICT (dedup_key) DO NOTHING RETURNING id`,
		reminder.Kind, reminder.SubjectID, reminder.RefType, reminder.RefID, reminder.Title, reminder.Content,
		reminder.DueDate, reminder.Priority, ReminderStatusOpen, reminder.Channel, reminder.DedupKey, payload).Scan(&id)
	if isNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	reminder.ID = id
	return true, nil
}

func (r *Repository) ListReminders(ctx context.Context, req *ListRemindersReq) ([]Reminder, error) {
	status := ReminderStatusOpen
	if req != nil && strings.TrimSpace(req.Status) != "" {
		status = req.Status
	}
	limit := 100
	if req != nil && req.Limit > 0 && req.Limit <= 500 {
		limit = req.Limit
	}
	conditions := []string{"status = ?"}
	args := []any{status}
	if req != nil && strings.TrimSpace(req.Kind) != "" {
		conditions = append(conditions, "kind = ?")
		args = append(args, req.Kind)
	}
	args = append(args, limit)
	rows, err := r.query(ctx, "SELECT "+reminderColumns+" FROM "+tableReminder+" WHERE "+
		strings.Join(conditions, " AND ")+" ORDER BY priority, due_date NULLS LAST, id DESC LIMIT ?", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Reminder
	for rows.Next() {
		item, err := scanReminder(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, rows.Err()
}

func (r *Repository) MarkReminderRead(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableReminder+` SET status = 'read', read_at = now()
		WHERE id = ? AND status = 'open'`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
