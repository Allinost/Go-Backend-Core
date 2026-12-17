package ia

import (
	"context"
	"encoding/json"

	"github.com/Allinost/go-backend-core/internal/pkg/logger"
)

const iaInsightRefreshTaskName = "zzz_ia_insight_refresh"

type insightRefreshHandler struct {
	svc *Service
}

func (h *insightRefreshHandler) Name() string { return iaInsightRefreshTaskName }

func (h *insightRefreshHandler) Execute(ctx context.Context, _ json.RawMessage) error {
	if h.svc == nil {
		return nil
	}
	res, err := h.svc.RefreshInsightSnapshots(ctx)
	if res != nil {
		logger.Info().
			Int("success", res.Success).
			Int("failed", res.Failed).
			Str("generated_at", res.GeneratedAt).
			Msg("zzz-ia: 定时洞察快照刷新完成")
	}
	return err
}
