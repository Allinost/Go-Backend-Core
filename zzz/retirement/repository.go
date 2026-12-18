package retirement

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

const (
	tablePlan      = "zzz_retirement_plan"
	tableStage     = "zzz_retirement_stage"
	tableBenefit   = "zzz_retirement_benefit"
	tableEvent     = "zzz_retirement_cashflow_event"
	tableAssetLink = "zzz_retirement_asset_link"
	tableLiability = "zzz_retirement_liability"
	tableScenario  = "zzz_retirement_scenario"
	tableRun       = "zzz_retirement_simulation_run"

	planColumns = `id, subject_id, owner_user_id, name, description, to_char(base_date, 'YYYY-MM-DD'),
		to_char(birth_date, 'YYYY-MM-DD'), life_expectancy_age, base_currency, target_mode,
		COALESCE(to_char(planned_transition_date, 'YYYY-MM-DD'), ''),
		COALESCE(to_char(planned_full_retirement_date, 'YYYY-MM-DD'), ''),
		safe_withdrawal_rate::float8, cash_buffer_months, base_inflation_rate::float8,
		housing_mode, child_plan, expense_includes_insurance, insurance_premiums_handled,
		mc_success_threshold::float8, withdrawal_strategy, rebalance_strategy,
		rebalance_threshold::float8, status, assumption_version, engine_version,
		COALESCE(note, ''), deleted, deleted_at, COALESCE(created_by, ''), COALESCE(updated_by, ''),
		created_at, updated_at`
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return r.db.QueryContext(ctx, dbutil.Rebind(q), args...)
}

// toDBDate 把 YYYY-MM 或 YYYY-MM-DD 转为 PostgreSQL DATE 可接受的 YYYY-MM-DD；空值保留空串由 NULLIF 转为 NULL。
func toDBDate(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if len(value) == 7 {
		return value + "-01"
	}
	if len(value) >= 10 {
		return value[:10]
	}
	return value
}
func (r *Repository) queryRow(ctx context.Context, q string, args ...any) *sql.Row {
	return r.db.QueryRowContext(ctx, dbutil.Rebind(q), args...)
}
func (r *Repository) exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return r.db.ExecContext(ctx, dbutil.Rebind(q), args...)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPlan(row rowScanner) (*Plan, error) {
	var p Plan
	var subjectID sql.NullInt64
	var deletedAt sql.NullTime
	if err := row.Scan(&p.ID, &subjectID, &p.OwnerUserID, &p.Name, &p.Description, &p.BaseDate, &p.BirthDate,
		&p.LifeExpectancyAge, &p.BaseCurrency, &p.TargetMode, &p.PlannedTransitionDate,
		&p.PlannedFullRetirementDate, &p.SafeWithdrawalRate, &p.CashBufferMonths, &p.BaseInflationRate,
		&p.HousingMode, &p.ChildPlan, &p.ExpenseIncludesInsurance, &p.InsurancePremiumsHandled,
		&p.MCSuccessThreshold, &p.WithdrawalStrategy, &p.RebalanceStrategy, &p.RebalanceThreshold,
		&p.Status, &p.AssumptionVersion, &p.EngineVersion, &p.Note, &p.Deleted, &deletedAt,
		&p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	if subjectID.Valid {
		v := subjectID.Int64
		p.SubjectID = &v
	}
	if deletedAt.Valid {
		v := deletedAt.Time
		p.DeletedAt = &v
	}
	return &p, nil
}

func scopeCondition(scope AccessScope, ownerCol, subjectCol string) (string, []any) {
	if scope.All {
		return "TRUE", nil
	}
	cond := "((" + ownerCol + " = ?) OR (" + subjectCol + " IS NOT NULL AND EXISTS (SELECT 1 FROM zzz_fin_subject s WHERE s.id = " + subjectCol + " AND s.deleted = false AND (s.owner_user_id = ? OR EXISTS (SELECT 1 FROM zzz_fin_subject_member m WHERE m.subject_id = s.id AND m.user_id = ?)))))"
	return cond, []any{scope.UserID, scope.UserID, scope.UserID}
}

func (r *Repository) SubjectAccessible(ctx context.Context, subjectID int64, scope AccessScope) (bool, error) {
	if scope.All {
		var exists bool
		err := r.queryRow(ctx, `SELECT EXISTS (SELECT 1 FROM zzz_fin_subject WHERE id = ? AND deleted = false)`, subjectID).Scan(&exists)
		return exists, err
	}
	var exists bool
	err := r.queryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM zzz_fin_subject s WHERE s.id = ? AND s.deleted = false AND (
			s.owner_user_id = ? OR EXISTS (SELECT 1 FROM zzz_fin_subject_member m WHERE m.subject_id = s.id AND m.user_id = ?)
		))`, subjectID, scope.UserID, scope.UserID).Scan(&exists)
	return exists, err
}

func (r *Repository) ListPlans(ctx context.Context, scope AccessScope, subjectID *int64, status string) ([]Plan, error) {
	conds := []string{"p.deleted = false"}
	args := []any{}
	cond, scopeArgs := scopeCondition(scope, "p.owner_user_id", "p.subject_id")
	conds = append(conds, cond)
	args = append(args, scopeArgs...)
	if subjectID != nil && *subjectID > 0 {
		conds = append(conds, "p.subject_id = ?")
		args = append(args, *subjectID)
	}
	if strings.TrimSpace(status) != "" {
		conds = append(conds, "p.status = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(status)))
	}
	q := `SELECT ` + planColumns + ` FROM ` + tablePlan + ` p WHERE ` + strings.Join(conds, " AND ") + ` ORDER BY p.updated_at DESC, p.id DESC`
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Plan, 0)
	for rows.Next() {
		p, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *p)
	}
	return items, rows.Err()
}

func (r *Repository) GetPlan(ctx context.Context, id int64) (*Plan, error) {
	return scanPlan(r.queryRow(ctx, `SELECT `+planColumns+` FROM `+tablePlan+` WHERE id = ? AND deleted = false`, id))
}

func (r *Repository) PlanAccessible(ctx context.Context, p *Plan, scope AccessScope) (bool, error) {
	if p == nil {
		return false, nil
	}
	if scope.All || p.OwnerUserID == scope.UserID {
		return true, nil
	}
	if p.SubjectID == nil || *p.SubjectID <= 0 {
		return false, nil
	}
	return r.SubjectAccessible(ctx, *p.SubjectID, scope)
}

func (r *Repository) CreatePlan(ctx context.Context, p *Plan) (*Plan, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tablePlan+`
		(subject_id, owner_user_id, name, description, base_date, birth_date, life_expectancy_age,
		 base_currency, target_mode, planned_transition_date, planned_full_retirement_date,
		 safe_withdrawal_rate, cash_buffer_months, base_inflation_rate, housing_mode, child_plan,
		 expense_includes_insurance, insurance_premiums_handled, mc_success_threshold,
		 withdrawal_strategy, rebalance_strategy, rebalance_threshold, status, assumption_version,
		 engine_version, note, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?::date, ?::date, ?, ?, ?, NULLIF(?, '')::date, NULLIF(?, '')::date,
		 ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id`,
		p.SubjectID, p.OwnerUserID, p.Name, p.Description, p.BaseDate, p.BirthDate, p.LifeExpectancyAge,
		p.BaseCurrency, p.TargetMode, p.PlannedTransitionDate, p.PlannedFullRetirementDate,
		p.SafeWithdrawalRate, p.CashBufferMonths, p.BaseInflationRate, p.HousingMode, p.ChildPlan,
		p.ExpenseIncludesInsurance, p.InsurancePremiumsHandled, p.MCSuccessThreshold,
		p.WithdrawalStrategy, p.RebalanceStrategy, p.RebalanceThreshold, p.Status, p.AssumptionVersion,
		p.EngineVersion, p.Note, p.CreatedBy, p.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetPlan(ctx, id)
}

func (r *Repository) UpdatePlan(ctx context.Context, p *Plan) error {
	res, err := r.exec(ctx, `UPDATE `+tablePlan+` SET
		subject_id = ?, name = ?, description = ?, base_date = ?::date, birth_date = ?::date,
		life_expectancy_age = ?, base_currency = ?, target_mode = ?,
		planned_transition_date = NULLIF(?, '')::date, planned_full_retirement_date = NULLIF(?, '')::date,
		safe_withdrawal_rate = ?, cash_buffer_months = ?, base_inflation_rate = ?, housing_mode = ?,
		child_plan = ?, expense_includes_insurance = ?, insurance_premiums_handled = ?,
		mc_success_threshold = ?, withdrawal_strategy = ?, rebalance_strategy = ?, rebalance_threshold = ?,
		status = ?, assumption_version = ?, engine_version = ?, note = ?, updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		p.SubjectID, p.Name, p.Description, p.BaseDate, p.BirthDate, p.LifeExpectancyAge,
		p.BaseCurrency, p.TargetMode, p.PlannedTransitionDate, p.PlannedFullRetirementDate,
		p.SafeWithdrawalRate, p.CashBufferMonths, p.BaseInflationRate, p.HousingMode, p.ChildPlan,
		p.ExpenseIncludesInsurance, p.InsurancePremiumsHandled, p.MCSuccessThreshold,
		p.WithdrawalStrategy, p.RebalanceStrategy, p.RebalanceThreshold, p.Status, p.AssumptionVersion,
		p.EngineVersion, p.Note, p.UpdatedBy, p.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) SoftDeletePlan(ctx context.Context, id int64, actor string) error {
	res, err := r.exec(ctx, `UPDATE `+tablePlan+` SET deleted = true, deleted_at = now(), updated_by = ?, status = 'archived', updated_at = now()
		WHERE id = ? AND deleted = false`, actor, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) ListStages(ctx context.Context, planID int64) ([]engine.Stage, error) {
	rows, err := r.query(ctx, `SELECT id, plan_id, stage_type, name,
		to_char(start_date, 'YYYY-MM'), COALESCE(to_char(end_date, 'YYYY-MM'), ''),
		monthly_employment_income::text, monthly_side_income::text, monthly_living_expense::text,
		monthly_social_insurance::text, monthly_other_expense::text, income_growth_rate::float8,
		expense_growth_mode, expense_growth_rate::float8, work_required, sort_order, COALESCE(note, '')
		FROM `+tableStage+` WHERE plan_id = ? ORDER BY start_date, sort_order, id`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]engine.Stage, 0)
	for rows.Next() {
		var s engine.Stage
		var emp, side, living, social, other string
		if err := rows.Scan(&s.ID, &s.PlanID, &s.StageType, &s.Name, &s.StartDate, &s.EndDate,
			&emp, &side, &living, &social, &other, &s.IncomeGrowthRate, &s.ExpenseGrowthMode,
			&s.ExpenseGrowthRate, &s.WorkRequired, &s.SortOrder, &s.Note); err != nil {
			return nil, err
		}
		var cerr error
		if s.MonthlyEmploymentIncome, cerr = engine.ParseMoney(emp); cerr != nil {
			return nil, cerr
		}
		if s.MonthlySideIncome, cerr = engine.ParseMoney(side); cerr != nil {
			return nil, cerr
		}
		if s.MonthlyLivingExpense, cerr = engine.ParseMoney(living); cerr != nil {
			return nil, cerr
		}
		if s.MonthlySocialInsurance, cerr = engine.ParseMoney(social); cerr != nil {
			return nil, cerr
		}
		if s.MonthlyOtherExpense, cerr = engine.ParseMoney(other); cerr != nil {
			return nil, cerr
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) ReplaceStages(ctx context.Context, planID int64, items []engine.Stage) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+tableStage+` WHERE plan_id = $1`, planID); err != nil {
		return err
	}
	for i, s := range items {
		sortOrder := s.SortOrder
		if sortOrder == 0 {
			sortOrder = (i + 1) * 10
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO `+tableStage+`
			(plan_id, stage_type, name, start_date, end_date, monthly_employment_income, monthly_side_income,
			 monthly_living_expense, monthly_social_insurance, monthly_other_expense, income_growth_rate,
			 expense_growth_mode, expense_growth_rate, work_required, sort_order, note)
			VALUES ($1,$2,$3,$4::date,NULLIF($5,'')::date,$6::numeric,$7::numeric,$8::numeric,$9::numeric,$10::numeric,$11,$12,$13,$14,$15,$16)`,
			planID, s.StageType, s.Name, toDBDate(s.StartDate), toDBDate(s.EndDate),
			s.MonthlyEmploymentIncome.String(), s.MonthlySideIncome.String(), s.MonthlyLivingExpense.String(),
			s.MonthlySocialInsurance.String(), s.MonthlyOtherExpense.String(), s.IncomeGrowthRate,
			s.ExpenseGrowthMode, s.ExpenseGrowthRate, s.WorkRequired, sortOrder, s.Note)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) ListBenefits(ctx context.Context, planID int64) ([]engine.Benefit, error) {
	rows, err := r.query(ctx, `SELECT id, plan_id, benefit_type, name, current_balance::text,
		monthly_contribution::text, employer_contribution::text,
		COALESCE(to_char(vesting_date, 'YYYY-MM'), ''), vesting_percent::float8,
		COALESCE(to_char(available_date, 'YYYY-MM'), ''), COALESCE(available_age, 0),
		payout_mode, payout_amount::text, growth_rate::float8, indexation_rate::float8,
		tax_rate::float8, include_in_fi_principal, source, source_ref,
		COALESCE(to_char(verified_at, 'YYYY-MM-DD'), ''), data_quality, COALESCE(note, '')
		FROM `+tableBenefit+` WHERE plan_id = ? ORDER BY id`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]engine.Benefit, 0)
	for rows.Next() {
		var b engine.Benefit
		var bal, contrib, emp, payout string
		if err := rows.Scan(&b.ID, &b.PlanID, &b.BenefitType, &b.Name, &bal, &contrib, &emp,
			&b.VestingDate, &b.VestingPercent, &b.AvailableDate, &b.AvailableAge, &b.PayoutMode,
			&payout, &b.GrowthRate, &b.IndexationRate, &b.TaxRate, &b.IncludeInFIPrincipal,
			&b.Source, &b.SourceRef, &b.VerifiedAt, &b.DataQuality, &b.Note); err != nil {
			return nil, err
		}
		var cerr error
		if b.CurrentBalance, cerr = engine.ParseMoney(bal); cerr != nil {
			return nil, cerr
		}
		if b.MonthlyContribution, cerr = engine.ParseMoney(contrib); cerr != nil {
			return nil, cerr
		}
		if b.EmployerContribution, cerr = engine.ParseMoney(emp); cerr != nil {
			return nil, cerr
		}
		if b.PayoutAmount, cerr = engine.ParseMoney(payout); cerr != nil {
			return nil, cerr
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *Repository) ReplaceBenefits(ctx context.Context, planID int64, items []engine.Benefit) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+tableBenefit+` WHERE plan_id = $1`, planID); err != nil {
		return err
	}
	for _, b := range items {
		_, err := tx.ExecContext(ctx, `INSERT INTO `+tableBenefit+`
			(plan_id, benefit_type, name, current_balance, monthly_contribution, employer_contribution,
			 vesting_date, vesting_percent, available_date, available_age, payout_mode, payout_amount,
			 growth_rate, indexation_rate, tax_rate, include_in_fi_principal, source, source_ref,
			 verified_at, data_quality, note)
			VALUES ($1,$2,$3,$4::numeric,$5::numeric,$6::numeric,NULLIF($7,'')::date,$8,
			 NULLIF($9,'')::date,NULLIF($10,0),$11,$12::numeric,$13,$14,$15,$16,$17,$18,
			 NULLIF($19,'')::date,$20,$21)`,
			planID, b.BenefitType, b.Name, b.CurrentBalance.String(), b.MonthlyContribution.String(),
			b.EmployerContribution.String(), toDBDate(b.VestingDate), b.VestingPercent, toDBDate(b.AvailableDate), b.AvailableAge,
			b.PayoutMode, b.PayoutAmount.String(), b.GrowthRate, b.IndexationRate, b.TaxRate,
			b.IncludeInFIPrincipal, b.Source, b.SourceRef, toDBDate(b.VerifiedAt), b.DataQuality, b.Note)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) ListEvents(ctx context.Context, planID int64) ([]engine.CashflowEvent, error) {
	rows, err := r.query(ctx, `SELECT id, plan_id, event_type, name, direction, frequency,
		to_char(start_date, 'YYYY-MM'), COALESCE(to_char(end_date, 'YYYY-MM'), ''), amount::text,
		growth_rate::float8, essential, funding_source, linked_goal_id, COALESCE(note, '')
		FROM `+tableEvent+` WHERE plan_id = ? ORDER BY start_date, id`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]engine.CashflowEvent, 0)
	for rows.Next() {
		var ev engine.CashflowEvent
		var amount string
		var goalID sql.NullInt64
		if err := rows.Scan(&ev.ID, &ev.PlanID, &ev.EventType, &ev.Name, &ev.Direction, &ev.Frequency,
			&ev.StartDate, &ev.EndDate, &amount, &ev.GrowthRate, &ev.Essential, &ev.FundingSource,
			&goalID, &ev.Note); err != nil {
			return nil, err
		}
		var cerr error
		if ev.Amount, cerr = engine.ParseMoney(amount); cerr != nil {
			return nil, cerr
		}
		if goalID.Valid {
			v := goalID.Int64
			ev.LinkedGoalID = &v
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (r *Repository) ReplaceEvents(ctx context.Context, planID int64, items []engine.CashflowEvent) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+tableEvent+` WHERE plan_id = $1`, planID); err != nil {
		return err
	}
	for _, ev := range items {
		_, err := tx.ExecContext(ctx, `INSERT INTO `+tableEvent+`
			(plan_id, event_type, name, direction, frequency, start_date, end_date, amount, growth_rate,
			 essential, funding_source, linked_goal_id, note)
			VALUES ($1,$2,$3,$4,$5,$6::date,NULLIF($7,'')::date,$8::numeric,$9,$10,$11,$12,$13)`,
			planID, ev.EventType, ev.Name, ev.Direction, ev.Frequency, toDBDate(ev.StartDate), toDBDate(ev.EndDate),
			ev.Amount.String(), ev.GrowthRate, ev.Essential, ev.FundingSource, ev.LinkedGoalID, ev.Note)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) ListAssetLinks(ctx context.Context, planID int64) ([]engine.AssetLink, error) {
	rows, err := r.query(ctx, `SELECT id, plan_id, account_kind, account_id, share_percent::float8,
		liquidity_class, include_in_retirement_principal, asset_class, override_value::text,
		currency, COALESCE(note, '') FROM `+tableAssetLink+` WHERE plan_id = ? ORDER BY id`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]engine.AssetLink, 0)
	for rows.Next() {
		var l engine.AssetLink
		var override sql.NullString
		if err := rows.Scan(&l.ID, &l.PlanID, &l.AccountKind, &l.AccountID, &l.SharePercent,
			&l.LiquidityClass, &l.IncludeInRetirementPrincipal, &l.AssetClass, &override,
			&l.Currency, &l.Note); err != nil {
			return nil, err
		}
		if override.Valid {
			v, cerr := engine.ParseMoney(override.String)
			if cerr != nil {
				return nil, cerr
			}
			l.OverrideValue = &v
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *Repository) ReplaceAssetLinks(ctx context.Context, planID int64, items []engine.AssetLink) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+tableAssetLink+` WHERE plan_id = $1`, planID); err != nil {
		return err
	}
	for _, l := range items {
		var override any
		if l.OverrideValue != nil {
			override = l.OverrideValue.String()
		}
		if strings.TrimSpace(l.Currency) == "" {
			l.Currency = "CNY"
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO `+tableAssetLink+`
			(plan_id, account_kind, account_id, share_percent, liquidity_class,
			 include_in_retirement_principal, asset_class, override_value, currency, note)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8::numeric,$9,$10)`,
			planID, l.AccountKind, l.AccountID, l.SharePercent, l.LiquidityClass,
			l.IncludeInRetirementPrincipal, l.AssetClass, override, l.Currency, l.Note)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) ListLiabilities(ctx context.Context, planID int64) ([]engine.Liability, error) {
	rows, err := r.query(ctx, `SELECT id, plan_id, name, balance::text, monthly_payment::text,
		interest_rate::float8, COALESCE(to_char(end_date, 'YYYY-MM'), ''), COALESCE(note, '')
		FROM `+tableLiability+` WHERE plan_id = ? ORDER BY id`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]engine.Liability, 0)
	for rows.Next() {
		var l engine.Liability
		var balance, payment string
		if err := rows.Scan(&l.ID, &l.PlanID, &l.Name, &balance, &payment, &l.InterestRate, &l.EndDate, &l.Note); err != nil {
			return nil, err
		}
		var cerr error
		if l.Balance, cerr = engine.ParseMoney(balance); cerr != nil {
			return nil, cerr
		}
		if l.MonthlyPayment, cerr = engine.ParseMoney(payment); cerr != nil {
			return nil, cerr
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *Repository) ReplaceLiabilities(ctx context.Context, planID int64, items []engine.Liability) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+tableLiability+` WHERE plan_id = $1`, planID); err != nil {
		return err
	}
	for _, l := range items {
		_, err := tx.ExecContext(ctx, `INSERT INTO `+tableLiability+`
			(plan_id, name, balance, monthly_payment, interest_rate, end_date, note)
			VALUES ($1,$2,$3::numeric,$4::numeric,$5,NULLIF($6,'')::date,$7)`,
			planID, l.Name, l.Balance.String(), l.MonthlyPayment.String(), l.InterestRate, toDBDate(l.EndDate), l.Note)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) ListScenarios(ctx context.Context, planID int64) ([]engine.Scenario, error) {
	rows, err := r.query(ctx, `SELECT id, plan_id, code, name, COALESCE(return_assumptions::text, '{}'),
		inflation_rate, income_haircut::float8, expense_multiplier::float8, partner_income_mode,
		market_shock_percent::float8, COALESCE(to_char(shock_date, 'YYYY-MM'), ''),
		shock_at_retirement_month, recovery_years::float8, COALESCE(overrides::text, '{}'), is_builtin
		FROM `+tableScenario+` WHERE plan_id = ? ORDER BY code`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]engine.Scenario, 0)
	for rows.Next() {
		var sc engine.Scenario
		var returnsRaw, overridesRaw string
		var inflation sql.NullFloat64
		var shockOffset sql.NullInt64
		if err := rows.Scan(&sc.ID, &sc.PlanID, &sc.Code, &sc.Name, &returnsRaw, &inflation,
			&sc.IncomeHaircut, &sc.ExpenseMultiplier, &sc.PartnerIncomeMode, &sc.MarketShockPercent,
			&sc.ShockDate, &shockOffset, &sc.RecoveryYears, &overridesRaw, &sc.IsBuiltin); err != nil {
			return nil, err
		}
		if inflation.Valid {
			v := inflation.Float64
			sc.InflationRate = &v
		}
		if shockOffset.Valid {
			v := int(shockOffset.Int64)
			sc.ShockAtRetirementMonth = &v
		}
		if err := json.Unmarshal([]byte(returnsRaw), &sc.ReturnAssumptions); err != nil {
			return nil, err
		}
		if sc.ReturnAssumptions == nil {
			sc.ReturnAssumptions = map[string]float64{}
		}
		if err := json.Unmarshal([]byte(overridesRaw), &sc.Overrides); err != nil {
			return nil, err
		}
		if sc.Overrides == nil {
			sc.Overrides = map[string]any{}
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (r *Repository) ReplaceScenarios(ctx context.Context, planID int64, items []engine.Scenario) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+tableScenario+` WHERE plan_id = $1`, planID); err != nil {
		return err
	}
	for _, sc := range items {
		returnsRaw, err := json.Marshal(sc.ReturnAssumptions)
		if err != nil {
			return err
		}
		if sc.ReturnAssumptions == nil {
			returnsRaw = []byte("{}")
		}
		overridesRaw, err := json.Marshal(sc.Overrides)
		if err != nil {
			return err
		}
		if sc.Overrides == nil {
			overridesRaw = []byte("{}")
		}
		var inflation any
		if sc.InflationRate != nil {
			inflation = *sc.InflationRate
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO `+tableScenario+`
			(plan_id, code, name, return_assumptions, inflation_rate, income_haircut, expense_multiplier,
			 partner_income_mode, market_shock_percent, shock_date, shock_at_retirement_month,
			 recovery_years, overrides, is_builtin)
			VALUES ($1,$2,$3,$4::jsonb,$5,$6,$7,$8,$9,NULLIF($10,'')::date,$11,$12,$13::jsonb,$14)`,
			planID, sc.Code, sc.Name, string(returnsRaw), inflation, sc.IncomeHaircut,
			sc.ExpenseMultiplier, sc.PartnerIncomeMode, sc.MarketShockPercent, toDBDate(sc.ShockDate),
			sc.ShockAtRetirementMonth, sc.RecoveryYears, string(overridesRaw), sc.IsBuiltin)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) InsertScenario(ctx context.Context, planID int64, sc engine.Scenario) (int64, error) {
	returnsRaw, _ := json.Marshal(sc.ReturnAssumptions)
	if len(returnsRaw) == 0 || string(returnsRaw) == "null" {
		returnsRaw = []byte("{}")
	}
	overridesRaw, _ := json.Marshal(sc.Overrides)
	if len(overridesRaw) == 0 || string(overridesRaw) == "null" {
		overridesRaw = []byte("{}")
	}
	var inflation any
	if sc.InflationRate != nil {
		inflation = *sc.InflationRate
	}
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableScenario+`
		(plan_id, code, name, return_assumptions, inflation_rate, income_haircut, expense_multiplier,
		 partner_income_mode, market_shock_percent, shock_date, shock_at_retirement_month,
		 recovery_years, overrides, is_builtin)
		VALUES (?, ?, ?, ?::jsonb, ?, ?, ?, ?, ?, NULLIF(?, '')::date, ?, ?, ?::jsonb, ?) RETURNING id`,
		planID, sc.Code, sc.Name, string(returnsRaw), inflation, sc.IncomeHaircut,
		sc.ExpenseMultiplier, sc.PartnerIncomeMode, sc.MarketShockPercent, toDBDate(sc.ShockDate),
		sc.ShockAtRetirementMonth, sc.RecoveryYears, string(overridesRaw), sc.IsBuiltin).Scan(&id)
	return id, err
}

// AccountShareUsage 返回某账户被其他退休方案与 Goals 已占用份额（0..1+）。
// 规则：Goals 的 share_percent 为 0-100 百分数；退休 link 的 share_percent 为 0-1 小数。
func (r *Repository) AccountShareUsage(ctx context.Context, excludePlanID int64, kind, accountID string) (float64, error) {
	var usage float64
	err := r.queryRow(ctx, `SELECT
		COALESCE((SELECT SUM(g.share_percent) / 100.0
			FROM zzz_goal_account_share g
			JOIN zzz_goal gl ON gl.id = g.goal_id AND gl.deleted = false
			WHERE g.account_kind = ? AND g.account_id = ?), 0)
		+
		COALESCE((SELECT SUM(l.share_percent)
			FROM `+tableAssetLink+` l
			JOIN `+tablePlan+` p ON p.id = l.plan_id AND p.deleted = false
			WHERE l.account_kind = ? AND l.account_id = ? AND l.plan_id <> ?), 0)`,
		kind, accountID, kind, accountID, excludePlanID).Scan(&usage)
	return usage, err
}

func (r *Repository) InsertRun(ctx context.Context, run *RunView) (int64, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableRun+`
		(plan_id, scenario_id, scenario_code, engine_version, input_hash, assumption_hash,
		 input_snapshot, source_snapshot, result_summary, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?::jsonb, ?::jsonb, ?::jsonb, ?) RETURNING id`,
		run.PlanID, run.ScenarioID, run.ScenarioCode, run.EngineVersion, run.InputHash,
		run.AssumptionHash, nullableJSON(run.InputSnapshot), nullableJSON(run.SourceSnapshot),
		nullableJSON(run.ResultSummary), run.CreatedBy).Scan(&id)
	return id, err
}

func nullableJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "{}"
	}
	return string(raw)
}

func (r *Repository) ListRuns(ctx context.Context, planID int64, limit int) ([]RunView, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.query(ctx, `SELECT id, plan_id, scenario_id, scenario_code, engine_version,
		input_hash, COALESCE(assumption_hash, ''), COALESCE(input_snapshot::text, '{}'),
		COALESCE(source_snapshot::text, '{}'), COALESCE(result_summary::text, '{}'),
		COALESCE(created_by, ''), created_at
		FROM `+tableRun+` WHERE plan_id = ? ORDER BY created_at DESC, id DESC LIMIT ?`, planID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RunView, 0)
	for rows.Next() {
		v, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

func (r *Repository) GetRun(ctx context.Context, planID, runID int64) (*RunView, error) {
	return scanRun(r.queryRow(ctx, `SELECT id, plan_id, scenario_id, scenario_code, engine_version,
		input_hash, COALESCE(assumption_hash, ''), COALESCE(input_snapshot::text, '{}'),
		COALESCE(source_snapshot::text, '{}'), COALESCE(result_summary::text, '{}'),
		COALESCE(created_by, ''), created_at
		FROM `+tableRun+` WHERE plan_id = ? AND id = ?`, planID, runID))
}

func scanRun(row rowScanner) (*RunView, error) {
	var v RunView
	var scenarioID sql.NullInt64
	var inputRaw, sourceRaw, resultRaw string
	if err := row.Scan(&v.ID, &v.PlanID, &scenarioID, &v.ScenarioCode, &v.EngineVersion,
		&v.InputHash, &v.AssumptionHash, &inputRaw, &sourceRaw, &resultRaw, &v.CreatedBy, &v.CreatedAt); err != nil {
		return nil, err
	}
	if scenarioID.Valid {
		x := scenarioID.Int64
		v.ScenarioID = &x
	}
	v.InputSnapshot = json.RawMessage(inputRaw)
	v.SourceSnapshot = json.RawMessage(sourceRaw)
	v.ResultSummary = json.RawMessage(resultRaw)
	return &v, nil
}

func (r *Repository) PlanCount(ctx context.Context) (int, error) {
	var n int
	err := r.queryRow(ctx, `SELECT COUNT(*) FROM `+tablePlan+` WHERE deleted = false`).Scan(&n)
	return n, err
}

var _ = fmt.Sprintf
