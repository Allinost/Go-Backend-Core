package login3rd

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
)

// Repository 数据库操作层
type Repository struct {
	db *dbutil.RebindDB
}

// NewRepository 创建 Repository，SQL 保留 ? 占位符，由 RebindDB 改写为 PostgreSQL 的 $n。
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: dbutil.NewRebindDB(db)}
}

// ---------- Platform ----------

// ListPlatforms 列出所有平台
func (r *Repository) ListPlatforms(ctx context.Context) ([]Platform, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, category, login_type, has_auto, login_url, home_url, form_config, icon_url, created_at
		 FROM zzz_login3rd_platforms ORDER BY category, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPlatforms(rows)
}

// GetPlatform 获取单个平台
func (r *Repository) GetPlatform(ctx context.Context, id string) (*Platform, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, name, category, login_type, has_auto, login_url, home_url, form_config, icon_url, created_at
		 FROM zzz_login3rd_platforms WHERE id = ?`, id)
	return scanPlatform(row)
}

// SeedPlatforms 初始化平台数据
func (r *Repository) SeedPlatforms(ctx context.Context) error {
	for _, p := range seedPlatforms {
		formJSON, _ := json.Marshal(p.FormCfg)
		var formStr *string
		if string(formJSON) != "null" {
			s := string(formJSON)
			formStr = &s
		}
		_, err := r.db.ExecContext(ctx,
			`INSERT INTO zzz_login3rd_platforms
			 (id, name, category, login_type, has_auto, login_url, home_url, form_config)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT (id) DO UPDATE SET
			 has_auto    = EXCLUDED.has_auto,
			 form_config = EXCLUDED.form_config,
			 login_url   = EXCLUDED.login_url,
			 home_url    = EXCLUDED.home_url`,
			p.ID, p.Name, p.Category, p.LoginType, p.HasAuto, p.LoginURL, p.HomeURL, formStr)
		if err != nil {
			return fmt.Errorf("seed platform %s 失败: %w", p.ID, err)
		}
	}
	return nil
}

// seedPlatforms 预置平台数据
var seedPlatforms = []struct {
	ID        string
	Name      string
	Category  string
	LoginType string
	HasAuto   bool
	LoginURL  string
	HomeURL   string
	FormCfg   *FormConfig
}{
	{
		ID: "jd", Name: "京东", Category: "shopping", LoginType: "browser", HasAuto: false,
		LoginURL: "https://passport.jd.com/new/login.aspx?ReturnUrl=https%3A%2F%2Fwww.jd.com",
		HomeURL:  "https://www.jd.com",
		FormCfg: &FormConfig{
			SuccessCookies:   []string{"pt_key", "pt_pin"},
			SuccessURLPrefix: "https://www.jd.com",
			MaxAutoRetry:     3,
		},
	},
	{
		ID: "qixian", Name: "七鲜", Category: "shopping", LoginType: "browser", HasAuto: false,
		// 七鲜与京东共用 pt_key/pt_pin，登录统一走京东通行证，一次登录即可复用。
		LoginURL: "https://passport.jd.com/new/login.aspx?ReturnUrl=https%3A%2F%2Fwww.jd.com",
		HomeURL:  "https://www.jd.com",
		FormCfg: &FormConfig{
			SuccessCookies:   []string{"pt_key", "pt_pin"},
			SuccessURLPrefix: "https://www.jd.com",
			MaxAutoRetry:     3,
		},
	},
	{
		ID: "jdm", Name: "京东移动版", Category: "shopping", LoginType: "browser", HasAuto: false,
		LoginURL: "https://passport.jd.com/new/login.aspx?ReturnUrl=https%3A%2F%2Fwww.jd.com",
		HomeURL:  "https://m.jd.com",
		FormCfg: &FormConfig{
			SuccessCookies:   []string{"pt_key", "pt_pin"},
			SuccessURLPrefix: "https://m.jd.com",
			MaxAutoRetry:     3,
		},
	},
	{
		ID: "taobao", Name: "淘宝", Category: "shopping", LoginType: "browser", HasAuto: false,
		LoginURL: "https://login.taobao.com/member/login.jhtml",
		HomeURL:  "https://www.taobao.com",
		FormCfg: &FormConfig{
			// unb 为用户数字 ID，登录成功后才会出现；同时允许页面离开登录域后按已知登录 Cookie 判定。
			SuccessCookies: []string{"unb"},
			MaxAutoRetry:   1,
		},
	},
	{
		ID: "tmall", Name: "天猫", Category: "shopping", LoginType: "browser", HasAuto: false,
		// 天猫与淘宝共用登录态（unb/_tb_token_ 等），这里保留独立平台入口便于商品分类。
		LoginURL: "https://login.taobao.com/member/login.jhtml",
		HomeURL:  "https://www.tmall.com",
		FormCfg: &FormConfig{
			SuccessCookies: []string{"unb"},
			MaxAutoRetry:   1,
		},
	},
	{
		ID: "pdd", Name: "拼多多", Category: "shopping", LoginType: "browser", HasAuto: false,
		// 价格采集走消费者端 mobile.yangkeduo.com，不能使用商家后台 mms.pinduoduo.com 登录。
		LoginURL: "https://mobile.yangkeduo.com/login.html",
		HomeURL:  "https://mobile.yangkeduo.com",
		FormCfg: &FormConfig{
			SuccessCookies: []string{"pdd_user_id"},
			MaxAutoRetry:   1,
		},
	},
	{
		ID: "meituan", Name: "美团", Category: "life", LoginType: "browser", HasAuto: false,
		// 团购与酒店共用美团账号登录态；采集走消费者端页面。
		LoginURL: "https://passport.meituan.com/account/unitivelogin",
		HomeURL:  "https://www.meituan.com",
		FormCfg: &FormConfig{
			SuccessCookies:   []string{"token2"},
			SuccessURLPrefix: "https://www.meituan.com",
			MaxAutoRetry:     1,
		},
	},
	{
		ID: "meituan_hotel", Name: "美团酒店", Category: "life", LoginType: "browser", HasAuto: false,
		LoginURL: "https://passport.meituan.com/account/unitivelogin",
		HomeURL:  "https://hotel.meituan.com",
		FormCfg: &FormConfig{
			SuccessCookies:   []string{"token2"},
			SuccessURLPrefix: "https://hotel.meituan.com",
			MaxAutoRetry:     1,
		},
	},
	{
		ID: "meituan_groupbuy", Name: "美团团购", Category: "life", LoginType: "browser", HasAuto: false,
		LoginURL: "https://passport.meituan.com/account/unitivelogin",
		HomeURL:  "https://www.meituan.com",
		FormCfg: &FormConfig{
			SuccessCookies:   []string{"token2"},
			SuccessURLPrefix: "https://www.meituan.com",
			MaxAutoRetry:     1,
		},
	},
	{
		ID: "_1688", Name: "1688", Category: "shopping", LoginType: "browser", HasAuto: true,
		LoginURL: "https://login.1688.com",
		HomeURL:  "https://www.1688.com",
		FormCfg: &FormConfig{
			UsernameSelector: `#username`,
			PasswordSelector: `#password`,
			SubmitSelector:   `#login-btn`,
			SuccessURLPrefix: "https://www.1688.com",
			MaxAutoRetry:     3,
		},
	},
	{
		ID: "tjupt", Name: "TJUPT", Category: "pt", LoginType: "browser", HasAuto: true,
		LoginURL: "https://tjupt.org/login.php",
		HomeURL:  "https://tjupt.org",
		FormCfg: &FormConfig{
			UsernameSelector: `#username`,
			PasswordSelector: `#password`,
			SubmitSelector:   `input[type="submit"]`,
			SuccessURLPrefix: "https://tjupt.org/index",
			MaxAutoRetry:     2,
		},
	},
}

// ---------- Account ----------

// CreateAccount 创建账号
func (r *Repository) CreateAccount(ctx context.Context, a *Account) (*Account, error) {
	webhookJSON, _ := json.Marshal(a.WebhookIDs)
	sessionJSON, _ := json.Marshal(a.SessionData)
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO zzz_login3rd_accounts
		 (platform_id, label, username, encrypted_password, encrypted_token, webhook_ids,
		  session_data, login_method, session_expires_at, last_verified_at, verified_status,
		  status, last_login_at, last_error)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 RETURNING id, created_at, updated_at`,
		a.PlatformID, a.Label, a.Username, a.EncryptedPwd, a.EncryptedToken,
		nullJSON(webhookJSON), nullJSON(sessionJSON),
		a.LoginMethod, a.SessionExpiresAt, a.LastVerifiedAt, a.VerifiedStatus,
		a.Status, a.LastLoginAt, a.LastError).Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return a, nil
}

// GetAccount 获取单个账号
func (r *Repository) GetAccount(ctx context.Context, id int64) (*Account, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, platform_id, label, username, encrypted_password, encrypted_token,
		       webhook_ids, session_data, login_method, session_expires_at,
		       last_verified_at, verified_status, status, last_login_at, last_error,
		       created_at, updated_at
		FROM zzz_login3rd_accounts WHERE id = ?`, id)
	return scanAccount(row)
}

// GetAccountByPlatform 按平台标识获取账号列表
func (r *Repository) GetAccountByPlatform(ctx context.Context, platformID string) ([]Account, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, platform_id, label, username, encrypted_password, encrypted_token,
		       webhook_ids, session_data, login_method, session_expires_at,
		       last_verified_at, verified_status, status, last_login_at, last_error,
		       created_at, updated_at
		FROM zzz_login3rd_accounts WHERE platform_id = ? ORDER BY id`, platformID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAccounts(rows)
}

// ListAccounts 分页查询账号列表
func (r *Repository) ListAccounts(ctx context.Context, req *ListAccountsReq) ([]Account, bool, int, error) {
	req.Normalize()

	where := "WHERE 1=1"
	args := []any{}
	if req.PlatformID != "" {
		where += " AND platform_id = ?"
		args = append(args, req.PlatformID)
	}
	if req.Status != "" {
		where += " AND status = ?"
		args = append(args, req.Status)
	}
	if req.Keyword != "" {
		where += " AND (label ILIKE ? OR username ILIKE ?)"
		kw := "%" + req.Keyword + "%"
		args = append(args, kw, kw)
	}

	var total int
	r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM zzz_login3rd_accounts `+where, args...).Scan(&total)

	rows, err := r.db.QueryContext(ctx, `
		SELECT id, platform_id, label, username, encrypted_password, encrypted_token,
		       webhook_ids, session_data, login_method, session_expires_at,
		       last_verified_at, verified_status, status, last_login_at, last_error,
		       created_at, updated_at
		FROM zzz_login3rd_accounts `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		append(args, req.PageSize, req.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()
	items, err := scanAccounts(rows)
	if err != nil {
		return nil, false, 0, err
	}
	hasMore := len(items) >= req.PageSize
	return items, hasMore, total, nil
}

// UpdateAccount 更新账号信息
func (r *Repository) UpdateAccount(ctx context.Context, id int64, updates map[string]any) error {
	if len(updates) == 0 {
		return nil
	}
	setClauses := ""
	args := []any{}
	for k, v := range updates {
		if setClauses != "" {
			setClauses += ", "
		}
		setClauses += k + " = ?"
		args = append(args, v)
	}
	args = append(args, id)
	_, err := r.db.ExecContext(ctx, `UPDATE zzz_login3rd_accounts SET `+setClauses+` WHERE id = ?`, args...)
	return err
}

// DeleteAccount 删除账号
func (r *Repository) DeleteAccount(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM zzz_login3rd_accounts WHERE id = ?`, id)
	return err
}

// UpdateSession 更新 session 数据
func (r *Repository) UpdateSession(ctx context.Context, id int64, sessionData *SessionData, expiresAt *time.Time, method string) error {
	sessionJSON, _ := json.Marshal(sessionData)
	_, err := r.db.ExecContext(ctx,
		`UPDATE zzz_login3rd_accounts SET session_data = ?, login_method = ?,
		 session_expires_at = ?, last_login_at = NOW(), verified_status = 'valid', status = 'active', last_error = ''
		 WHERE id = ?`,
		nullJSON(sessionJSON), method, expiresAt, id)
	return err
}

// UpdateVerifiedStatus 更新验证状态
func (r *Repository) UpdateVerifiedStatus(ctx context.Context, id int64, status string) error {
	if status == "valid" {
		_, err := r.db.ExecContext(ctx,
			`UPDATE zzz_login3rd_accounts SET verified_status = 'valid', status = 'active', last_verified_at = NOW(), last_error = '' WHERE id = ?`,
			id)
		return err
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE zzz_login3rd_accounts SET verified_status = ?, last_verified_at = NOW() WHERE id = ?`,
		status, id)
	return err
}

// TouchSession 标记 session 使用成功：刷新验证时间并顺延会话有效期（供价格采集成功后调用）
func (r *Repository) TouchSession(ctx context.Context, id int64, expiresAt time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE zzz_login3rd_accounts SET verified_status = 'valid', status = 'active',
		 last_verified_at = NOW(), last_error = '', session_expires_at = ?
		 WHERE id = ?`,
		expiresAt, id)
	return err
}

// MarkExpired 标记账号 session 为过期
func (r *Repository) MarkExpired(ctx context.Context, id int64, errMsg string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE zzz_login3rd_accounts SET verified_status = 'expired', status = 'expired', last_error = ? WHERE id = ?`,
		errMsg, id)
	return err
}

// ---------- scanner helpers ----------

func scanPlatforms(rows *sql.Rows) ([]Platform, error) {
	var items []Platform
	for rows.Next() {
		var p Platform
		var formStr *string
		var iconURL *string
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.LoginType, &p.HasAuto,
			&p.LoginURL, &p.HomeURL, &formStr, &iconURL, &p.CreatedAt); err != nil {
			return nil, err
		}
		if formStr != nil && *formStr != "" {
			json.Unmarshal([]byte(*formStr), &p.FormCfg)
		}
		if iconURL != nil {
			p.IconURL = *iconURL
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func scanPlatform(row *sql.Row) (*Platform, error) {
	var p Platform
	var formStr *string
	var iconURL *string
	if err := row.Scan(&p.ID, &p.Name, &p.Category, &p.LoginType, &p.HasAuto,
		&p.LoginURL, &p.HomeURL, &formStr, &iconURL, &p.CreatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if formStr != nil && *formStr != "" {
		json.Unmarshal([]byte(*formStr), &p.FormCfg)
	}
	if iconURL != nil {
		p.IconURL = *iconURL
	}
	return &p, nil
}

func scanAccounts(rows *sql.Rows) ([]Account, error) {
	var items []Account
	for rows.Next() {
		a, err := scanAccountFromRow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *a)
	}
	return items, rows.Err()
}

func scanAccount(row *sql.Row) (*Account, error) {
	var a Account
	return scanAccountFromScanner(row, &a)
}

type scanner interface {
	Scan(dest ...any) error
}

func scanAccountFromScanner(s scanner, a *Account) (*Account, error) {
	var webhookJSON, sessionJSON *string
	var loginMethod, lastError *string
	var sessionExpiresAt, lastVerifiedAt, lastLoginAt *time.Time
	if err := s.Scan(&a.ID, &a.PlatformID, &a.Label, &a.Username, &a.EncryptedPwd, &a.EncryptedToken,
		&webhookJSON, &sessionJSON, &loginMethod, &sessionExpiresAt,
		&lastVerifiedAt, &a.VerifiedStatus, &a.Status, &lastLoginAt, &lastError,
		&a.CreatedAt, &a.UpdatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if webhookJSON != nil && *webhookJSON != "" {
		json.Unmarshal([]byte(*webhookJSON), &a.WebhookIDs)
	}
	if sessionJSON != nil && *sessionJSON != "" {
		json.Unmarshal([]byte(*sessionJSON), &a.SessionData)
	}
	if loginMethod != nil {
		a.LoginMethod = *loginMethod
	}
	if sessionExpiresAt != nil {
		a.SessionExpiresAt = sessionExpiresAt
	}
	if lastVerifiedAt != nil {
		a.LastVerifiedAt = lastVerifiedAt
	}
	if lastLoginAt != nil {
		a.LastLoginAt = lastLoginAt
	}
	if lastError != nil {
		a.LastError = *lastError
	}
	return a, nil
}

func scanAccountFromRow(rows *sql.Rows) (*Account, error) {
	var a Account
	var webhookJSON, sessionJSON *string
	var loginMethod, lastError *string
	var sessionExpiresAt, lastVerifiedAt, lastLoginAt *time.Time
	if err := rows.Scan(&a.ID, &a.PlatformID, &a.Label, &a.Username, &a.EncryptedPwd, &a.EncryptedToken,
		&webhookJSON, &sessionJSON, &loginMethod, &sessionExpiresAt,
		&lastVerifiedAt, &a.VerifiedStatus, &a.Status, &lastLoginAt, &lastError,
		&a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	if webhookJSON != nil && *webhookJSON != "" {
		json.Unmarshal([]byte(*webhookJSON), &a.WebhookIDs)
	}
	if sessionJSON != nil && *sessionJSON != "" {
		json.Unmarshal([]byte(*sessionJSON), &a.SessionData)
	}
	if loginMethod != nil {
		a.LoginMethod = *loginMethod
	}
	if sessionExpiresAt != nil {
		a.SessionExpiresAt = sessionExpiresAt
	}
	if lastVerifiedAt != nil {
		a.LastVerifiedAt = lastVerifiedAt
	}
	if lastLoginAt != nil {
		a.LastLoginAt = lastLoginAt
	}
	if lastError != nil {
		a.LastError = *lastError
	}
	return &a, nil
}

// nullJSON returns the JSON string or nil for SQL NULL
func nullJSON(data []byte) any {
	if len(data) == 0 || string(data) == "null" {
		return nil
	}
	return string(data)
}
