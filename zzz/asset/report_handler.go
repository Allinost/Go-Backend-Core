package asset

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

func reportSubjectID(c *gin.Context) *int64 {
	if raw := c.Query("subject_id"); raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil && v > 0 {
			return &v
		}
	}
	return nil
}

// AnnualReport 年度报表。
// @Summary      年度报表
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response{data=AnnualReport}
// @Router       /zzz-asset/reports/annual [get]
func (h *Handler) AnnualReport(c *gin.Context) {
	year, _ := strconv.Atoi(c.Query("year"))
	report, err := h.svc.AnnualReport(c.Request.Context(), year, reportSubjectID(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, report)
}

// TaxExport 税务 CSV 导出。
// @Summary      税务导出
// @Tags         zzz-asset
// @Produce      text/csv
// @Router       /zzz-asset/reports/tax/export [get]
func (h *Handler) TaxExport(c *gin.Context) {
	year, _ := strconv.Atoi(c.Query("year"))
	data, err := h.svc.TaxExportCSV(c.Request.Context(), year, reportSubjectID(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	filename := fmt.Sprintf("tax-%d.csv", year)
	c.Header("Content-Disposition", "attachment; filename="+filename)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", data)
}

// ArchiveAnnualReport 归档年度报表。
// @Summary      归档年度报表
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        body  body  ArchiveReportReq  true  "归档参数"
// @Success      200  {object}  response.Response{data=FinanceArchive}
// @Router       /zzz-asset/reports/archive [post]
func (h *Handler) ArchiveAnnualReport(c *gin.Context) {
	var req ArchiveReportReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.ArchiveAnnualReport(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// ListArchives 归档列表。
// @Summary      归档列表
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response{data=[]FinanceArchive}
// @Router       /zzz-asset/reports/archives [get]
func (h *Handler) ListArchives(c *gin.Context) {
	year, _ := strconv.Atoi(c.Query("year"))
	items, err := h.svc.ListArchives(c.Request.Context(), year, reportSubjectID(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}
