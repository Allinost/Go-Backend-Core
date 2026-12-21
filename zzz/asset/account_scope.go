package asset

import "context"

// AccessScope 账户/凭证/流水的访问范围。All=true 表示管理员或受信任内部调用。
type AccessScope struct {
	UserID int64
	All    bool
}

func (s *Service) ensureAccountAccess(ctx context.Context, accountID int64, scope AccessScope, write bool) error {
	if scope.All || accountID <= 0 {
		return nil
	}
	var (
		allowed bool
		err     error
	)
	if write {
		allowed, err = s.CanWriteAccount(ctx, accountID, scope.UserID, false)
	} else {
		allowed, err = s.CanReadAccount(ctx, accountID, scope.UserID, false)
	}
	if err != nil {
		return err
	}
	if !allowed {
		return newErr(ErrForbidden)
	}
	return nil
}

func (s *Service) ensureAccountsAccess(ctx context.Context, accountIDs []int64, scope AccessScope, write bool) error {
	if scope.All {
		return nil
	}
	seen := make(map[int64]bool, len(accountIDs))
	for _, id := range accountIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if err := s.ensureAccountAccess(ctx, id, scope, write); err != nil {
			return err
		}
	}
	return nil
}

// ensureSubjectAccess 校验主体存在且当前用户为所有者/成员；无成员的历史主体保持兼容。
func (s *Service) ensureSubjectAccess(ctx context.Context, subjectID *int64, scope AccessScope) error {
	if scope.All || subjectID == nil || *subjectID <= 0 {
		return nil
	}
	sbj, err := s.repo.GetSubject(ctx, *subjectID)
	if isNotFound(err) {
		return newErr(ErrSubjectNotFound)
	}
	if err != nil {
		return err
	}
	if sbj.Deleted {
		return newErr(ErrSubjectNotFound)
	}
	if sbj.OwnerUserID != nil && *sbj.OwnerUserID == scope.UserID {
		return nil
	}
	members, err := s.repo.ListSubjectMembers(ctx, *subjectID)
	if err != nil {
		return err
	}
	if len(members) == 0 {
		return nil
	}
	for _, m := range members {
		if m.UserID == scope.UserID {
			return nil
		}
	}
	return newErr(ErrForbidden)
}

func (s *Service) ensureJournalAccess(ctx context.Context, j *Journal, scope AccessScope, write bool) error {
	if scope.All || j == nil {
		return nil
	}
	ids := make([]int64, 0, len(j.Postings))
	for _, p := range j.Postings {
		ids = append(ids, p.AccountID)
	}
	if len(ids) == 0 {
		if j.SubjectID != nil && *j.SubjectID > 0 {
			return s.ensureSubjectAccess(ctx, j.SubjectID, scope)
		}
		return newErr(ErrForbidden)
	}
	return s.ensureAccountsAccess(ctx, ids, scope, write)
}

func (s *Service) ensureLedgerAccess(ctx context.Context, l *Ledger, scope AccessScope, write bool) error {
	if scope.All || l == nil || l.AccountID == nil || *l.AccountID <= 0 {
		return nil
	}
	return s.ensureAccountAccess(ctx, *l.AccountID, scope, write)
}

// readableAccountIDs 返回当前范围可读的账户 ID（含已删除账户，避免历史凭证/流水不可见）。
func (s *Service) readableAccountIDs(ctx context.Context, scope AccessScope) ([]int64, error) {
	accounts, err := s.repo.ListAccounts(ctx, &ListAccountsReq{IncludeDeleted: true})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(accounts))
	if scope.All {
		for _, acc := range accounts {
			ids = append(ids, acc.ID)
		}
		return ids, nil
	}
	for _, acc := range accounts {
		ok, err := s.CanReadAccount(ctx, acc.ID, scope.UserID, false)
		if err != nil {
			if isNotFound(err) {
				continue
			}
			return nil, err
		}
		if ok {
			ids = append(ids, acc.ID)
		}
	}
	return ids, nil
}
