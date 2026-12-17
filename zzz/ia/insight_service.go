package ia

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	InsightKindScreenPotential = "screen_potential"
	InsightKindScreenQuality   = "screen_quality"
	InsightKindIndexAnalysis   = "index_analysis"
	InsightKindAdvice          = "advice"

	// InsightSchedule 每日收盘后生成快照（与集中调度器 cron 一致）
	InsightSchedule = "0 50 16 * * *"
)

var insightIndexNames = []string{
	"NASDAQ100", "NASDAQ", "SP500", "STAR50", "CSI300",
	"CSI500", "CSI1000", "SSE", "SZSE", "GEM",
}

// InsightRefreshItem 单类快照刷新结果。
type InsightRefreshItem struct {
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	GeneratedAt string `json:"generated_at,omitempty"`
	Error       string `json:"error,omitempty"`
}

// InsightRefreshResult 一次快照刷新汇总。
type InsightRefreshResult struct {
	GeneratedAt string               `json:"generated_at"`
	Success     int                  `json:"success"`
	Failed      int                  `json:"failed"`
	Items       []InsightRefreshItem `json:"items"`
}

type insightRunner struct {
	kind string
	run  func() (any, error)
}

// RefreshInsightSnapshots 重新计算选股（潜力/质量）、指数分析与买卖建议并写入快照。
// 定时任务与手动触发共用；失败时保留已有成功快照，不覆盖为空数据。
func (s *Service) RefreshInsightSnapshots(ctx context.Context) (*InsightRefreshResult, error) {
	s.insightMu.Lock()
	defer s.insightMu.Unlock()
	now := time.Now()
	res := &InsightRefreshResult{
		GeneratedAt: now.Format(time.RFC3339),
		Items:       make([]InsightRefreshItem, 0, 4),
	}
	runners := []insightRunner{
		{
			kind: InsightKindScreenPotential,
			run: func() (any, error) {
				// 与质量股快照统一使用 3 页快照，第二次可直接命中新鲜缓存
				return s.DynamicPotential(ctx, &DynamicPotentialReq{Top: 50, PoolSize: screenPoolSize, Pages: 3})
			},
		},
		{
			kind: InsightKindScreenQuality,
			run: func() (any, error) {
				return s.QualityStockScreen(ctx, &QualityStockReq{Top: 100, Pages: 3, MinROE: 10, MaxPE: 35, MaxPB: 8, MinMVYi: 50})
			},
		},
		{
			kind: InsightKindIndexAnalysis,
			run: func() (any, error) {
				return s.IndexAnalysis(ctx, &IndexAnalysisReq{Indexes: strings.Join(insightIndexNames, ","), Years: 3})
			},
		},
		{
			kind: InsightKindAdvice,
			run: func() (any, error) {
				return s.TradeAdvice(ctx, "")
			},
		},
	}
	for _, r := range runners {
		payload, err := r.run()
		if err != nil {
			res.Failed++
			res.Items = append(res.Items, InsightRefreshItem{Kind: r.kind, Status: "error", Error: err.Error()})
			// 若尚无历史成功快照，记录错误状态；保留已有成功快照避免页面回退为空。
			if existing, gerr := s.repo.GetInsightSnapshot(ctx, r.kind, ""); gerr == nil && existing == nil {
				_ = s.repo.UpsertInsightSnapshot(ctx, r.kind, "", map[string]any{}, "error", err.Error(), now)
			}
			continue
		}
		generatedAt := now
		if err := s.repo.UpsertInsightSnapshot(ctx, r.kind, "", payload, "success", "", generatedAt); err != nil {
			res.Failed++
			res.Items = append(res.Items, InsightRefreshItem{Kind: r.kind, Status: "error", Error: err.Error()})
			continue
		}
		res.Success++
		res.Items = append(res.Items, InsightRefreshItem{Kind: r.kind, Status: "success", GeneratedAt: generatedAt.Format(time.RFC3339)})
	}
	if res.Failed > 0 {
		return res, fmt.Errorf("insight refresh: %d/%d failed", res.Failed, len(runners))
	}
	return res, nil
}

func (s *Service) cachedInsightPayload(ctx context.Context, kind string, out any) (*InsightSnapshot, error) {
	snap, err := s.repo.GetInsightSnapshot(ctx, kind, "")
	if err != nil || snap == nil {
		return snap, err
	}
	if snap.Status == "success" && len(snap.Payload) > 0 {
		if err := json.Unmarshal(snap.Payload, out); err != nil {
			return snap, err
		}
	}
	return snap, nil
}

// CachedDynamicPotential 返回定时任务生成的潜力股快照；无快照时返回 pending 空响应。
func (s *Service) CachedDynamicPotential(ctx context.Context) (*DynamicPotentialResp, error) {
	resp := &DynamicPotentialResp{Items: []PotentialStock{}, Schedule: InsightSchedule, Status: "pending"}
	snap, err := s.cachedInsightPayload(ctx, InsightKindScreenPotential, resp)
	if err != nil {
		return nil, err
	}
	applyInsightMeta(snap, &resp.Status, &resp.Error, &resp.Schedule, &resp.GeneratedAt)
	if resp.Items == nil {
		resp.Items = []PotentialStock{}
	}
	return resp, nil
}

// CachedQualityStocks 返回定时任务生成的质量股快照。
func (s *Service) CachedQualityStocks(ctx context.Context) (*QualityStockResp, error) {
	resp := &QualityStockResp{Items: []QualityStock{}, Schedule: InsightSchedule, Status: "pending"}
	snap, err := s.cachedInsightPayload(ctx, InsightKindScreenQuality, resp)
	if err != nil {
		return nil, err
	}
	applyInsightMeta(snap, &resp.Status, &resp.Error, &resp.Schedule, &resp.GeneratedAt)
	if resp.Items == nil {
		resp.Items = []QualityStock{}
	}
	return resp, nil
}

// CachedIndexAnalysis 返回定时任务生成的指数分析快照（全部内置指数，近 3 年）。
func (s *Service) CachedIndexAnalysis(ctx context.Context) (*IndexAnalysisResp, error) {
	resp := &IndexAnalysisResp{Years: 3, Items: []IndexMetrics{}, Schedule: InsightSchedule, Status: "pending"}
	snap, err := s.cachedInsightPayload(ctx, InsightKindIndexAnalysis, resp)
	if err != nil {
		return nil, err
	}
	applyInsightMeta(snap, &resp.Status, &resp.Error, &resp.Schedule, &resp.GeneratedAt)
	if resp.Items == nil {
		resp.Items = []IndexMetrics{}
	}
	if resp.Years <= 0 {
		resp.Years = 3
	}
	return resp, nil
}

// CachedTradeAdvice 返回定时任务生成的买卖建议快照；accountID 非空时在内存中过滤账户并重算计数。
func (s *Service) CachedTradeAdvice(ctx context.Context, accountID string) (*TradeAdviceResp, error) {
	resp := &TradeAdviceResp{Scope: scopeName(accountID), Items: []TradeAdviceItem{}, Schedule: InsightSchedule, Status: "pending"}
	snap, err := s.cachedInsightPayload(ctx, InsightKindAdvice, resp)
	if err != nil {
		return nil, err
	}
	applyInsightMeta(snap, &resp.Status, &resp.Error, &resp.Schedule, &resp.GeneratedAt)
	if resp.Items == nil {
		resp.Items = []TradeAdviceItem{}
	}
	if accountID != "" {
		filtered := make([]TradeAdviceItem, 0)
		for _, it := range resp.Items {
			if it.AccountID == accountID {
				filtered = append(filtered, it)
			}
		}
		resp.Items = filtered
		resp.BuyCount, resp.HoldCount, resp.ReduceCount, resp.SellCount = countAdviceItems(filtered)
		resp.Scope = scopeName(accountID)
	}
	return resp, nil
}

func applyInsightMeta(snap *InsightSnapshot, status, errMsg, schedule, generatedAt *string) {
	*schedule = InsightSchedule
	if snap == nil {
		*status = "pending"
		return
	}
	*status = snap.Status
	*errMsg = snap.Error
	if snap.GeneratedAt.IsZero() == false {
		*generatedAt = snap.GeneratedAt.Format(time.RFC3339)
	}
}

func countAdviceItems(items []TradeAdviceItem) (buy, hold, reduce, sell int) {
	for _, it := range items {
		switch AdviceAction(it.Action) {
		case AdviceBuy:
			buy++
		case AdviceReduce:
			reduce++
		case AdviceSell:
			sell++
		default:
			hold++
		}
	}
	return
}
