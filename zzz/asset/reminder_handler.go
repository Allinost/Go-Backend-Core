package asset

import (
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ListReminders 提醒列表。
// @Summary      财务提醒列表
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response{data=[]Reminder}
// @Router       /zzz-asset/reminders [get]
func (h *Handler) ListReminders(c *gin.Context) {
	var req ListRemindersReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.ListReminders(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// MarkReminderRead 标记提醒已读。
// @Summary      提醒已读
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "提醒 ID"
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/reminders/{id}/read [post]
func (h *Handler) MarkReminderRead(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.MarkReminderRead(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ScanReminders 手动触发提醒扫描。
// @Summary      扫描提醒
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response{data=ReminderScanResult}
// @Router       /zzz-asset/reminders/scan [post]
func (h *Handler) ScanReminders(c *gin.Context) {
	result, err := h.svc.ScanReminders(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, result)
}
