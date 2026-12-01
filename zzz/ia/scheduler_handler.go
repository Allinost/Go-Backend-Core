package ia

import (
	"context"
	"encoding/json"

	"github.com/Allinost/go-backend-core/internal/services/scheduler"
)

// dailyMaintenanceHandler 仅用于 centralized scheduler 的任务可见性。
// ia 的实际维护任务由模块内部 ticker 驱动，这里不重复执行。
type dailyMaintenanceHandler struct{}

func (h *dailyMaintenanceHandler) Name() string { return "zzz_ia_daily_maintenance" }

func (h *dailyMaintenanceHandler) Execute(ctx context.Context, payload json.RawMessage) error {
	return nil
}

func init() {
	scheduler.RegisterHandler(&dailyMaintenanceHandler{})
}
