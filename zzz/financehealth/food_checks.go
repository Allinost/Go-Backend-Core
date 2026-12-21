package financehealth

import (
	"context"
	"fmt"
	"strconv"
)

func storedValueExpiryMessage(daysLeft int) string {
	if daysLeft < 0 {
		return fmt.Sprintf("已过期 %d 天", -daysLeft)
	}
	if daysLeft == 0 {
		return "今天到期"
	}
	return fmt.Sprintf("%d 天后到期", daysLeft)
}

// checkFoodOfferExpiredActive 提示已过有效期但仍为 active 的优惠（只读提醒，不自动修改状态）。
func checkFoodOfferExpiredActive(ctx context.Context, repo *Repository, _ AccessScope) ([]Finding, error) {
	rows, err := repo.query(ctx, `SELECT o.id, o.title, COALESCE(m.name, ''), o.status,
			o.valid_to::text, (CURRENT_DATE - o.valid_to)
		FROM zzz_food_offer o
		LEFT JOIN zzz_food_merchant m ON m.id = o.merchant_id
		WHERE o.deleted = false AND o.status = 'active'
			AND o.valid_to IS NOT NULL AND o.valid_to < CURRENT_DATE
		ORDER BY o.valid_to, o.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var title, merchantName, status, validTo string
		var expiredDays int
		if err := rows.Scan(&id, &title, &merchantName, &status, &validTo, &expiredDays); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "food.offer_expired_active", Severity: SeverityWarning, Category: CategoryFood,
			EntityType: "food_offer", EntityID: strconv.FormatInt(id, 10), EntityName: title,
			Message: "美食优惠已过期但仍为启用状态",
			Detail: fmt.Sprintf("优惠「%s」(#%d)（店铺：%s，状态 %s）有效期截止 %s（%s）；请停用/更新或删除，本检查不自动修改状态",
				title, id, merchantName, status, validTo, storedValueExpiryMessage(expiredDays)),
			NavigateTo: "/food?tab=offers",
		})
	}
	return findings, rows.Err()
}

// checkFoodStoredValueExpiring 提示余额未用完且 30 天内到期/已过期的储值卡（只读提醒，不自动改余额或状态）。
func checkFoodStoredValueExpiring(ctx context.Context, repo *Repository, _ AccessScope) ([]Finding, error) {
	rows, err := repo.query(ctx, `SELECT sv.id, sv.card_name, COALESCE(m.name, ''), sv.balance::text, sv.currency,
			sv.expire_at::text, (sv.expire_at - CURRENT_DATE)
		FROM zzz_food_stored_value sv
		LEFT JOIN zzz_food_merchant m ON m.id = sv.merchant_id
		WHERE sv.deleted = false AND sv.status = 'active' AND sv.balance > 0
			AND sv.expire_at IS NOT NULL AND sv.expire_at <= CURRENT_DATE + 30
		ORDER BY sv.expire_at, sv.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	findings := make([]Finding, 0)
	for rows.Next() {
		var id int64
		var cardName, merchantName, balance, currency, expireAt string
		var daysLeft int
		if err := rows.Scan(&id, &cardName, &merchantName, &balance, &currency, &expireAt, &daysLeft); err != nil {
			return nil, err
		}
		findings = append(findings, Finding{
			Code: "food.stored_value_expiring", Severity: SeverityWarning, Category: CategoryFood,
			EntityType: "food_stored_value", EntityID: strconv.FormatInt(id, 10), EntityName: cardName,
			Message: "储值卡即将到期或已过期且仍有余额",
			Detail: fmt.Sprintf("储值卡「%s」(#%d)（店铺：%s）余额 %s %s，到期日 %s（%s）；请及时消费或处理，本检查仅提示，不自动修改余额/状态",
				cardName, id, merchantName, balance, currency, expireAt, storedValueExpiryMessage(daysLeft)),
			NavigateTo: "/food?tab=stored",
		})
	}
	return findings, rows.Err()
}
