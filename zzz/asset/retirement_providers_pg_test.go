package asset

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	ret "github.com/Allinost/go-backend-core/zzz/retirement"
	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

func TestAssetRetirementProvidersPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGAssetService(t)
	providers := newAssetRetirementProviders(repo, svc, nil, nil)
	scope := ret.AccessScope{UserID: 1, All: true}
	today := time.Now().Format("2006-01-02")

	// 账本支出基线：已过账 expense 凭证正数金额、1 个月总额/均值/中位数，验证 SQL 与 MulDiv(1,1) 精度。
	bank, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "退休基线银行", AccountType: AccountBankCard, Currency: "CNY"}, "tester")
	require.NoError(t, err)
	expenseAcc, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "退休基线费用", AccountType: AccountExpense, Currency: "CNY"}, "tester")
	require.NoError(t, err)
	_, err = svc.CreateJournal(ctx, &CreateJournalReq{
		EntryType: JournalTypeExpense, OccurredAt: today, Note: "退休基线支出",
		Postings: []PostingReq{
			{AccountID: bank.ID, Amount: "-4000"},
			{AccountID: expenseAcc.ID, Amount: "4000"},
		},
	}, "tester")
	require.NoError(t, err)

	spending, err := providers.SpendingBaseline(ctx, nil, 1, scope)
	require.NoError(t, err)
	require.Equal(t, 1, spending.Months)
	require.Equal(t, 1, spending.CoveredMonths)
	require.Equal(t, "4000.0000", spending.TotalExpense.String())
	require.Equal(t, "4000.0000", spending.MonthlyAverage.String())
	require.Equal(t, "4000.0000", spending.MonthlyMedian.String())
	require.Equal(t, "4000.0000", spending.MonthlyP75.String())

	// 保险保费注入：月缴 600 => 年化 7200.0000。
	_, err = svc.CreateInsurancePolicy(ctx, &CreateInsurancePolicyReq{
		Name: "退休基线医疗险", PremiumAmount: "600", CoverageAmount: "100000", Currency: "CNY",
		PaymentFrequency: "monthly", StartDate: today, EndDate: "2027-12-31", NextPaymentDate: today, Status: "active",
	}, "tester")
	require.NoError(t, err)
	insurance, err := providers.InsuranceSnapshot(ctx, nil, scope)
	require.NoError(t, err)
	require.Equal(t, 1, insurance.PolicyCount)
	require.Equal(t, "7200.0000", insurance.AnnualPremiums.String())
	require.Len(t, insurance.Premiums, 1)
	require.Equal(t, "600.0000", insurance.Premiums[0].Amount.String())
	require.Equal(t, "monthly", insurance.Premiums[0].Frequency)

	// 真实账户汇率折算与缺汇率标记。
	require.NoError(t, svc.UpsertFxRate(ctx, &UpsertFxRateReq{Currency: "USD", RateToCNY: 7.2, RateDate: today}))
	usdBalance := 1000.0
	usdAcc, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "退休美元账户", AccountType: AccountBankCard, Currency: "USD", Balance: &usdBalance,
	}, "tester")
	require.NoError(t, err)
	missingFxBalance := 100.0
	missingFxAcc, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "退休缺汇率账户", AccountType: AccountBankCard, Currency: "ZZZ", Balance: &missingFxBalance,
	}, "tester")
	require.NoError(t, err)

	links := []engine.AssetLink{
		{AccountKind: "asset", AccountID: strconv.FormatInt(usdAcc.ID, 10), SharePercent: 1, AssetClass: engine.AssetCash, Currency: "USD"},
		{AccountKind: "asset", AccountID: strconv.FormatInt(missingFxAcc.ID, 10), SharePercent: 1, AssetClass: engine.AssetCash, Currency: "ZZZ"},
		{AccountKind: "asset", AccountID: "999999", SharePercent: 1, AssetClass: engine.AssetCash, Currency: "CNY"},
	}
	resolved, gaps, warnings, err := providers.ResolveAccounts(ctx, links, nil, scope)
	require.NoError(t, err)
	require.Empty(t, gaps)
	require.NotEmpty(t, warnings)
	require.Len(t, resolved, 3)
	require.True(t, resolved[0].Exists)
	require.False(t, resolved[0].MissingFX)
	require.Equal(t, "7200.0000", resolved[0].ValueCNY.String())
	require.True(t, resolved[1].Exists)
	require.True(t, resolved[1].MissingFX)
	require.Equal(t, engine.Money(0), resolved[1].ValueCNY)
	require.False(t, resolved[2].Exists)

	// Goals 无服务时返回非 nil 空数组，避免前端渲染空指针。
	goals, err := providers.GoalsSnapshot(ctx, nil, scope)
	require.NoError(t, err)
	require.NotNil(t, goals)
	require.NotNil(t, goals.Goals)
	require.Empty(t, goals.Goals)
}
