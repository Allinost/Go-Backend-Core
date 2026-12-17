package wealth

import (
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dataquality"
)

// AssetAccountRow 资产账户聚合所需的只读字段。
type AssetAccountRow struct {
	ID              int64
	Name            string
	AccountType     string
	Currency        string
	LiquidityClass  string
	IAAccountID     string
	Balance         float64
	IncludeInAssets bool
}

// AssetItemRow 独立资产条目（未挂账户）聚合字段。
type AssetItemRow struct {
	ID              int64
	Name            string
	ItemType        string
	Currency        string
	LiquidityClass  string
	Amount          float64
	Balance         float64
	IncludeInAssets bool
	AccountID       *int64
}

// IAAccountRow 投资分析账户聚合字段。
type IAAccountRow struct {
	ID       string
	Name     string
	Type     string
	Currency string
	Status   string
}

// IAPositionAgg 投资分析持仓按账户与币种聚合。
type IAPositionAgg struct {
	AccountID string
	Currency  string
	Value     float64
	Cost      float64
	Count     int
}

// IACashAgg 投资分析现金净额按账户与币种聚合。
type IACashAgg struct {
	AccountID string
	Currency  string
	Balance   float64
}

// AggregationInput 统一财富总览聚合输入（纯计算函数便于口径一致性测试）。
type AggregationInput struct {
	AsOf                   time.Time
	SubjectID              *int64
	Accounts               []AssetAccountRow
	Items                  []AssetItemRow
	AssetFx                map[string]float64
	IAAccounts             []IAAccountRow
	IAPositions            []IAPositionAgg
	IACash                 []IACashAgg
	IAFx                   map[string]float64
	IncludeStandaloneItems bool
}

type WealthAmountStat struct {
	Key    string  `json:"key"`
	Amount float64 `json:"amount"`
}

type WealthCurrencyStat struct {
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
	InCNY    float64 `json:"in_cny"`
}

type WealthAssetSummary struct {
	TotalAssets      float64              `json:"total_assets"`
	TotalLiabilities float64              `json:"total_liabilities"`
	NetWorth         float64              `json:"net_worth"`
	LiquidAssets     float64              `json:"liquid_assets"`
	ByLiquidity      []WealthAmountStat   `json:"by_liquidity"`
	ByAccountType    []WealthAmountStat   `json:"by_account_type"`
	ByCurrency       []WealthCurrencyStat `json:"by_currency"`
	MissingFx        []string             `json:"missing_fx"`
}

type WealthInvestmentAccount struct {
	AccountID      string   `json:"account_id"`
	AccountName    string   `json:"account_name"`
	AccountType    string   `json:"account_type"`
	Currency       string   `json:"currency"`
	TotalValueCNY  float64  `json:"total_value_cny"`
	CostCNY        float64  `json:"cost_cny"`
	CashBalanceCNY float64  `json:"cash_balance_cny"`
	UnrealizedPnL  float64  `json:"unrealized_pnl"`
	Positions      int      `json:"positions"`
	Warnings       []string `json:"warnings,omitempty"`
}

type WealthInvestmentSummary struct {
	TotalValueCNY  float64                   `json:"total_value_cny"`
	CostCNY        float64                   `json:"cost_cny"`
	CashBalanceCNY float64                   `json:"cash_balance_cny"`
	UnrealizedPnL  float64                   `json:"unrealized_pnl"`
	Accounts       int                       `json:"accounts"`
	Items          []WealthInvestmentAccount `json:"items"`
}

type WealthReconciliationItem struct {
	AssetAccountID  int64   `json:"asset_account_id"`
	AssetName       string  `json:"asset_name"`
	IAAccountID     string  `json:"ia_account_id"`
	IAAccountName   string  `json:"ia_account_name"`
	Currency        string  `json:"currency"`
	AssetBalanceCNY float64 `json:"asset_balance_cny"`
	IAValueCNY      float64 `json:"ia_value_cny"`
	Difference      float64 `json:"difference"`
	Status          string  `json:"status"`
}

type WealthReconciliation struct {
	LinkedCount  int                        `json:"linked_count"`
	MatchedCount int                        `json:"matched_count"`
	DiffCount    int                        `json:"diff_count"`
	MissingCount int                        `json:"missing_count"`
	Items        []WealthReconciliationItem `json:"items"`
}

type WealthTotals struct {
	TotalAssets      float64 `json:"total_assets"`
	TotalLiabilities float64 `json:"total_liabilities"`
	NetWorth         float64 `json:"net_worth"`
	LiquidAssets     float64 `json:"liquid_assets"`
	InvestmentValue  float64 `json:"investment_value"`
}

// OverviewResp 统一财富总览响应：资产 + 投资 + 对账 + 口径质量。
type OverviewResp struct {
	AsOf           string                              `json:"as_of"`
	SubjectID      *int64                              `json:"subject_id,omitempty"`
	Currency       string                              `json:"currency"`
	Totals         WealthTotals                        `json:"totals"`
	Assets         WealthAssetSummary                  `json:"assets"`
	Investments    WealthInvestmentSummary             `json:"investments"`
	Reconciliation WealthReconciliation                `json:"reconciliation"`
	Metrics        map[string]dataquality.MetricResult `json:"metrics,omitempty"`
	DataQuality    string                              `json:"data_quality"`
	Warnings       []string                            `json:"warnings"`
	Method         string                              `json:"method"`
}
