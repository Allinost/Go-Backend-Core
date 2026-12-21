package food

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUpdateStoredValueSyncsTxnAssetAndStatusPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGFoodService(t)
	merchant, err := svc.CreateMerchant(ctx, &CreateMerchantReq{Name: "储值卡测试店"}, "tester")
	require.NoError(t, err)

	// 非法 status 在创建时被拒绝
	_, err = svc.CreateStoredValue(ctx, &CreateStoredValueReq{
		MerchantID: merchant.ID, CardName: "坏状态卡", Balance: floatPtr(100), Principal: floatPtr(100),
		Status: "disabled",
	}, "tester")
	var fe *FoodError
	require.ErrorAs(t, err, &fe)
	require.Equal(t, ErrParam, fe.Code)

	card, err := svc.CreateStoredValue(ctx, &CreateStoredValueReq{
		MerchantID: merchant.ID, CardName: "面馆储值卡", Balance: floatPtr(100),
		Principal: floatPtr(100), Bonus: floatPtr(0), Status: "active",
	}, "tester")
	require.NoError(t, err)
	var assetItemID int64
	require.NoError(t, repo.queryRow(ctx,
		`INSERT INTO zzz_asset_item (name, item_type, balance, food_card_id) VALUES ('关联储值资产', 'stored_value', 100, ?) RETURNING id`,
		card.ID).Scan(&assetItemID))

	assetBalance := func() float64 {
		var b float64
		require.NoError(t, repo.queryRow(ctx, `SELECT balance FROM zzz_asset_item WHERE id = ?`, assetItemID).Scan(&b))
		return b
	}
	txnCount := func() int {
		var n int
		require.NoError(t, repo.queryRow(ctx, `SELECT COUNT(*) FROM zzz_food_stored_value_txn WHERE card_id = ?`, card.ID).Scan(&n))
		return n
	}

	// 直接 PUT 修改余额：同事务写 adjust 流水并同步资产条目
	newBalance := 130.5
	newNote := "余额修正"
	updated, err := svc.UpdateStoredValue(ctx, card.ID, &UpdateStoredValueReq{
		Balance: &newBalance, Note: &newNote,
	}, "tester")
	require.NoError(t, err)
	require.InDelta(t, 130.5, updated.Balance, 1e-6)
	require.Equal(t, "余额修正", updated.Note)
	require.InDelta(t, 130.5, assetBalance(), 1e-6)
	require.Equal(t, 1, txnCount())
	txns, err := svc.ListStoredValueTxns(ctx, card.ID, 10)
	require.NoError(t, err)
	require.Len(t, txns, 1)
	require.Equal(t, StoredTxnAdjust, txns[0].TxnType)
	require.InDelta(t, 30.5, txns[0].Amount, 1e-6)
	require.InDelta(t, 130.5, txns[0].BalanceAfter, 1e-6)

	// 下调余额：adjust 为负差额，资产同步
	lowerBalance := 110.5
	updated, err = svc.UpdateStoredValue(ctx, card.ID, &UpdateStoredValueReq{Balance: &lowerBalance}, "tester")
	require.NoError(t, err)
	require.InDelta(t, 110.5, updated.Balance, 1e-6)
	require.InDelta(t, 110.5, assetBalance(), 1e-6)
	require.Equal(t, 2, txnCount())
	txns, err = svc.ListStoredValueTxns(ctx, card.ID, 10)
	require.NoError(t, err)
	require.Equal(t, StoredTxnAdjust, txns[0].TxnType)
	require.InDelta(t, -20, txns[0].Amount, 1e-6)
	require.InDelta(t, 110.5, txns[0].BalanceAfter, 1e-6)

	// 仅修改非余额字段不产生 0 金额流水，但仍同步资产余额
	newName := "面馆储值卡（改）"
	newStatus := "INACTIVE"
	updated, err = svc.UpdateStoredValue(ctx, card.ID, &UpdateStoredValueReq{
		CardName: &newName, Status: &newStatus,
	}, "tester")
	require.NoError(t, err)
	require.Equal(t, newName, updated.CardName)
	require.Equal(t, StoredValueStatusInactive, updated.Status)
	require.Equal(t, 2, txnCount())
	require.InDelta(t, 110.5, assetBalance(), 1e-6)

	// 非法 status 被拒绝且不改动卡片/流水/资产
	badStatus := "frozen"
	_, err = svc.UpdateStoredValue(ctx, card.ID, &UpdateStoredValueReq{Status: &badStatus}, "tester")
	require.ErrorAs(t, err, &fe)
	require.Equal(t, ErrParam, fe.Code)
	got, err := svc.GetStoredValue(ctx, card.ID)
	require.NoError(t, err)
	require.Equal(t, StoredValueStatusInactive, got.Status)
	require.Equal(t, 2, txnCount())
	require.InDelta(t, 110.5, assetBalance(), 1e-6)

	// 负余额被拒绝
	neg := -1.0
	_, err = svc.UpdateStoredValue(ctx, card.ID, &UpdateStoredValueReq{Balance: &neg}, "tester")
	require.ErrorAs(t, err, &fe)
	require.Equal(t, ErrParam, fe.Code)

	// 不存在的卡片
	_, err = svc.UpdateStoredValue(ctx, 999999, &UpdateStoredValueReq{}, "tester")
	require.ErrorAs(t, err, &fe)
	require.Equal(t, ErrStoredValueNotFound, fe.Code)
	require.True(t, errors.As(err, &fe))
}
