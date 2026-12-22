package financehealth

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/services/migrate"
)

func TestFinanceHealthMigration049Repeatable(t *testing.T) {
	ctx := context.Background()
	_, repo := newPGHealthService(t)

	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	path := filepath.Join(filepath.Dir(file), "..", "..", "migrations", "postgres", "049_finance_health_dismissal_scope.sql")
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	stmts := migrate.SplitSQL(string(content))
	require.NotEmpty(t, stmts)
	for i := 0; i < 2; i++ {
		for _, stmt := range stmts {
			_, err = repo.exec(ctx, stmt)
			require.NoError(t, err, "run 049 statement %d: %s", i, stmt)
		}
	}
}

func TestFinanceHealthDismissalScopePostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGHealthService(t)
	all := AccessScope{All: true}
	userA := AccessScope{UserID: 7}
	userB := AccessScope{UserID: 8}

	var subjectID int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('共享健康主体', 'family', 7, 'active') RETURNING id`).Scan(&subjectID))
	_, err := repo.exec(ctx, `INSERT INTO zzz_fin_subject_member (subject_id, user_id, role)
		VALUES (?, 8, 'editor')`, subjectID)
	require.NoError(t, err)

	var accountA, accountB int64
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted, subject_id)
		VALUES ('用户A忽略目标账户', 'bank_card', 'CNY', 100, 'active', false, ?) RETURNING id`, subjectID).Scan(&accountA))
	require.NoError(t, repo.queryRow(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted, subject_id)
		VALUES ('管理员全局忽略目标账户', 'bank_card', 'CNY', 200, 'active', false, ?) RETURNING id`, subjectID).Scan(&accountB))

	respA, err := svc.Run(ctx, CategoryAccounts, userA)
	require.NoError(t, err)
	findingA := findFinding(t, respA, "accounts.balance_mismatch", strconv.FormatInt(accountA, 10))
	findingB := findFinding(t, respA, "accounts.balance_mismatch", strconv.FormatInt(accountB, 10))

	// 普通用户 A 忽略仅写入 user:7，不影响同主体成员 B 与管理员。
	dismissedA, err := svc.Dismiss(ctx, &DismissReq{
		Key: findingA.Key, DataHash: findingA.DataHash, Note: "A 个人忽略",
	}, "userA", userA)
	require.NoError(t, err)
	require.Equal(t, "user:7", dismissedA.ScopeKey)

	afterA, err := svc.Run(ctx, CategoryAccounts, userA)
	require.NoError(t, err)
	require.True(t, findFinding(t, afterA, "accounts.balance_mismatch", strconv.FormatInt(accountA, 10)).Dismissed)

	afterB, err := svc.Run(ctx, CategoryAccounts, userB)
	require.NoError(t, err)
	require.False(t, findFinding(t, afterB, "accounts.balance_mismatch", strconv.FormatInt(accountA, 10)).Dismissed)

	afterAdmin, err := svc.Run(ctx, CategoryAccounts, all)
	require.NoError(t, err)
	require.False(t, findFinding(t, afterAdmin, "accounts.balance_mismatch", strconv.FormatInt(accountA, 10)).Dismissed)

	// ListDismissals 只加载 global + 当前用户自己的记录。
	listA, err := svc.ListDismissals(ctx, userA)
	require.NoError(t, err)
	require.Len(t, listA, 1)
	require.Equal(t, findingA.Key, listA[0].FindingKey)
	require.Equal(t, "user:7", listA[0].ScopeKey)

	listB, err := svc.ListDismissals(ctx, userB)
	require.NoError(t, err)
	require.Empty(t, listB)

	listAdmin, err := svc.ListDismissals(ctx, all)
	require.NoError(t, err)
	require.Empty(t, listAdmin)

	// 管理员忽略写入 global，对所有用户生效。
	dismissedAdmin, err := svc.Dismiss(ctx, &DismissReq{
		Key: findingB.Key, DataHash: findingB.DataHash, Note: "管理员全局忽略",
	}, "admin", all)
	require.NoError(t, err)
	require.Equal(t, "global", dismissedAdmin.ScopeKey)

	for _, scope := range []AccessScope{userA, userB, all} {
		resp, err := svc.Run(ctx, CategoryAccounts, scope)
		require.NoError(t, err)
		finding := findFinding(t, resp, "accounts.balance_mismatch", strconv.FormatInt(accountB, 10))
		require.True(t, finding.Dismissed)
		require.Equal(t, "管理员全局忽略", finding.DismissNote)
	}

	listA, err = svc.ListDismissals(ctx, userA)
	require.NoError(t, err)
	require.Len(t, listA, 2)
	listB, err = svc.ListDismissals(ctx, userB)
	require.NoError(t, err)
	require.Len(t, listB, 1)
	require.Equal(t, "global", listB[0].ScopeKey)
	listAdmin, err = svc.ListDismissals(ctx, all)
	require.NoError(t, err)
	require.Len(t, listAdmin, 1)
	require.Equal(t, "global", listAdmin[0].ScopeKey)

	var globalCount, user7Count, user8Count int
	require.NoError(t, repo.queryRow(ctx, `SELECT
		COUNT(*) FILTER (WHERE scope_key = 'global')::int,
		COUNT(*) FILTER (WHERE scope_key = 'user:7')::int,
		COUNT(*) FILTER (WHERE scope_key = 'user:8')::int
		FROM zzz_finance_health_dismissal`).Scan(&globalCount, &user7Count, &user8Count))
	require.Equal(t, 1, globalCount)
	require.Equal(t, 1, user7Count)
	require.Equal(t, 0, user8Count)
}
