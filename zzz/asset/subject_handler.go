package asset

import (
	"strconv"

	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ---------- 主体 ----------

// ListSubjects 列出财务主体。
// @Summary      列出财务主体
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response{data=[]Subject}
// @Router       /zzz-asset/subjects [get]
func (h *Handler) ListSubjects(c *gin.Context) {
	var req ListSubjectsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.ListSubjects(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// CreateSubject 创建财务主体。
// @Summary      创建财务主体
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        body  body  CreateSubjectReq  true  "主体"
// @Success      200  {object}  response.Response{data=Subject}
// @Router       /zzz-asset/subjects [post]
func (h *Handler) CreateSubject(c *gin.Context) {
	var req CreateSubjectReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateSubject(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// GetSubject 查询财务主体。
// @Summary      查询财务主体
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "主体 ID"
// @Success      200  {object}  response.Response{data=Subject}
// @Router       /zzz-asset/subjects/{id} [get]
func (h *Handler) GetSubject(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetSubject(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// UpdateSubject 更新财务主体。
// @Summary      更新财务主体
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        id    path  int                 true  "主体 ID"
// @Param        body  body  UpdateSubjectReq    true  "主体"
// @Success      200  {object}  response.Response{data=Subject}
// @Router       /zzz-asset/subjects/{id} [put]
func (h *Handler) UpdateSubject(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateSubjectReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateSubject(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// DeleteSubject 删除财务主体。
// @Summary      删除财务主体
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "主体 ID"
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/subjects/{id} [delete]
func (h *Handler) DeleteSubject(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteSubject(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ---------- 成员 ----------

// ListSubjectMembers 列出主体成员。
// @Summary      列出主体成员
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "主体 ID"
// @Success      200  {object}  response.Response{data=[]SubjectMember}
// @Router       /zzz-asset/subjects/{id}/members [get]
func (h *Handler) ListSubjectMembers(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	items, err := h.svc.ListSubjectMembers(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// AddSubjectMember 添加主体成员。
// @Summary      添加主体成员
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        id    path  int                   true  "主体 ID"
// @Param        body  body  AddSubjectMemberReq   true  "成员"
// @Success      200  {object}  response.Response{data=SubjectMember}
// @Router       /zzz-asset/subjects/{id}/members [post]
func (h *Handler) AddSubjectMember(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req AddSubjectMemberReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.AddSubjectMember(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// RemoveSubjectMember 移除主体成员。
// @Summary      移除主体成员
// @Tags         zzz-asset
// @Produce      json
// @Param        id       path  int  true  "主体 ID"
// @Param        user_id  path  int  true  "用户 ID"
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/subjects/{id}/members/{user_id} [delete]
func (h *Handler) RemoveSubjectMember(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	userID, err := strconv.ParseInt(c.Param("user_id"), 10, 64)
	if err != nil || userID <= 0 {
		response.ParamErr(c, "user_id 必须是正整数")
		return
	}
	if err := h.svc.RemoveSubjectMember(c.Request.Context(), id, userID); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ---------- 账户共享 ----------

// ListAccountShares 列出账户共享。
// @Summary      列出账户共享
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "账户 ID"
// @Success      200  {object}  response.Response{data=[]AccountShare}
// @Router       /zzz-asset/accounts/{id}/shares [get]
func (h *Handler) ListAccountShares(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	items, err := h.svc.ListAccountShares(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// AddAccountShare 添加账户共享。
// @Summary      添加账户共享
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        id    path  int                   true  "账户 ID"
// @Param        body  body  CreateAccountShareReq true  "共享授权"
// @Success      200  {object}  response.Response{data=AccountShare}
// @Router       /zzz-asset/accounts/{id}/shares [post]
func (h *Handler) AddAccountShare(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req CreateAccountShareReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.AddAccountShare(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// RemoveAccountShare 移除账户共享。
// @Summary      移除账户共享
// @Tags         zzz-asset
// @Produce      json
// @Param        id          path  int  true  "账户 ID"
// @Param        subject_id  path  int  true  "主体 ID"
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/accounts/{id}/shares/{subject_id} [delete]
func (h *Handler) RemoveAccountShare(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	subjectID, err := strconv.ParseInt(c.Param("subject_id"), 10, 64)
	if err != nil || subjectID <= 0 {
		response.ParamErr(c, "subject_id 必须是正整数")
		return
	}
	if err := h.svc.RemoveAccountShare(c.Request.Context(), id, subjectID); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}
