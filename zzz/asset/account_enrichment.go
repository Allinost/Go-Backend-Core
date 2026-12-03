package asset

import "context"

// validateAccountSubject 校验账户归属主体存在。
func (s *Service) validateAccountSubject(ctx context.Context, subjectID *int64) error {
	if subjectID == nil || *subjectID <= 0 {
		return nil
	}
	if _, err := s.GetSubject(ctx, *subjectID); err != nil {
		return err
	}
	return nil
}

// FilterReadableAccounts 按主体成员/共享关系过滤账户列表。
func (s *Service) FilterReadableAccounts(ctx context.Context, accounts []Account, userID int64, admin bool) ([]Account, error) {
	if admin {
		return accounts, nil
	}
	out := make([]Account, 0, len(accounts))
	for _, acc := range accounts {
		ok, err := s.CanReadAccount(ctx, acc.ID, userID, false)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, acc)
		}
	}
	return out, nil
}

// validateLinkedAccount 校验资金链主账户存在且不形成环。
func (s *Service) validateLinkedAccount(ctx context.Context, selfID int64, linkedID *int64) error {
	if linkedID == nil || *linkedID <= 0 {
		return nil
	}
	seen := map[int64]bool{}
	for cur := *linkedID; cur > 0; {
		if selfID > 0 && cur == selfID {
			return newErr(ErrLinkedAccountCycle)
		}
		if seen[cur] {
			return newErr(ErrLinkedAccountCycle)
		}
		seen[cur] = true
		acc, err := s.repo.GetAccount(ctx, cur)
		if err != nil {
			if isNotFound(err) {
				return newErrDetail(ErrAccountNotFound, "资金链主账户不存在")
			}
			return err
		}
		if acc.Deleted {
			return newErrDetail(ErrAccountNotFound, "资金链主账户已删除")
		}
		if acc.LinkedAccountID == nil {
			break
		}
		cur = *acc.LinkedAccountID
	}
	return nil
}
