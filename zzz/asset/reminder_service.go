package asset

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"
)

func (s *Service) ListReminders(ctx context.Context, req *ListRemindersReq) ([]Reminder, error) {
	return s.repo.ListReminders(ctx, req)
}

func (s *Service) MarkReminderRead(ctx context.Context, id int64) error {
	if err := s.repo.MarkReminderRead(ctx, id); err != nil {
		if isNotFound(err) {
			return newErr(ErrReminderNotFound)
		}
		return err
	}
	return nil
}

// ScanReminders 生成信用卡与预算提醒，按 dedup_key 幂等。
func (s *Service) ScanReminders(ctx context.Context) (*ReminderScanResult, error) {
	result := &ReminderScanResult{}
	accounts, err := s.repo.ListAccounts(ctx, &ListAccountsReq{})
	if err != nil {
		return nil, err
	}
	today := startOfDay(time.Now())
	for _, acc := range accounts {
		if acc.Deleted || acc.AccountType != AccountCreditCard {
			continue
		}
		if acc.BillDay != nil {
			if err := s.createCardReminder(ctx, result, acc, ReminderKindCreditBill, *acc.BillDay, today); err != nil {
				return result, err
			}
		}
		if acc.RepayDay != nil {
			if err := s.createCardReminder(ctx, result, acc, ReminderKindCreditRepay, *acc.RepayDay, today); err != nil {
				return result, err
			}
		}
	}

	progress, err := s.BudgetProgress(ctx, &BudgetProgressReq{
		PeriodType: BudgetPeriodMonth, PeriodKey: currentPeriodKey(BudgetPeriodMonth),
	})
	if err != nil {
		return result, err
	}
	for _, p := range progress {
		usage, _ := strconv.ParseFloat(p.UsagePercent, 64)
		if !p.Exceeded && usage < 90 {
			continue
		}
		priority := 60
		if p.Exceeded {
			priority = 30
		}
		payload, _ := json.Marshal(map[string]any{
			"budget_id": p.BudgetID, "spent": p.Spent, "budget": p.Budget, "usage": p.UsagePercent,
		})
		reminder := &Reminder{
			Kind: ReminderKindBudget, RefType: "budget", RefID: &p.BudgetID,
			Title:    fmt.Sprintf("预算提醒：%s", p.Name),
			Content:  fmt.Sprintf("%s 已用 %s / %s（%s%%）", p.CategoryName, p.Spent, p.Budget, p.UsagePercent),
			Priority: priority, Channel: "inapp",
			DedupKey: fmt.Sprintf("budget:%d:%s", p.BudgetID, p.PeriodKey), Payload: payload,
		}
		created, err := s.repo.CreateReminderIfAbsent(ctx, reminder)
		if err != nil {
			return result, err
		}
		if created {
			result.Created++
			s.emitReminderCreated(ctx, reminder)
		} else {
			result.Skipped++
		}
	}

	premiums, err := s.repo.ListDuePremiums(ctx, today.AddDate(0, 0, 30))
	if err != nil {
		return result, err
	}
	for _, p := range premiums {
		due := startOfDay(p.DueDate)
		days := int(due.Sub(today).Hours() / 24)
		priority := 15
		content := fmt.Sprintf("%s 第 %d 期保费 %s %s，%s 到期", p.PolicyName, p.PeriodNo, p.Amount, p.Currency, due.Format("2006-01-02"))
		if days < 0 {
			priority = 5
			content += "（已逾期）"
		}
		payload, _ := json.Marshal(map[string]any{
			"premium_id": p.ID, "policy_id": p.PolicyID, "due_date": due.Format("2006-01-02"), "days": days,
		})
		reminder := &Reminder{
			Kind: ReminderKindInsurance, RefType: "premium", RefID: &p.ID,
			Title: fmt.Sprintf("保费提醒：%s", p.PolicyName), Content: content, DueDate: &due,
			Priority: priority, Channel: "inapp",
			DedupKey: fmt.Sprintf("insurance_premium:%d", p.ID), Payload: payload,
		}
		created, err := s.repo.CreateReminderIfAbsent(ctx, reminder)
		if err != nil {
			return result, err
		}
		if created {
			result.Created++
			s.emitReminderCreated(ctx, reminder)
		} else {
			result.Skipped++
		}
	}
	return result, nil
}

func (s *Service) emitReminderCreated(ctx context.Context, reminder *Reminder) {
	s.emitEvent(ctx, EventReminderCreated, "reminder", fmt.Sprint(reminder.ID), reminder)
}

func (s *Service) createCardReminder(ctx context.Context, result *ReminderScanResult, acc Account, kind string, day int, today time.Time) error {
	target := nextDayOfMonth(day, today)
	days := int(target.Sub(today).Hours() / 24)
	if days < 0 || days > 7 {
		return nil
	}
	label := "账单日"
	priority := 50
	if kind == ReminderKindCreditRepay {
		label = "还款日"
		priority = 20
	}
	payload, _ := json.Marshal(map[string]any{
		"account_id": acc.ID, "account_name": acc.Name, "due_date": target.Format("2006-01-02"), "days": days,
	})
	reminder := &Reminder{
		Kind: kind, SubjectID: acc.SubjectID, RefType: "account", RefID: &acc.ID,
		Title:   fmt.Sprintf("%s %s：%s", acc.Name, label, target.Format("01-02")),
		Content: fmt.Sprintf("%s 的%s在 %d 天后（%s）", acc.Name, label, days, target.Format("2006-01-02")),
		DueDate: &target, Priority: priority, Channel: "inapp",
		DedupKey: fmt.Sprintf("%s:%d:%s", kind, acc.ID, target.Format("2006-01-02")), Payload: payload,
	}
	created, err := s.repo.CreateReminderIfAbsent(ctx, reminder)
	if err != nil {
		return err
	}
	if created {
		result.Created++
		s.emitReminderCreated(ctx, reminder)
	} else {
		result.Skipped++
	}
	return nil
}

func nextDayOfMonth(day int, from time.Time) time.Time {
	if day < 1 {
		day = 1
	}
	if day > 31 {
		day = 31
	}
	year, month, _ := from.Date()
	for i := 0; i < 2; i++ {
		last := time.Date(year, month+time.Month(i)+1, 0, 0, 0, 0, 0, from.Location()).Day()
		d := day
		if d > last {
			d = last
		}
		target := time.Date(year, month+time.Month(i), d, 0, 0, 0, 0, from.Location())
		if !target.Before(startOfDay(from)) {
			return target
		}
	}
	return startOfDay(from)
}
