package ia

import (
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// TransferAsset 账户间证券转移（生成配对 transfer_out / transfer_in 流水并重放两端持仓）
// @Summary      账户间证券转移
// @Tags         zzz-ia
// @Accept       json
// @Produce      json
// @Param        body  body  TransferAssetReq  true  "转移信息"
// @Success      200  {object}  response.Response{data=TransferAssetResp}
// @Router       /zzz-ia/transfers [post]
func (h *Handler) TransferAsset(c *gin.Context) {
	var req TransferAssetReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.TransferAsset(c.Request.Context(), &req)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, resp)
}
