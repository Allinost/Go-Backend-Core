package asset

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestInsuranceAndReminderPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)
	today := time.Now().Format("2006-01-02")

	bank, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "保费测试银行卡", AccountType: AccountBankCard, Currency: "CNY"}, "tester")
	require.NoError(t, err)
	card, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "提醒测试信用卡", AccountType: AccountCreditCard, BillDay: intPtr(time.Now().Day()), RepayDay: intPtr(time.Now().Day()),
	}, "tester")
	require.NoError(t, err)
	require.NotNil(t, card.BillDay)

	policy, err := svc.CreateInsurancePolicy(ctx, &CreateInsurancePolicyReq{
		Name: "测试重疾险", Insurer: "测试保险", PremiumAmount: "100", CoverageAmount: "100000",
		Currency: "CNY", PaymentFrequency: "monthly", StartDate: today, NextPaymentDate: today,
	}, "tester")
	require.NoError(t, err)
	insured, err := svc.AddInsured(ctx, policy.ID, &AddInsuredReq{Name: "张三", Relation: "本人"})
	require.NoError(t, err)
	require.NotZero(t, insured.ID)

	premiums, err := svc.GeneratePremiums(ctx, policy.ID, &GeneratePremiumsReq{Count: 3, StartDate: today})
	require.NoError(t, err)
	require.Len(t, premiums, 3)

	// 提醒扫描：信用卡账单/还款 + 保险保费。
	result, err := svc.ScanReminders(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, result.Created, 3)
	reminders, err := svc.ListReminders(ctx, &ListRemindersReq{})
	require.NoError(t, err)
	require.NotEmpty(t, reminders)
	require.NoError(t, svc.MarkReminderRead(ctx, reminders[0].ID))

	// 缴费生成复式凭证并更新账户余额。
	journal, err := svc.PayPremium(ctx, premiums[0].ID, &PayPremiumReq{AccountID: bank.ID, PaidDate: today}, "tester")
	require.NoError(t, err)
	require.Equal(t, "insurance", journal.Source)
	gotBank, err := svc.GetAccount(ctx, bank.ID)
	require.NoError(t, err)
	require.InDelta(t, -100, gotBank.Balance, 1e-9)
	_, err = svc.PayPremium(ctx, premiums[0].ID, &PayPremiumReq{AccountID: bank.ID}, "tester")
	require.Error(t, err)

	require.NoError(t, svc.RemoveInsured(ctx, policy.ID, insured.ID))
	require.NoError(t, svc.DeleteInsurancePolicy(ctx, policy.ID))
}

func intPtr(v int) *int { return &v }
