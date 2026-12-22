package shopchecker

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

// TestRepositoryShopcheckerPostgres 覆盖商品、价格记录、通知日志与仪表盘在 PostgreSQL 上的读写。
// 未设置 TEST_DATABASE_URL 时 testutil.OpenPG 会跳过测试。
func TestRepositoryShopcheckerPostgres(t *testing.T) {
	ctx := context.Background()
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)

	product, err := repo.CreateProduct(ctx, &Product{
		Name:             "测试商品",
		Platform:         string(PlatformJD),
		URL:              "https://item.jd.com/1.html",
		ImageURL:         "https://img.example/1.jpg",
		TargetPrice:      99.9,
		PriceDropRatio:   5,
		LastStockStatus:  "in_stock",
		CheckInterval:    "1h",
		CronExpr:         "",
		CustomWebhookIDs: []string{"wh-1"},
		Enabled:          true,
	})
	require.NoError(t, err)
	require.NotEmpty(t, product.ID)

	got, err := repo.GetProduct(ctx, product.ID)
	require.NoError(t, err)
	require.Equal(t, product.Name, got.Name)
	require.Equal(t, []string{"wh-1"}, got.CustomWebhookIDs)

	enabled := true
	items, hasMore, total, err := repo.ListProducts(ctx, &ListProductsReq{Keyword: "测试", Enabled: &enabled})
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.False(t, hasMore)
	require.Equal(t, 1, total)

	due, err := repo.FindDueProducts(ctx, 10)
	require.NoError(t, err)
	require.Len(t, due, 1)

	newName := "改名商品"
	remark := "备注"
	updated, err := repo.UpdateProduct(ctx, product.ID, &UpdateProductReq{Name: &newName, Remark: &remark})
	require.NoError(t, err)
	require.Equal(t, newName, updated.Name)
	require.NotNil(t, updated.Remark)
	require.Equal(t, remark, *updated.Remark)

	record, err := repo.SavePriceRecord(ctx, product.ID, 88.8, 100, "测试商品", "in_stock", "", map[string]any{"price": 88.8})
	require.NoError(t, err)
	require.NotZero(t, record.ID)

	records, _, recordTotal, err := repo.ListPriceRecords(ctx, product.ID, &ListPriceRecordsReq{})
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.Equal(t, 1, recordTotal)

	// 价格历史 start/end 按 created_at 过滤。
	oldTime := time.Now().Add(-48 * time.Hour).UTC()
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_shopchecker_price_records
		(product_id, price, original_price, title, stock_status, is_notified, error_msg, created_at)
		VALUES ($1, 77.7, 0, '', 'in_stock', false, '', $2)`, product.ID, oldTime)
	require.NoError(t, err)

	rangeStart := oldTime.Add(-time.Hour)
	rangeEnd := oldTime.Add(time.Hour)
	oldRecords, _, oldTotal, err := repo.ListPriceRecords(ctx, product.ID, &ListPriceRecordsReq{
		StartAt: &rangeStart, EndAt: &rangeEnd,
	})
	require.NoError(t, err)
	require.Len(t, oldRecords, 1)
	require.Equal(t, 1, oldTotal)
	require.InDelta(t, 77.7, oldRecords[0].Price, 1e-4)

	recentStart := time.Now().Add(-time.Hour)
	recentEnd := time.Now().Add(time.Hour)
	recentRecords, _, recentTotal, err := repo.ListPriceRecords(ctx, product.ID, &ListPriceRecordsReq{
		StartAt: &recentStart, EndAt: &recentEnd,
	})
	require.NoError(t, err)
	require.Len(t, recentRecords, 1)
	require.Equal(t, 1, recentTotal)
	require.InDelta(t, 88.8, recentRecords[0].Price, 1e-4)

	require.NoError(t, repo.MarkPriceRecordNotified(ctx, record.ID))

	require.NoError(t, repo.SaveNotificationLog(ctx, &NotificationLog{
		ProductID:      product.ID,
		PriceRecordID:  record.ID,
		WebhookIDs:     []string{"wh-1"},
		OldPrice:       100,
		NewPrice:       88.8,
		OldStockStatus: "in_stock",
		NewStockStatus: "in_stock",
		NotifyType:     "price_drop",
		ResultSummary:  string(SummaryAllSuccess),
	}))

	logs, _, logTotal, err := repo.ListNotificationLogs(ctx, product.ID, &ListNotificationLogsReq{})
	require.NoError(t, err)
	require.Len(t, logs, 1)
	require.Equal(t, 1, logTotal)

	stats, err := repo.GetDashboardStats(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, stats.TotalProducts)
	require.Equal(t, 1, stats.EnabledProducts)
	require.Equal(t, 1, stats.TodayChecks)
	require.Equal(t, 1, stats.TodayNotified)
	require.Len(t, stats.RecentDrops, 1)

	checks, drops, err := repo.GetProductStats(ctx, product.ID)
	require.NoError(t, err)
	require.Equal(t, 2, checks)
	require.Equal(t, 1, drops)

	require.NoError(t, repo.DeleteProduct(ctx, product.ID))
	_, err = repo.GetProduct(ctx, product.ID)
	require.Error(t, err)
}
