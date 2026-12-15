package asset

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type fakeFoodBridge struct {
	calls []struct {
		cardID int64
		typ    string
		amount float64
		note   string
	}
	err error
}

func (f *fakeFoodBridge) AddStoredValueTxnByID(_ context.Context, cardID int64, txnType string, amount float64, note string) error {
	f.calls = append(f.calls, struct {
		cardID int64
		typ    string
		amount float64
		note   string
	}{cardID: cardID, typ: txnType, amount: amount, note: note})
	return f.err
}

// TestItemCurrencyFundingAndFoodBridgePostgres 覆盖 028/029/030 新功能：
// 条目币种、续费科目规则、开销来源校验、储值充值消费、美食储值卡联动。
func TestItemCurrencyFundingAndFoodBridgePostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGAssetService(t)

	// 账户作为付款来源
	bank, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "储值付款银行", AccountType: AccountBankCard, Currency: "CNY"}, "tester")
	require.NoError(t, err)

	// 条目币种与储值充值/消费
	usdAmount, usdBalance := 100.0, 100.0
	stored, err := svc.CreateItem(ctx, &CreateItemReq{
		Name: "美元储值", ItemType: ItemStoredValue, Currency: "USD",
		FundingType: "account", FundingID: &bank.ID,
		Amount: &usdAmount, Balance: &usdBalance,
	}, "tester")
	require.NoError(t, err)
	require.Equal(t, "USD", stored.Currency)
	require.Equal(t, "account", stored.FundingType)
	require.NotNil(t, stored.FundingID)

	updated, err := svc.AddItemStoredValueTxn(ctx, stored.ID, &AssetStoredValueTxnReq{TxnType: "recharge", Amount: 50}, "tester")
	require.NoError(t, err)
	require.InDelta(t, 150, updated.Balance, 1e-6)
	updated, err = svc.AddItemStoredValueTxn(ctx, stored.ID, &AssetStoredValueTxnReq{TxnType: "consume", Amount: 30}, "tester")
	require.NoError(t, err)
	require.InDelta(t, 120, updated.Balance, 1e-6)
	_, err = svc.AddItemStoredValueTxn(ctx, stored.ID, &AssetStoredValueTxnReq{TxnType: "consume", Amount: 999}, "tester")
	require.Error(t, err)

	// 续费强制不计资产，且默认周期为 monthly
	renewalAmount := 30.0
	includeAssets := true
	renewal, err := svc.CreateItem(ctx, &CreateItemReq{
		Name: "视频会员", ItemType: ItemRenewal, Currency: "CNY",
		Amount: &renewalAmount, IncludeInAssets: &includeAssets,
		FundingType: "asset_item", FundingID: &stored.ID,
	}, "tester")
	require.NoError(t, err)
	require.False(t, renewal.IncludeInAssets)
	require.Equal(t, "monthly", renewal.Cycle)

	// 非法开销来源应拒绝
	badType := "unknown"
	badID := int64(999999)
	_, err = svc.CreateItem(ctx, &CreateItemReq{Name: "非法来源", ItemType: ItemFixed, FundingType: badType, FundingID: &badID}, "tester")
	require.Error(t, err)
	var ae *AssetError
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrParam, ae.Code)

	// 关联美食储值卡：名称/币种/余额取卡快照，操作走美食桥接
	var merchantID, cardID int64
	err = repo.queryRow(ctx, `INSERT INTO zzz_food_merchant (name, category) VALUES ('测试美食店', '面食') RETURNING id`).Scan(&merchantID)
	require.NoError(t, err)
	err = repo.queryRow(ctx, `INSERT INTO zzz_food_stored_value (merchant_id, card_name, balance, principal, bonus, currency)
		VALUES (?, '美食储值卡', 88, 80, 8, 'CNY') RETURNING id`, merchantID).Scan(&cardID)
	require.NoError(t, err)

	cardItem, err := svc.CreateItem(ctx, &CreateItemReq{Name: "忽略名称", ItemType: ItemFixed, FoodCardID: &cardID}, "tester")
	require.NoError(t, err)
	require.Equal(t, ItemStoredValue, cardItem.ItemType)
	require.Equal(t, "美食储值卡", cardItem.Name)
	require.Equal(t, "测试美食店", cardItem.Vendor)
	require.Equal(t, "CNY", cardItem.Currency)
	require.InDelta(t, 88, cardItem.Balance, 1e-6)
	require.InDelta(t, 80, cardItem.Amount, 1e-6)
	require.NotNil(t, cardItem.FoodCardID)

	bridge := &fakeFoodBridge{}
	svc.SetFoodBridge(bridge)
	_, err = svc.AddItemStoredValueTxn(ctx, cardItem.ID, &AssetStoredValueTxnReq{TxnType: "consume", Amount: 12, Note: "吃面"}, "tester")
	require.NoError(t, err)
	require.Len(t, bridge.calls, 1)
	require.Equal(t, cardID, bridge.calls[0].cardID)
	require.Equal(t, "consume", bridge.calls[0].typ)
	require.InDelta(t, 12, bridge.calls[0].amount, 1e-6)
	require.Equal(t, "吃面", bridge.calls[0].note)

	// 未设置桥接时，关联卡条目操作应给出明确错误而不是改本地余额
	svc2 := NewService(repo)
	_, err = svc2.AddItemStoredValueTxn(ctx, cardItem.ID, &AssetStoredValueTxnReq{TxnType: "consume", Amount: 1}, "tester")
	require.Error(t, err)
}
