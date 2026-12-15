package asset

import (
	"context"
	"strings"
	"time"
)

// ---------- 主体 ----------

func (s *Service) ListSubjects(ctx context.Context, req *ListSubjectsReq) ([]Subject, error) {
	return s.repo.ListSubjects(ctx, req)
}

func (s *Service) GetSubject(ctx context.Context, id int64) (*Subject, error) {
	sbj, err := s.repo.GetSubject(ctx, id)
	if isNotFound(err) {
		return nil, newErr(ErrSubjectNotFound)
	}
	return sbj, err
}

func (s *Service) CreateSubject(ctx context.Context, req *CreateSubjectReq, actor string) (*Subject, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newErrDetail(ErrParam, "主体名称不能为空")
	}
	typ := req.SubjectType
	if typ == "" {
		typ = SubjectTypePerson
	}
	if !validSubjectTypes[typ] {
		return nil, newErr(ErrInvalidType)
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "CNY"
	}
	include := true
	if req.IncludeInStats != nil {
		include = *req.IncludeInStats
	}
	status := req.Status
	if status == "" {
		status = "active"
	}
	parentID := req.ParentID
	if parentID != nil && *parentID <= 0 {
		parentID = nil
	}
	if parentID != nil {
		if err := s.validateSubjectParent(ctx, 0, *parentID); err != nil {
			return nil, err
		}
	}
	_ = actor
	sbj, err := s.repo.CreateSubject(ctx, &Subject{
		Name: req.Name, SubjectType: typ, ParentID: parentID, OwnerUserID: req.OwnerUserID,
		Currency: currency, IncludeInStats: include, SortOrder: req.SortOrder, Status: status, Note: req.Note,
	})
	if err != nil {
		return nil, err
	}
	return sbj, nil
}

func (s *Service) UpdateSubject(ctx context.Context, id int64, req *UpdateSubjectReq, actor string) (*Subject, error) {
	sbj, err := s.GetSubject(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			return nil, newErrDetail(ErrParam, "主体名称不能为空")
		}
		sbj.Name = *req.Name
	}
	if req.SubjectType != nil {
		if !validSubjectTypes[*req.SubjectType] {
			return nil, newErr(ErrInvalidType)
		}
		sbj.SubjectType = *req.SubjectType
	}
	if req.ParentID != nil {
		if *req.ParentID <= 0 {
			sbj.ParentID = nil
		} else {
			if err := s.validateSubjectParent(ctx, id, *req.ParentID); err != nil {
				return nil, err
			}
			sbj.ParentID = req.ParentID
		}
	}
	if req.OwnerUserID != nil {
		sbj.OwnerUserID = req.OwnerUserID
	}
	if req.Currency != nil {
		sbj.Currency = strings.ToUpper(*req.Currency)
	}
	if req.IncludeInStats != nil {
		sbj.IncludeInStats = *req.IncludeInStats
	}
	if req.SortOrder != nil {
		sbj.SortOrder = *req.SortOrder
	}
	if req.Status != nil {
		sbj.Status = *req.Status
	}
	if req.Note != nil {
		sbj.Note = *req.Note
	}
	_ = actor
	if err := s.repo.UpdateSubject(ctx, sbj); err != nil {
		if isNotFound(err) {
			return nil, newErr(ErrSubjectNotFound)
		}
		return nil, err
	}
	return s.GetSubject(ctx, id)
}

func (s *Service) DeleteSubject(ctx context.Context, id int64) error {
	if _, err := s.GetSubject(ctx, id); err != nil {
		return err
	}
	children, err := s.repo.SubjectHasChildren(ctx, id)
	if err != nil {
		return err
	}
	if children {
		return newErrDetail(ErrSubjectHasChildren, "请先删除或迁移子主体")
	}
	accounts, err := s.repo.CountAccountsBySubject(ctx, id)
	if err != nil {
		return err
	}
	if accounts > 0 {
		return newErrDetail(ErrSubjectHasAccounts, "主体下仍有账户，请先迁移")
	}
	if err := s.repo.DeleteSubject(ctx, id); err != nil {
		if isNotFound(err) {
			return newErr(ErrSubjectNotFound)
		}
		return err
	}
	return nil
}

// validateSubjectParent 校验 parent_id 不指向自身或后代。
func (s *Service) validateSubjectParent(ctx context.Context, subjectID, parentID int64) error {
	if parentID <= 0 {
		return newErrDetail(ErrInvalidParentSubject, "父主体不存在")
	}
	if subjectID > 0 && parentID == subjectID {
		return newErr(ErrSubjectCycle)
	}
	subjects, err := s.repo.ListSubjects(ctx, &ListSubjectsReq{})
	if err != nil {
		return err
	}
	byID := make(map[int64]Subject, len(subjects))
	for _, sbj := range subjects {
		byID[sbj.ID] = sbj
	}
	if _, ok := byID[parentID]; !ok {
		return newErrDetail(ErrInvalidParentSubject, "父主体不存在")
	}
	for cur := parentID; cur != 0; {
		if cur == subjectID {
			return newErr(ErrSubjectCycle)
		}
		sbj, ok := byID[cur]
		if !ok || sbj.ParentID == nil {
			break
		}
		cur = *sbj.ParentID
	}
	return nil
}

// ---------- 成员 ----------

func (s *Service) ListSubjectMembers(ctx context.Context, subjectID int64) ([]SubjectMember, error) {
	if _, err := s.GetSubject(ctx, subjectID); err != nil {
		return nil, err
	}
	return s.repo.ListSubjectMembers(ctx, subjectID)
}

func (s *Service) AddSubjectMember(ctx context.Context, subjectID int64, req *AddSubjectMemberReq) (*SubjectMember, error) {
	if _, err := s.GetSubject(ctx, subjectID); err != nil {
		return nil, err
	}
	role := req.Role
	if role == "" {
		role = SubjectRoleViewer
	}
	if !validSubjectRoles[role] {
		return nil, newErr(ErrInvalidType)
	}
	return s.repo.AddSubjectMember(ctx, &SubjectMember{SubjectID: subjectID, UserID: req.UserID, Role: role})
}

func (s *Service) RemoveSubjectMember(ctx context.Context, subjectID, userID int64) error {
	if _, err := s.GetSubject(ctx, subjectID); err != nil {
		return err
	}
	if err := s.repo.RemoveSubjectMember(ctx, subjectID, userID); err != nil {
		if isNotFound(err) {
			return newErr(ErrSubjectMemberNotFound)
		}
		return err
	}
	return nil
}

// ---------- 账户共享 ----------

func (s *Service) ListAccountShares(ctx context.Context, accountID int64) ([]AccountShare, error) {
	if _, err := s.GetAccount(ctx, accountID); err != nil {
		return nil, err
	}
	return s.repo.ListAccountShares(ctx, accountID)
}

func (s *Service) AddAccountShare(ctx context.Context, accountID int64, req *CreateAccountShareReq) (*AccountShare, error) {
	if _, err := s.GetAccount(ctx, accountID); err != nil {
		return nil, err
	}
	if _, err := s.GetSubject(ctx, req.SubjectID); err != nil {
		return nil, err
	}
	permission := req.Permission
	if permission == "" {
		permission = SharePermissionRead
	}
	if !validSharePermissions[permission] {
		return nil, newErr(ErrInvalidType)
	}
	var expireAt *time.Time
	if strings.TrimSpace(req.ExpireAt) != "" {
		t, err := parseDateTime(req.ExpireAt)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		expireAt = &t
	}
	return s.repo.AddAccountShare(ctx, &AccountShare{
		AccountID: accountID, SubjectID: req.SubjectID, Permission: permission, ExpireAt: expireAt,
	})
}

func (s *Service) RemoveAccountShare(ctx context.Context, accountID, subjectID int64) error {
	if _, err := s.GetAccount(ctx, accountID); err != nil {
		return err
	}
	if err := s.repo.RemoveAccountShare(ctx, accountID, subjectID); err != nil {
		if isNotFound(err) {
			return newErr(ErrShareNotFound)
		}
		return err
	}
	return nil
}

// ScopedOverview 按主体视图过滤账户后计算总览。scope 为空时保持旧行为。
func (s *Service) ScopedOverview(ctx context.Context, scope string, subjectID int64) (*Overview, error) {
	accounts, err := s.repo.ListAccounts(ctx, &ListAccountsReq{})
	if err != nil {
		return nil, err
	}
	items, err := s.repo.ListItems(ctx, &ListItemsReq{})
	if err != nil {
		return nil, err
	}
	fx, err := s.repo.LatestFxRates(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(scope) == "" {
		return buildOverview(accounts, items, fx), nil
	}
	sc := Scope(scope)
	if sc != ScopePerson && sc != ScopeFamily && sc != ScopeIncludeManaged && sc != ScopeIncludeHidden {
		return nil, newErrDetail(ErrInvalidType, "scope 非法")
	}
	if subjectID <= 0 {
		return nil, newErrDetail(ErrParam, "scope 需要同时传 subject_id")
	}
	subjects, err := s.repo.ListSubjects(ctx, &ListSubjectsReq{})
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]Subject, len(subjects))
	for _, sbj := range subjects {
		byID[sbj.ID] = sbj
	}
	var base Subject
	if subjectID > 0 {
		base = byID[subjectID]
		if base.ID == 0 {
			return nil, newErr(ErrSubjectNotFound)
		}
	}
	allowed := make(map[int64]bool)
	for id := range byID {
		if sc == ScopePerson {
			allowed[id] = id == subjectID
			continue
		}
		if id == subjectID || subjectInTree(byID, subjectID, id) {
			allowed[id] = true
		}
	}
	filtered := make([]Account, 0, len(accounts))
	for _, acc := range accounts {
		if acc.SubjectID == nil || !allowed[*acc.SubjectID] {
			continue
		}
		sbj := byID[*acc.SubjectID]
		if Countable(acc, sbj, sc) {
			filtered = append(filtered, acc)
		}
	}
	// 条目暂无 subject_id，M0 仅在未指定主体视图时计入，避免错误归属。
	return buildOverview(filtered, nil, fx), nil
}

func subjectInTree(subjects map[int64]Subject, rootID, targetID int64) bool {
	for cur := targetID; cur != 0; {
		sbj, ok := subjects[cur]
		if !ok || sbj.ParentID == nil {
			return false
		}
		if *sbj.ParentID == rootID {
			return true
		}
		cur = *sbj.ParentID
	}
	return false
}

// subjectMemberRole 返回用户在主体下的最高角色，未加入返回空。
func (s *Service) subjectMemberRole(ctx context.Context, subjectID, userID int64) (string, error) {
	members, err := s.repo.ListSubjectMembers(ctx, subjectID)
	if err != nil {
		return "", err
	}
	rank := map[string]int{SubjectRoleViewer: 1, SubjectRoleEditor: 2, SubjectRoleOwner: 3}
	best := ""
	for _, m := range members {
		if m.UserID != userID {
			continue
		}
		if best == "" || rank[m.Role] > rank[best] {
			best = m.Role
		}
	}
	return best, nil
}

// CanReadAccount 判断用户是否可读取账户：主体成员、shared 账户或 admin。
func (s *Service) CanReadAccount(ctx context.Context, accountID, userID int64, admin bool) (bool, error) {
	if admin {
		return true, nil
	}
	acc, err := s.GetAccount(ctx, accountID)
	if err != nil {
		return false, err
	}
	// 未归属主体的历史账户保持旧行为，所有具备账户权限的用户可读。
	if acc.SubjectID == nil {
		return true, nil
	}
	members, err := s.repo.ListSubjectMembers(ctx, *acc.SubjectID)
	if err != nil {
		return false, err
	}
	// 主体还没有成员时保持兼容，避免升级后把所有人挡在外面。
	if len(members) == 0 {
		return true, nil
	}
	for _, m := range members {
		if m.UserID == userID {
			return true, nil
		}
	}
	shares, err := s.repo.ListAccountShares(ctx, accountID)
	if err != nil {
		return false, err
	}
	for _, sh := range shares {
		if sh.ExpireAt != nil && sh.ExpireAt.Before(time.Now()) {
			continue
		}
		role, err := s.subjectMemberRole(ctx, sh.SubjectID, userID)
		if err != nil {
			return false, err
		}
		if role != "" {
			return true, nil
		}
	}
	return false, nil
}

// CanWriteAccount 判断用户是否可写账户。
func (s *Service) CanWriteAccount(ctx context.Context, accountID, userID int64, admin bool) (bool, error) {
	if admin {
		return true, nil
	}
	acc, err := s.GetAccount(ctx, accountID)
	if err != nil {
		return false, err
	}
	// 未归属主体的历史账户保持旧行为，所有具备账户权限的用户可写。
	if acc.SubjectID == nil {
		return true, nil
	}
	members, err := s.repo.ListSubjectMembers(ctx, *acc.SubjectID)
	if err != nil {
		return false, err
	}
	// 主体还没有成员时保持兼容。
	if len(members) == 0 {
		return true, nil
	}
	for _, m := range members {
		if m.UserID == userID && (m.Role == SubjectRoleOwner || m.Role == SubjectRoleEditor) {
			return true, nil
		}
	}
	shares, err := s.repo.ListAccountShares(ctx, accountID)
	if err != nil {
		return false, err
	}
	for _, sh := range shares {
		if sh.Permission != SharePermissionWrite || (sh.ExpireAt != nil && sh.ExpireAt.Before(time.Now())) {
			continue
		}
		role, err := s.subjectMemberRole(ctx, sh.SubjectID, userID)
		if err != nil {
			return false, err
		}
		if role == SubjectRoleOwner || role == SubjectRoleEditor {
			return true, nil
		}
	}
	return false, nil
}
