package food

import (
	"context"
	"math"
	"strings"
	"time"
)

// ---------- 储值 ----------

func (s *Service) ListStoredValues(ctx context.Context, req *ListStoredValuesReq) ([]StoredValue, error) {
	if req.MerchantID > 0 {
		if _, err := s.GetMerchant(ctx, req.MerchantID); err != nil {
			return nil, err
		}
	}
	return s.repo.ListStoredValues(ctx, req)
}

func (s *Service) GetStoredValue(ctx context.Context, id int64) (*StoredValue, error) {
	item, err := s.repo.GetStoredValue(ctx, id)
	if isNotFound(err) {
		return nil, newFoodError(ErrStoredValueNotFound)
	}
	return item, err
}

func (s *Service) CreateStoredValue(ctx context.Context, req *CreateStoredValueReq, actor string) (*StoredValue, error) {
	if _, err := s.GetMerchant(ctx, req.MerchantID); err != nil {
		return nil, err
	}
	if req.BranchID != nil {
		b, err := s.GetBranch(ctx, *req.BranchID)
		if err != nil {
			return nil, err
		}
		if b.MerchantID != req.MerchantID {
			return nil, newFoodError(ErrBranchMismatch)
		}
	}
	if strings.TrimSpace(req.CardName) == "" {
		return nil, newFoodErrorDetail(ErrParam, "储值卡名称不能为空")
	}
	balance := 0.0
	principal := 0.0
	bonus := 0.0
	if req.Balance != nil {
		balance = *req.Balance
	}
	if req.Principal != nil {
		principal = *req.Principal
	}
	if req.Bonus != nil {
		bonus = *req.Bonus
	}
	if req.Balance == nil {
		balance = principal + bonus
	}
	if balance < 0 || principal < 0 || bonus < 0 {
		return nil, newFoodErrorDetail(ErrParam, "储值余额/本金/赠送不能为负数")
	}
	expireAt, err := parseOptionalDate(req.ExpireAt)
	if err != nil {
		return nil, newFoodErrorDetail(ErrParam, "expire_at 格式应为 YYYY-MM-DD")
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "CNY"
	}
	status := req.Status
	if status == "" {
		status = StoredValueStatusActive
	}
	status, err = normalizeStoredValueStatus(status)
	if err != nil {
		return nil, err
	}
	item := &StoredValue{
		MerchantID: req.MerchantID, BranchID: req.BranchID, CardName: req.CardName,
		Balance: round2(balance), Principal: round2(principal), Bonus: round2(bonus),
		Currency: currency, ExpireAt: expireAt, Status: status, Note: req.Note,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	return s.repo.CreateStoredValue(ctx, item, actor)
}

func (s *Service) UpdateStoredValue(ctx context.Context, id int64, req *UpdateStoredValueReq, actor string) (*StoredValue, error) {
	if req == nil {
		return nil, newFoodErrorDetail(ErrParam, "请求不能为空")
	}
	item, err := s.GetStoredValue(ctx, id)
	if err != nil {
		return nil, err
	}
	// 事务外完成分店归属校验，避免在仓库事务持有连接时再次查询数据库。
	if req.BranchID != nil {
		b, err := s.GetBranch(ctx, *req.BranchID)
		if err != nil {
			return nil, err
		}
		if b.MerchantID != item.MerchantID {
			return nil, newFoodError(ErrBranchMismatch)
		}
	}
	if req.CardName != nil && strings.TrimSpace(*req.CardName) == "" {
		return nil, newFoodErrorDetail(ErrParam, "储值卡名称不能为空")
	}
	if req.Balance != nil && *req.Balance < 0 {
		return nil, newFoodErrorDetail(ErrParam, "余额不能为负数")
	}
	if req.Principal != nil && *req.Principal < 0 {
		return nil, newFoodErrorDetail(ErrParam, "本金不能为负数")
	}
	if req.Bonus != nil && *req.Bonus < 0 {
		return nil, newFoodErrorDetail(ErrParam, "赠送不能为负数")
	}
	var currency string
	if req.Currency != nil {
		currency = strings.ToUpper(strings.TrimSpace(*req.Currency))
		if currency == "" {
			currency = "CNY"
		}
	}
	var expireAt *time.Time
	var expireAtSet bool
	if req.ExpireAt != nil {
		parsed, err := parseOptionalDate(req.ExpireAt)
		if err != nil {
			return nil, newFoodErrorDetail(ErrParam, "expire_at 格式应为 YYYY-MM-DD")
		}
		expireAt = parsed
		expireAtSet = true
	}
	var status string
	if req.Status != nil {
		status, err = normalizeStoredValueStatus(*req.Status)
		if err != nil {
			return nil, err
		}
	}
	_, _, err = s.repo.UpdateStoredValue(ctx, id, actor, func(cur *StoredValue) error {
		if req.BranchID != nil {
			cur.BranchID = req.BranchID
		}
		if req.CardName != nil {
			cur.CardName = *req.CardName
		}
		if req.Balance != nil {
			cur.Balance = round2(*req.Balance)
		}
		if req.Principal != nil {
			cur.Principal = round2(*req.Principal)
		}
		if req.Bonus != nil {
			cur.Bonus = round2(*req.Bonus)
		}
		if req.Currency != nil {
			cur.Currency = currency
		}
		if expireAtSet {
			cur.ExpireAt = expireAt
		}
		if req.Status != nil {
			cur.Status = status
		}
		if req.Note != nil {
			cur.Note = *req.Note
		}
		return nil
	})
	if err != nil {
		if isNotFound(err) {
			return nil, newFoodError(ErrStoredValueNotFound)
		}
		return nil, err
	}
	return s.GetStoredValue(ctx, id)
}

func (s *Service) DeleteStoredValue(ctx context.Context, id int64) error {
	if err := s.repo.DeleteStoredValue(ctx, id); err != nil {
		if isNotFound(err) {
			return newFoodError(ErrStoredValueNotFound)
		}
		return err
	}
	return nil
}

func (s *Service) ListStoredValueTxns(ctx context.Context, cardID int64, limit int) ([]StoredValueTxn, error) {
	if _, err := s.GetStoredValue(ctx, cardID); err != nil {
		return nil, err
	}
	return s.repo.ListStoredValueTxns(ctx, cardID, limit)
}

func (s *Service) AddStoredValueTxn(ctx context.Context, cardID int64, req *CreateStoredValueTxnReq) (*StoredValueTxn, error) {
	if _, err := s.GetStoredValue(ctx, cardID); err != nil {
		return nil, err
	}
	txnType := strings.ToLower(strings.TrimSpace(req.TxnType))
	if !validStoredTxnTypes[txnType] {
		return nil, newFoodErrorDetail(ErrParam, "txn_type 应为 recharge/bonus/consume/refund/withdraw/adjust")
	}
	if txnType != StoredTxnAdjust && req.Amount <= 0 {
		return nil, newFoodErrorDetail(ErrParam, "金额必须大于 0")
	}
	if txnType == StoredTxnAdjust && req.Amount == 0 {
		return nil, newFoodErrorDetail(ErrParam, "调整金额不能为 0")
	}
	occurredAt := time.Now()
	if req.OccurredAt != nil && strings.TrimSpace(*req.OccurredAt) != "" {
		t, err := parseDateTime(*req.OccurredAt)
		if err != nil {
			return nil, newFoodErrorDetail(ErrParam, "occurred_at 格式应为 RFC3339 或 YYYY-MM-DD HH:MM:SS")
		}
		occurredAt = t
	}
	return s.repo.AddStoredValueTxn(ctx, cardID, txnType, round2(req.Amount), occurredAt, req.Note)
}

// applyStoredValueTxn 纯函数：计算交易后的余额/本金/赠金。
func applyStoredValueTxn(balance, principal, bonus float64, txnType string, amount float64) (float64, float64, float64, error) {
	balance = round2(balance)
	principal = round2(principal)
	bonus = round2(bonus)
	amount = round2(amount)
	switch txnType {
	case StoredTxnRecharge:
		if amount <= 0 {
			return 0, 0, 0, newFoodErrorDetail(ErrParam, "充值金额必须大于 0")
		}
		balance += amount
		principal += amount
	case StoredTxnBonus:
		if amount <= 0 {
			return 0, 0, 0, newFoodErrorDetail(ErrParam, "赠金金额必须大于 0")
		}
		balance += amount
		bonus += amount
	case StoredTxnConsume:
		if amount <= 0 {
			return 0, 0, 0, newFoodErrorDetail(ErrParam, "消费金额必须大于 0")
		}
		if balance < amount {
			return 0, 0, 0, newFoodErrorDetail(ErrParam, "余额不足")
		}
		balance -= amount
	case StoredTxnRefund:
		if amount <= 0 {
			return 0, 0, 0, newFoodErrorDetail(ErrParam, "退款金额必须大于 0")
		}
		balance += amount
	case StoredTxnWithdraw:
		if amount <= 0 {
			return 0, 0, 0, newFoodErrorDetail(ErrParam, "退卡金额必须大于 0")
		}
		if balance < amount {
			return 0, 0, 0, newFoodErrorDetail(ErrParam, "余额不足")
		}
		balance -= amount
	case StoredTxnAdjust:
		if amount == 0 {
			return 0, 0, 0, newFoodErrorDetail(ErrParam, "调整金额不能为 0")
		}
		balance += amount
	default:
		return 0, 0, 0, newFoodErrorDetail(ErrParam, "未知储值流水类型")
	}
	if balance < 0 {
		return 0, 0, 0, newFoodErrorDetail(ErrParam, "余额不能为负数")
	}
	if bonus < 0 {
		return 0, 0, 0, newFoodErrorDetail(ErrParam, "赠金不能为负数")
	}
	return round2(balance), round2(principal), round2(bonus), nil
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func parseDateTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", dateLayout} {
		if t, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, newFoodErrorDetail(ErrParam, "时间格式非法")
}
