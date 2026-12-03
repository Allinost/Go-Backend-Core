package asset

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math/big"
	"time"
)

func (s *Service) AnnualReport(ctx context.Context, year int, subjectID *int64) (*AnnualReport, error) {
	if year <= 0 {
		year = time.Now().Year()
	}
	from := time.Date(year, 1, 1, 0, 0, 0, 0, time.Local)
	to := from.AddDate(1, 0, 0)
	subject := int64(0)
	if subjectID != nil {
		subject = *subjectID
	}
	monthly, err := s.repo.MonthlyIncomeExpense(ctx, from, to, subject)
	if err != nil {
		return nil, err
	}
	categories, err := s.repo.AnnualCategoryTotals(ctx, from, to, subject)
	if err != nil {
		return nil, err
	}
	report := &AnnualReport{Year: year, SubjectID: subjectID, Months: make([]ReportMonth, 0, 12), Categories: categories}
	totalIncome := new(big.Rat)
	totalExpense := new(big.Rat)
	for i := 1; i <= 12; i++ {
		key := fmt.Sprintf("%04d-%02d", year, i)
		pair := monthly[key]
		income := pair[0]
		expense := pair[1]
		if income == "" {
			income = "0.0000"
		}
		if expense == "" {
			expense = "0.0000"
		}
		incomeRat := mustMoney(income)
		expenseRat := mustMoney(expense)
		totalIncome.Add(totalIncome, incomeRat)
		totalExpense.Add(totalExpense, expenseRat)
		report.Months = append(report.Months, ReportMonth{
			Month: key, Income: normalizeMoney(incomeRat), Expense: normalizeMoney(expenseRat),
			Net: normalizeMoney(new(big.Rat).Sub(incomeRat, expenseRat)),
		})
	}
	report.Income = normalizeMoney(totalIncome)
	report.Expense = normalizeMoney(totalExpense)
	report.Net = normalizeMoney(new(big.Rat).Sub(totalIncome, totalExpense))
	return report, nil
}

func (s *Service) TaxExportCSV(ctx context.Context, year int, subjectID *int64) ([]byte, error) {
	if year <= 0 {
		year = time.Now().Year()
	}
	from := time.Date(year, 1, 1, 0, 0, 0, 0, time.Local)
	to := from.AddDate(1, 0, 0)
	subject := int64(0)
	if subjectID != nil {
		subject = *subjectID
	}
	rows, err := s.repo.TaxRows(ctx, from, to, subject)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"日期", "类型", "分类", "商户", "金额CNY", "币种", "来源", "备注"})
	for _, row := range rows {
		_ = w.Write([]string{
			row.OccurredAt.Format("2006-01-02"), row.EntryType, row.Category, row.Vendor,
			row.AmountCNY, row.Currency, row.Source, row.Note,
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *Service) ArchiveAnnualReport(ctx context.Context, req *ArchiveReportReq, actor string) (*FinanceArchive, error) {
	report, err := s.AnnualReport(ctx, req.Year, req.SubjectID)
	if err != nil {
		return nil, err
	}
	summary, err := json.Marshal(report)
	if err != nil {
		return nil, err
	}
	return s.repo.CreateArchive(ctx, &FinanceArchive{
		Year: report.Year, SubjectID: req.SubjectID, Scope: "annual", Summary: summary,
		RowCount: len(report.Categories), CreatedBy: actor,
	})
}

func (s *Service) ListArchives(ctx context.Context, year int, subjectID *int64) ([]FinanceArchive, error) {
	subject := int64(0)
	if subjectID != nil {
		subject = *subjectID
	}
	return s.repo.ListArchives(ctx, year, subject)
}
