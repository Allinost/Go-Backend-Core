package asset

import (
	"context"
	"strings"
)

// ---------- 图表偏好 ----------

func (s *Service) ListChartPreferences(ctx context.Context, userID int64) ([]ChartPreference, error) {
	return s.repo.ListChartPrefs(ctx, userID)
}

func (s *Service) UpsertChartPreference(ctx context.Context, userID int64, req *UpsertChartPrefReq) error {
	key := strings.TrimSpace(req.ChartKey)
	if key == "" {
		return newErrDetail(ErrParam, "chart_key 不能为空")
	}
	if req.Config == nil {
		req.Config = map[string]any{}
	}
	return s.repo.UpsertChartPref(ctx, userID, key, req.Config)
}

func (s *Service) DeleteChartPreference(ctx context.Context, userID int64, key string) error {
	if err := s.repo.DeleteChartPref(ctx, userID, key); err != nil {
		if isNotFound(err) {
			return newErrDetail(ErrParam, "图表偏好不存在")
		}
		return err
	}
	return nil
}
