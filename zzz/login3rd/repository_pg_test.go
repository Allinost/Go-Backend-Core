package login3rd

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

// TestRepositoryLogin3rdPostgres 覆盖平台 seed、账号 CRUD 与 session 状态在 PostgreSQL 上的读写。
// 未设置 TEST_DATABASE_URL 时 testutil.OpenPG 会跳过测试。
func TestRepositoryLogin3rdPostgres(t *testing.T) {
	ctx := context.Background()
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)

	// seed 幂等
	require.NoError(t, repo.SeedPlatforms(ctx))
	require.NoError(t, repo.SeedPlatforms(ctx))

	platforms, err := repo.ListPlatforms(ctx)
	require.NoError(t, err)
	require.Len(t, platforms, len(seedPlatforms))

	jd, err := repo.GetPlatform(ctx, "jd")
	require.NoError(t, err)
	require.NotNil(t, jd)
	require.Equal(t, "京东", jd.Name)
	require.NotNil(t, jd.FormCfg)
	require.Equal(t, []string{"pt_key", "pt_pin"}, jd.FormCfg.SuccessCookies)

	expires := time.Now().Add(time.Hour).Truncate(time.Second)
	account, err := repo.CreateAccount(ctx, &Account{
		PlatformID:     "jd",
		Label:          "测试账号",
		Username:       "tester",
		EncryptedPwd:   "enc-pwd",
		EncryptedToken: "enc-token",
		WebhookIDs:     []string{"wh-1"},
		SessionData: &SessionData{
			Cookies: []SessionCookie{{Name: "pt_key", Value: "v"}},
		},
		LoginMethod:      "manual",
		SessionExpiresAt: &expires,
		VerifiedStatus:   "unknown",
		Status:           "active",
	})
	require.NoError(t, err)
	require.NotZero(t, account.ID)
	require.False(t, account.CreatedAt.IsZero())
	require.False(t, account.UpdatedAt.IsZero())

	got, err := repo.GetAccount(ctx, account.ID)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, []string{"wh-1"}, got.WebhookIDs)
	require.NotNil(t, got.SessionData)
	require.Len(t, got.SessionData.Cookies, 1)

	items, hasMore, total, err := repo.ListAccounts(ctx, &ListAccountsReq{Keyword: "测试"})
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.False(t, hasMore)
	require.Equal(t, 1, total)

	require.NoError(t, repo.UpdateAccount(ctx, account.ID, map[string]any{
		"label":  "改名账号",
		"status": "disabled",
	}))
	updated, err := repo.GetAccount(ctx, account.ID)
	require.NoError(t, err)
	require.Equal(t, "改名账号", updated.Label)
	require.Equal(t, "disabled", updated.Status)

	require.NoError(t, repo.UpdateSession(ctx, account.ID, &SessionData{
		Cookies: []SessionCookie{{Name: "pt_key", Value: "v2"}},
	}, &expires, "refresh"))
	refreshed, err := repo.GetAccount(ctx, account.ID)
	require.NoError(t, err)
	require.Equal(t, "valid", refreshed.VerifiedStatus)
	require.NotNil(t, refreshed.LastLoginAt)

	require.NoError(t, repo.TouchSession(ctx, account.ID, expires.Add(time.Hour)))
	require.NoError(t, repo.MarkExpired(ctx, account.ID, "cookie 失效"))
	expired, err := repo.GetAccount(ctx, account.ID)
	require.NoError(t, err)
	require.Equal(t, "expired", expired.VerifiedStatus)
	require.Equal(t, "cookie 失效", expired.LastError)

	require.NoError(t, repo.UpdateVerifiedStatus(ctx, account.ID, "valid"))
	valid, err := repo.GetAccount(ctx, account.ID)
	require.NoError(t, err)
	require.Equal(t, "valid", valid.VerifiedStatus)

	// 登出：清空 session 与登录方式
	require.NoError(t, repo.UpdateAccount(ctx, account.ID, map[string]any{
		"session_data":       nil,
		"session_expires_at": nil,
		"verified_status":    "unknown",
		"login_method":       "",
	}))
	loggedOut, err := repo.GetAccount(ctx, account.ID)
	require.NoError(t, err)
	require.Nil(t, loggedOut.SessionData)
	require.Nil(t, loggedOut.SessionExpiresAt)
	require.Equal(t, "unknown", loggedOut.VerifiedStatus)

	require.NoError(t, repo.DeleteAccount(ctx, account.ID))
	deleted, err := repo.GetAccount(ctx, account.ID)
	require.NoError(t, err)
	require.Nil(t, deleted)
}
