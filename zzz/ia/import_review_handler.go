package ia

import (
	"errors"
	"strconv"

	appErr "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

func iaActor(c *gin.Context) string {
	if name := c.GetString("username"); name != "" {
		return name
	}
	return ""
}

func reviewPathID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.ParamErr(c, "id 必须是正整数")
		return 0, false
	}
	return id, true
}

func reviewFail(c *gin.Context, err error) {
	var ie *IAError
	if errors.As(err, &ie) {
		code := appErr.CodeParamErr
		switch ie.Code {
		case ErrImportBatchNotFound, ErrImportRowNotFound, ErrImportNoAccount, ErrAccountNotFound, ErrAssetNotFound:
			code = appErr.CodeNotFound
		case ErrImportRowState:
			code = appErr.CodeConflict
		case ErrImportFormat, ErrInvalidParams, ErrInvalidDate:
			code = appErr.CodeParamErr
		default:
			code = appErr.CodeSystemErr
		}
		response.Fail(c, appErr.New(code, ie.Message))
		return
	}
	response.Fail(c, appErr.Wrap(appErr.CodeSystemErr, "导入复核服务错误", err))
}

func (h *Handler) ListImportBatches(c *gin.Context) {
	var req ListImportBatchesReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.ListImportBatches(c.Request.Context(), &req)
	if err != nil {
		reviewFail(c, err)
		return
	}
	response.Success(c, resp)
}

func (h *Handler) GetImportBatch(c *gin.Context) {
	id, ok := reviewPathID(c)
	if !ok {
		return
	}
	batch, err := h.svc.GetImportBatch(c.Request.Context(), id)
	if err != nil {
		reviewFail(c, err)
		return
	}
	response.Success(c, batch)
}

func (h *Handler) ListImportReviewRows(c *gin.Context) {
	var req ListImportReviewRowsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.ListImportReviewRows(c.Request.Context(), &req)
	if err != nil {
		reviewFail(c, err)
		return
	}
	response.Success(c, resp)
}

func (h *Handler) GetImportReviewRow(c *gin.Context) {
	id, ok := reviewPathID(c)
	if !ok {
		return
	}
	row, err := h.svc.GetImportReviewRow(c.Request.Context(), id)
	if err != nil {
		reviewFail(c, err)
		return
	}
	response.Success(c, row)
}

func (h *Handler) ConfirmImportRow(c *gin.Context) {
	id, ok := reviewPathID(c)
	if !ok {
		return
	}
	var req ImportReviewConfirmReq
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ParamErr(c, "参数错误: "+err.Error())
			return
		}
	}
	resp, err := h.svc.ConfirmImportRow(c.Request.Context(), id, req.Note, iaActor(c))
	if err != nil {
		if resp != nil {
			response.Fail(c, appErr.New(appErr.CodeParamErr, importRowErrorMessage(err)))
			return
		}
		reviewFail(c, err)
		return
	}
	response.Success(c, resp)
}

func (h *Handler) IgnoreImportRow(c *gin.Context) {
	id, ok := reviewPathID(c)
	if !ok {
		return
	}
	var req ImportReviewIgnoreReq
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ParamErr(c, "参数错误: "+err.Error())
			return
		}
	}
	resp, err := h.svc.IgnoreImportRow(c.Request.Context(), id, req.Note, iaActor(c))
	if err != nil {
		reviewFail(c, err)
		return
	}
	response.Success(c, resp)
}

func (h *Handler) ReimportImportRow(c *gin.Context) {
	id, ok := reviewPathID(c)
	if !ok {
		return
	}
	var item ImportTransactionItem
	if err := c.ShouldBindJSON(&item); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.ReimportImportRow(c.Request.Context(), id, &item, iaActor(c))
	if err != nil {
		reviewFail(c, err)
		return
	}
	response.Success(c, resp)
}
