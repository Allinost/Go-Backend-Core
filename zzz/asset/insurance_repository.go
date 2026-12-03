package asset

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

const (
	tableInsurancePolicy  = "zzz_insurance_policy"
	tableInsuranceInsured = "zzz_insurance_insured"
	tableInsurancePremium = "zzz_insurance_premium"

	policyColumns = `id, subject_id, COALESCE(policy_no, ''), name, COALESCE(insurer, ''),
		COALESCE(policy_type, ''), COALESCE(insured_name, ''), insured_user_id, COALESCE(beneficiary, ''),
		coverage_amount::text, premium_amount::text, currency, payment_frequency, start_date, end_date,
		next_payment_date, include_in_net_worth, count_mode, reminder_days, status, COALESCE(note, ''),
		COALESCE(attachments::text, '[]'), COALESCE(created_by, ''), created_at, updated_at, deleted, deleted_at`
	premiumColumns = `id, policy_id, period_no, due_date, paid_date, amount::text, currency, status,
		journal_id, COALESCE(note, ''), created_at, updated_at`
)

func scanPolicy(row rowScanner) (*InsurancePolicy, error) {
	var p InsurancePolicy
	var subjectID, insuredUserID sql.NullInt64
	var startDate, endDate, nextPayment sql.NullTime
	var attachments string
	var deletedAt sql.NullTime
	if err := row.Scan(&p.ID, &subjectID, &p.PolicyNo, &p.Name, &p.Insurer, &p.PolicyType, &p.InsuredName,
		&insuredUserID, &p.Beneficiary, &p.CoverageAmount, &p.PremiumAmount, &p.Currency, &p.PaymentFrequency,
		&startDate, &endDate, &nextPayment, &p.IncludeInNetWorth, &p.CountMode, &p.ReminderDays, &p.Status,
		&p.Note, &attachments, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt, &p.Deleted, &deletedAt); err != nil {
		return nil, err
	}
	if subjectID.Valid {
		p.SubjectID = &subjectID.Int64
	}
	if insuredUserID.Valid {
		p.InsuredUserID = &insuredUserID.Int64
	}
	if startDate.Valid {
		p.StartDate = &startDate.Time
	}
	if endDate.Valid {
		p.EndDate = &endDate.Time
	}
	if nextPayment.Valid {
		p.NextPaymentDate = &nextPayment.Time
	}
	if deletedAt.Valid {
		p.DeletedAt = &deletedAt.Time
	}
	if strings.TrimSpace(attachments) != "" {
		p.Attachments = []byte(attachments)
	}
	return &p, nil
}

func scanPremium(row rowScanner) (*InsurancePremium, error) {
	var p InsurancePremium
	var paidDate sql.NullTime
	var journalID sql.NullInt64
	if err := row.Scan(&p.ID, &p.PolicyID, &p.PeriodNo, &p.DueDate, &paidDate, &p.Amount, &p.Currency,
		&p.Status, &journalID, &p.Note, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	if paidDate.Valid {
		p.PaidDate = &paidDate.Time
	}
	if journalID.Valid {
		p.JournalID = &journalID.Int64
	}
	return &p, nil
}

func (r *Repository) ListInsurancePolicies(ctx context.Context, req *ListInsurancePoliciesReq) ([]InsurancePolicy, error) {
	conditions := []string{"deleted = false"}
	args := []any{}
	if req != nil && req.SubjectID != nil {
		conditions = append(conditions, "subject_id = ?")
		args = append(args, *req.SubjectID)
	}
	if req != nil && strings.TrimSpace(req.Status) != "" {
		conditions = append(conditions, "status = ?")
		args = append(args, req.Status)
	}
	if req != nil && strings.TrimSpace(req.Keyword) != "" {
		conditions = append(conditions, "(name ILIKE ? OR policy_no ILIKE ? OR insured_name ILIKE ?)")
		kw := "%" + req.Keyword + "%"
		args = append(args, kw, kw, kw)
	}
	rows, err := r.query(ctx, "SELECT "+policyColumns+" FROM "+tableInsurancePolicy+" WHERE "+
		strings.Join(conditions, " AND ")+" ORDER BY id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []InsurancePolicy
	for rows.Next() {
		p, err := scanPolicy(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *p)
	}
	return items, rows.Err()
}

func (r *Repository) GetInsurancePolicy(ctx context.Context, id int64) (*InsurancePolicy, error) {
	return scanPolicy(r.queryRow(ctx, "SELECT "+policyColumns+" FROM "+tableInsurancePolicy+" WHERE id = ?", id))
}

func (r *Repository) CreateInsurancePolicy(ctx context.Context, p *InsurancePolicy) (*InsurancePolicy, error) {
	attachments := "[]"
	if len(p.Attachments) > 0 {
		attachments = string(p.Attachments)
	}
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableInsurancePolicy+`
		(subject_id, policy_no, name, insurer, policy_type, insured_name, insured_user_id, beneficiary,
		 coverage_amount, premium_amount, currency, payment_frequency, start_date, end_date, next_payment_date,
		 include_in_net_worth, count_mode, reminder_days, status, note, attachments, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?::numeric, ?::numeric, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?)
		RETURNING id`,
		p.SubjectID, p.PolicyNo, p.Name, p.Insurer, p.PolicyType, p.InsuredName, p.InsuredUserID, p.Beneficiary,
		p.CoverageAmount, p.PremiumAmount, p.Currency, p.PaymentFrequency, p.StartDate, p.EndDate, p.NextPaymentDate,
		p.IncludeInNetWorth, p.CountMode, p.ReminderDays, p.Status, p.Note, attachments, p.CreatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetInsurancePolicy(ctx, id)
}

func (r *Repository) UpdateInsurancePolicy(ctx context.Context, p *InsurancePolicy) error {
	attachments := "[]"
	if len(p.Attachments) > 0 {
		attachments = string(p.Attachments)
	}
	res, err := r.exec(ctx, `UPDATE `+tableInsurancePolicy+`
		SET subject_id = ?, policy_no = ?, name = ?, insurer = ?, policy_type = ?, insured_name = ?,
		    insured_user_id = ?, beneficiary = ?, coverage_amount = ?::numeric, premium_amount = ?::numeric,
		    currency = ?, payment_frequency = ?, start_date = ?, end_date = ?, next_payment_date = ?,
		    include_in_net_worth = ?, count_mode = ?, reminder_days = ?, status = ?, note = ?,
		    attachments = ?::jsonb, updated_at = now()
		WHERE id = ? AND deleted = false`,
		p.SubjectID, p.PolicyNo, p.Name, p.Insurer, p.PolicyType, p.InsuredName, p.InsuredUserID,
		p.Beneficiary, p.CoverageAmount, p.PremiumAmount, p.Currency, p.PaymentFrequency, p.StartDate,
		p.EndDate, p.NextPaymentDate, p.IncludeInNetWorth, p.CountMode, p.ReminderDays, p.Status,
		p.Note, attachments, p.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteInsurancePolicy(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableInsurancePolicy+` SET deleted = true, deleted_at = now(), updated_at = now()
		WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) ListInsured(ctx context.Context, policyID int64) ([]Insured, error) {
	rows, err := r.query(ctx, `SELECT id, policy_id, name, user_id, COALESCE(relation, ''), COALESCE(note, '')
		FROM `+tableInsuranceInsured+` WHERE policy_id = ? ORDER BY id`, policyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Insured
	for rows.Next() {
		var item Insured
		var userID sql.NullInt64
		if err := rows.Scan(&item.ID, &item.PolicyID, &item.Name, &userID, &item.Relation, &item.Note); err != nil {
			return nil, err
		}
		if userID.Valid {
			item.UserID = &userID.Int64
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *Repository) AddInsured(ctx context.Context, item *Insured) (*Insured, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableInsuranceInsured+` (policy_id, name, user_id, relation, note)
		VALUES (?, ?, ?, ?, ?) RETURNING id`, item.PolicyID, item.Name, item.UserID, item.Relation, item.Note).Scan(&id)
	if err != nil {
		return nil, err
	}
	item.ID = id
	return item, nil
}

func (r *Repository) RemoveInsured(ctx context.Context, policyID, id int64) error {
	res, err := r.exec(ctx, `DELETE FROM `+tableInsuranceInsured+` WHERE id = ? AND policy_id = ?`, id, policyID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) ListPremiums(ctx context.Context, req *ListPremiumsReq) ([]InsurancePremium, error) {
	conditions := []string{"1=1"}
	args := []any{}
	if req != nil && req.PolicyID > 0 {
		conditions = append(conditions, "policy_id = ?")
		args = append(args, req.PolicyID)
	}
	if req != nil && strings.TrimSpace(req.Status) != "" {
		conditions = append(conditions, "status = ?")
		args = append(args, req.Status)
	}
	rows, err := r.query(ctx, "SELECT "+premiumColumns+" FROM "+tableInsurancePremium+" WHERE "+
		strings.Join(conditions, " AND ")+" ORDER BY due_date, id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []InsurancePremium
	for rows.Next() {
		p, err := scanPremium(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *p)
	}
	return items, rows.Err()
}

func (r *Repository) GetPremium(ctx context.Context, id int64) (*InsurancePremium, error) {
	return scanPremium(r.queryRow(ctx, "SELECT "+premiumColumns+" FROM "+tableInsurancePremium+" WHERE id = ?", id))
}

func (r *Repository) CreatePremium(ctx context.Context, p *InsurancePremium) (bool, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableInsurancePremium+`
		(policy_id, period_no, due_date, amount, currency, status, note)
		VALUES (?, ?, ?, ?::numeric, ?, ?, ?)
		ON CONFLICT (policy_id, period_no) DO NOTHING RETURNING id`,
		p.PolicyID, p.PeriodNo, p.DueDate, p.Amount, p.Currency, p.Status, p.Note).Scan(&id)
	if isNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	p.ID = id
	return true, nil
}

func (r *Repository) MarkPremiumPaid(ctx context.Context, id, journalID int64, paidDate time.Time) error {
	res, err := r.exec(ctx, `UPDATE `+tableInsurancePremium+`
		SET status = 'paid', paid_date = ?, journal_id = ?, updated_at = now()
		WHERE id = ? AND status <> 'paid'`, paidDate, journalID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) NextPremiumPeriod(ctx context.Context, policyID int64) (int, error) {
	var next int
	err := r.queryRow(ctx, `SELECT COALESCE(MAX(period_no), 0) + 1 FROM `+tableInsurancePremium+`
		WHERE policy_id = ?`, policyID).Scan(&next)
	return next, err
}

type DuePremium struct {
	InsurancePremium
	PolicyName   string
	ReminderDays int
}

func (r *Repository) ListDuePremiums(ctx context.Context, until time.Time) ([]DuePremium, error) {
	rows, err := r.query(ctx, `SELECT p.id, p.policy_id, p.period_no, p.due_date, p.paid_date, p.amount::text,
		p.currency, p.status, p.journal_id, COALESCE(p.note, ''), p.created_at, p.updated_at,
		pol.name, pol.reminder_days
		FROM `+tableInsurancePremium+` p
		JOIN `+tableInsurancePolicy+` pol ON pol.id = p.policy_id AND pol.deleted = false
		WHERE p.status = 'pending' AND p.due_date <= ?::date
		ORDER BY p.due_date`, until.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []DuePremium
	for rows.Next() {
		var p DuePremium
		var paidDate sql.NullTime
		var journalID sql.NullInt64
		if err := rows.Scan(&p.ID, &p.PolicyID, &p.PeriodNo, &p.DueDate, &paidDate, &p.Amount, &p.Currency,
			&p.Status, &journalID, &p.Note, &p.CreatedAt, &p.UpdatedAt, &p.PolicyName, &p.ReminderDays); err != nil {
			return nil, err
		}
		if paidDate.Valid {
			p.PaidDate = &paidDate.Time
		}
		if journalID.Valid {
			p.JournalID = &journalID.Int64
		}
		items = append(items, p)
	}
	return items, rows.Err()
}
