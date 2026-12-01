package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

func TestGoodserTableSpecs(t *testing.T) {
	const want = 19
	seen := make(map[string]bool)
	var got int
	for _, spec := range tableSpecs {
		if !strings.HasPrefix(spec.Source, "zzz_goodser_") {
			continue
		}
		got++
		if spec.Source != spec.Target {
			t.Errorf("Goodser 源/目标表名不一致: %s -> %s", spec.Source, spec.Target)
		}
		if seen[spec.Target] {
			t.Errorf("Goodser 表重复: %s", spec.Target)
		}
		seen[spec.Target] = true
	}
	if got != want {
		t.Fatalf("Goodser 表数量 = %d, 期望 %d", got, want)
	}
}

func TestScopedTableSpecs(t *testing.T) {
	if got := len(scopedTableSpecs("all")); got != len(tableSpecs) {
		t.Fatalf("scope=all 应返回全部 %d 张表, 实际 %d", len(tableSpecs), got)
	}
	goodser := scopedTableSpecs("goodser")
	if len(goodser) != 19 {
		t.Fatalf("scope=goodser 应返回 19 张表, 实际 %d", len(goodser))
	}
	for _, spec := range goodser {
		if !strings.HasPrefix(spec.Target, "zzz_goodser_") {
			t.Fatalf("scope=goodser 混入非 Goodser 表: %s", spec.Target)
		}
	}
	if scopedTableSpecs("unknown") != nil {
		t.Fatal("未知 scope 应返回 nil")
	}
}

func TestBusinessScopeTableSpecs(t *testing.T) {
	cases := []struct {
		scope  string
		prefix string
		want   int
	}{
		{"shopchecker", "zzz_shopchecker_", 3},
		{"login3rd", "zzz_login3rd_", 2},
		{"ia", "zzz_ia_", 13},
	}
	for _, tc := range cases {
		t.Run(tc.scope, func(t *testing.T) {
			specs := scopedTableSpecs(tc.scope)
			require.Len(t, specs, tc.want)
			seen := make(map[string]bool)
			for _, spec := range specs {
				require.True(t, strings.HasPrefix(spec.Target, tc.prefix), "scope=%s 混入 %s", tc.scope, spec.Target)
				require.Equal(t, spec.Source, spec.Target)
				require.False(t, seen[spec.Target], "表重复: %s", spec.Target)
				seen[spec.Target] = true
			}
		})
	}
}

func TestAllTargetsExistInMigration(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "migrations", "postgres", "*.sql"))
	require.NoError(t, err)
	var all strings.Builder
	for _, f := range files {
		data, err := os.ReadFile(f)
		require.NoError(t, err)
		all.Write(data)
	}
	sql := all.String()
	for _, spec := range tableSpecs {
		if !strings.Contains(sql, "CREATE TABLE IF NOT EXISTS "+spec.Target) {
			t.Errorf("PostgreSQL 迁移缺少表: %s", spec.Target)
		}
	}
}

func TestGoodserTargetsExistInMigration(t *testing.T) {
	path := filepath.Join("..", "..", "migrations", "postgres", "008_goodser.sql")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取迁移失败: %v", err)
	}
	sql := string(data)
	for _, spec := range tableSpecs {
		if !strings.HasPrefix(spec.Target, "zzz_goodser_") {
			continue
		}
		if !strings.Contains(sql, "CREATE TABLE IF NOT EXISTS "+spec.Target) {
			t.Errorf("迁移 008 缺少表: %s", spec.Target)
		}
	}
}

func TestSourceWallTime(t *testing.T) {
	old := sourceLocation
	sourceLocation = time.FixedZone("CST", 8*3600)
	defer func() { sourceLocation = old }()

	base := time.Date(2026, 11, 26, 2, 0, 0, 0, time.UTC)

	cases := []struct {
		name string
		in   any
		want time.Time
		ok   bool
	}{
		{"bytes", []byte("2026-11-26 10:00:00"), base, true},
		{"string", "2026-11-26 10:00:00", base, true},
		{"fraction", "2026-11-26 10:00:00.500", base.Add(500 * time.Millisecond), true},
		{"time", time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC), base, true},
		{"zero-date", "0000-00-00 00:00:00", time.Time{}, false},
		{"empty", "", time.Time{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := sourceWallTime(tc.in)
			if ok != tc.ok {
				t.Fatalf("ok = %v, 期望 %v", ok, tc.ok)
			}
			if !ok {
				return
			}
			if !got.Equal(tc.want) {
				t.Fatalf("got %s, 期望 %s", got.UTC(), tc.want)
			}
		})
	}
}

func TestNormalizeValueTimestamptz(t *testing.T) {
	old := sourceLocation
	sourceLocation = time.FixedZone("CST", 8*3600)
	defer func() { sourceLocation = old }()

	got, ok := normalizeValue([]byte("2026-11-26 10:00:00"), "timestamptz").(time.Time)
	if !ok {
		t.Fatal("timestamptz 未转换为 time.Time")
	}
	want := time.Date(2026, 11, 26, 2, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("got %s, 期望 %s", got.UTC(), want)
	}
}

func TestNormalizeMigratedImageURL(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want any
	}{
		{
			name: "presigned",
			in:   []byte("https://fs.example.com/goodser/images/a.png?X-Amz-Signature=abc&X-Amz-Expires=604800"),
			want: "https://fs.example.com/goodser/images/a.png",
		},
		{
			name: "fragment",
			in:   "https://fs.example.com/goodser/images/a.png#frag",
			want: "https://fs.example.com/goodser/images/a.png",
		},
		{
			name: "other-host",
			in:   "https://cdn.example.com/a.png?x=1",
			want: "https://cdn.example.com/a.png?x=1",
		},
		{
			name: "nil",
			in:   nil,
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeMigratedImageURL(tc.in)
			if got != tc.want {
				t.Fatalf("got %#v, 期望 %#v", got, tc.want)
			}
		})
	}
}

// TestCorePublicScopeTableSpecs 验证 core / public / business 范围。
func TestCorePublicScopeTableSpecs(t *testing.T) {
	cases := []struct {
		scope string
		want  int
	}{
		{"core", 7},
		{"public", 7},
		{"business", 37},
	}
	for _, tc := range cases {
		t.Run(tc.scope, func(t *testing.T) {
			require.Len(t, scopedTableSpecs(tc.scope), tc.want)
		})
	}
}

// TestLoadCoreNaturalKeys 验证 V2 用户/权限/API Key 在 V3 已有记录时按自然键映射，
// 不覆盖 V3 admin，也不会把 Tom 的角色挂到 admin 上。
func TestLoadCoreNaturalKeys(t *testing.T) {
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))

	// 模拟 V3 已有 admin 用户、权限与角色关联。
	_, err := db.Exec(`INSERT INTO users (username, password, nickname) VALUES ('admin', 'x', '管理员')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO roles (name) VALUES ('admin'), ('user') ON CONFLICT DO NOTHING`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO permissions (name) VALUES ('*:*') ON CONFLICT DO NOTHING`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO role_permissions (role, permission_id) SELECT 'admin', id FROM permissions WHERE name = '*:*' ON CONFLICT DO NOTHING`)
	require.NoError(t, err)

	dump := map[string][]map[string]any{
		"users": {
			{"id": float64(1), "username": "Tom", "password": "tom", "nickname": "Tom"},
			{"id": float64(17), "username": "goodser-integration", "password": "bot", "nickname": "Bot"},
		},
		"role_models": {
			{"name": "admin"},
			{"name": "user"},
		},
		"permissions": {
			{"id": float64(1), "name": "*:*", "resource": "*", "action": "*"},
			{"id": float64(2), "name": "task:read", "resource": "task", "action": "read"},
		},
		"role_permissions": {
			{"id": float64(1), "role": "admin", "permission_id": float64(1)},
			{"id": float64(2), "role": "user", "permission_id": float64(2)},
		},
		"user_roles": {
			{"id": float64(1), "user_id": float64(1), "role": "admin"},
			{"id": float64(2), "user_id": float64(17), "role": "user"},
		},
		"api_keys": {
			{"id": float64(1), "name": "bot-key", "key_prefix": "gbk_bot", "key_hash": "hash-bot", "user_id": float64(17)},
		},
	}

	require.NoError(t, loadData(context.Background(), db, dump, scopedTableSpecs("core")))

	var adminID, tomID, botID int64
	require.NoError(t, db.QueryRow(`SELECT id FROM users WHERE username = 'admin'`).Scan(&adminID))
	require.NoError(t, db.QueryRow(`SELECT id FROM users WHERE username = 'Tom'`).Scan(&tomID))
	require.NoError(t, db.QueryRow(`SELECT id FROM users WHERE username = 'goodser-integration'`).Scan(&botID))
	require.NotEqual(t, adminID, tomID)
	require.NotEqual(t, adminID, botID)

	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM permissions`).Scan(&count))
	require.Equal(t, 2, count)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM role_permissions`).Scan(&count))
	require.Equal(t, 2, count)

	var roleUserID int64
	require.NoError(t, db.QueryRow(`SELECT user_id FROM user_roles WHERE role = 'admin' AND user_id = $1`, tomID).Scan(&roleUserID))
	require.Equal(t, tomID, roleUserID)

	var keyUserID int64
	require.NoError(t, db.QueryRow(`SELECT user_id FROM api_keys WHERE key_hash = 'hash-bot'`).Scan(&keyUserID))
	require.Equal(t, botID, keyUserID)
}

// TestLoadBusinessModuleRows 验证 shopchecker / login3rd / ia 的 JSON dump 导入：
// JSON 数字（float64）、布尔、JSONB、timestamptz 与 identity 序列。
func TestLoadBusinessModuleRows(t *testing.T) {
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))

	dump := map[string][]map[string]any{
		"zzz_shopchecker_products": {
			{
				"id":                 "sp-1",
				"name":               "测试商品",
				"platform":           "jd",
				"url":                "https://item.jd.com/1.html",
				"target_price":       float64(88.8),
				"custom_webhook_ids": []byte(`["wh-1"]`),
				"enabled":            []byte("1"),
				"created_at":         []byte("2026-11-26 10:00:00"),
				"updated_at":         []byte("2026-11-26 10:00:00"),
			},
		},
		"zzz_shopchecker_price_records": {
			{
				"id":          float64(1),
				"product_id":  "sp-1",
				"price":       float64(88.8),
				"is_notified": []byte("0"),
				"raw_data":    []byte(`{"price":88.8}`),
				"created_at":  []byte("2026-11-26 10:00:00"),
			},
		},
		"zzz_login3rd_platforms": {
			{
				"id":          "jd",
				"name":        "京东",
				"category":    "shopping",
				"login_type":  "browser",
				"has_auto":    []byte("0"),
				"login_url":   "https://passport.jd.com/new/login.aspx",
				"home_url":    "https://www.jd.com",
				"form_config": []byte(`{"success_cookies":["pt_key","pt_pin"]}`),
				"created_at":  []byte("2026-11-26 10:00:00"),
			},
		},
		"zzz_login3rd_accounts": {
			{
				"id":                 float64(1),
				"platform_id":        "jd",
				"label":              "测试账号",
				"username":           "tester",
				"encrypted_password": "enc",
				"encrypted_token":    "tok",
				"webhook_ids":        []byte(`["wh-1"]`),
				"session_data":       []byte(`{"cookies":[]}`),
				"verified_status":    "unknown",
				"status":             "active",
				"created_at":         []byte("2026-11-26 10:00:00"),
				"updated_at":         []byte("2026-11-26 10:00:00"),
			},
		},
		"zzz_ia_accounts": {
			{
				"id":          "ia-1",
				"name":        "测试账户",
				"type":        "broker",
				"broker":      "测试券商",
				"currency":    "CNY",
				"cost_method": "wa",
				"status":      "active",
				"created_at":  []byte("2026-11-26 10:00:00"),
				"updated_at":  []byte("2026-11-26 10:00:00"),
			},
		},
	}

	require.NoError(t, loadData(context.Background(), db, dump, scopedTableSpecs("shopchecker")))
	require.NoError(t, loadData(context.Background(), db, dump, scopedTableSpecs("login3rd")))
	require.NoError(t, loadData(context.Background(), db, dump, scopedTableSpecs("ia")))

	var enabled bool
	var webhooks string
	require.NoError(t, db.QueryRow(`SELECT enabled, custom_webhook_ids::text FROM zzz_shopchecker_products WHERE id = 'sp-1'`).Scan(&enabled, &webhooks))
	require.True(t, enabled)
	require.JSONEq(t, `["wh-1"]`, webhooks)

	var priceID int64
	var rawData string
	require.NoError(t, db.QueryRow(`SELECT id, raw_data::text FROM zzz_shopchecker_price_records WHERE product_id = 'sp-1'`).Scan(&priceID, &rawData))
	require.Equal(t, int64(1), priceID)
	require.JSONEq(t, `{"price":88.8}`, rawData)

	var formConfig string
	require.NoError(t, db.QueryRow(`SELECT form_config::text FROM zzz_login3rd_platforms WHERE id = 'jd'`).Scan(&formConfig))
	require.JSONEq(t, `{"success_cookies":["pt_key","pt_pin"]}`, formConfig)

	var accountID int64
	require.NoError(t, db.QueryRow(`SELECT id FROM zzz_login3rd_accounts WHERE label = '测试账号'`).Scan(&accountID))
	require.Equal(t, int64(1), accountID)

	var iaName string
	require.NoError(t, db.QueryRow(`SELECT name FROM zzz_ia_accounts WHERE id = 'ia-1'`).Scan(&iaName))
	require.Equal(t, "测试账户", iaName)
}

// 时区换算、图片 URL 去签名、jsonb、identity 显式 ID 与序列重置。
func TestLoadGoodserRows(t *testing.T) {
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))

	dump := map[string][]map[string]any{
		"zzz_goodser_inventories": {
			{
				"id":         "inv-1",
				"name":       "主目录",
				"sort_order": int64(1),
				"created_at": []byte("2026-11-26 10:00:00"),
			},
		},
		"zzz_goodser_products": {
			{
				"id":                "p-1",
				"inventory_id":      "inv-1",
				"code":              "A-01-0001-0000-C",
				"main_zone":         "A",
				"sub_zone":          "01",
				"seq_number":        int64(1),
				"quantity":          int64(2),
				"reserved_quantity": int64(0),
				"status_code":       "C",
				"name":              "徽章",
				"image_url":         []byte("https://fs.example.com/goodser/images/p1.png?X-Amz-Signature=x"),
				"images":            []byte(`["https://fs.example.com/goodser/images/p1.png"]`),
				"tags":              []byte(`["限量"]`),
				"created_at":        []byte("2026-11-26 10:00:00"),
				"updated_at":        []byte("2026-11-26 10:00:00"),
			},
		},
		"zzz_goodser_stock_movements": {
			{
				"id":             int64(1),
				"inventory_id":   "inv-1",
				"product_id":     "p-1",
				"quantity_delta": int64(0),
				"reserved_delta": int64(-1),
				"quantity_after": int64(2),
				"reserved_after": int64(0),
				"reason":         "outbound_confirm",
				"created_at":     []byte("2026-11-26 10:00:00"),
			},
		},
	}

	require.NoError(t, loadData(context.Background(), db, dump, scopedTableSpecs("goodser")))

	// MySQL 10:00 (+08) → timestamptz 02:00Z
	var createdAt time.Time
	require.NoError(t, db.QueryRow(`SELECT created_at FROM zzz_goodser_products WHERE id = 'p-1'`).Scan(&createdAt))
	require.Equal(t, time.Date(2026, 11, 26, 2, 0, 0, 0, time.UTC), createdAt.UTC())

	// 预签名参数已去掉
	var imageURL string
	require.NoError(t, db.QueryRow(`SELECT image_url FROM zzz_goodser_products WHERE id = 'p-1'`).Scan(&imageURL))
	require.Equal(t, "https://fs.example.com/goodser/images/p1.png", imageURL)

	// identity 显式插入后序列已重置，下一次自增不会冲突
	var lastValue int64
	require.NoError(t, db.QueryRow(`SELECT last_value FROM zzz_goodser_stock_movements_id_seq`).Scan(&lastValue))
	require.GreaterOrEqual(t, lastValue, int64(2))

	// 业务校验器应通过
	require.NoError(t, verifyGoodser(context.Background(), db))
}
