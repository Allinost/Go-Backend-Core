package dbutil

import (
	"context"
	"database/sql"
)

// RebindDB 包装 *sql.DB，在交给驱动前把 MySQL 风格的 ? 占位符改写为 PostgreSQL 的 $n。
// 适用于从 V2 MySQL 迁入 V3 的业务仓库：SQL 可继续使用 ?，由封装层统一改写。
type RebindDB struct {
	*sql.DB
}

// NewRebindDB 创建带占位符改写的数据库包装。
func NewRebindDB(db *sql.DB) *RebindDB {
	return &RebindDB{DB: db}
}

func (d *RebindDB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return d.DB.QueryContext(ctx, Rebind(query), args...)
}

func (d *RebindDB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return d.DB.QueryRowContext(ctx, Rebind(query), args...)
}

func (d *RebindDB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return d.DB.ExecContext(ctx, Rebind(query), args...)
}

// RebindTx 包装 *sql.Tx，占位符改写规则与 RebindDB 一致。
type RebindTx struct {
	*sql.Tx
}

func (t *RebindTx) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.Tx.QueryContext(ctx, Rebind(query), args...)
}

func (t *RebindTx) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return t.Tx.QueryRowContext(ctx, Rebind(query), args...)
}

func (t *RebindTx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.Tx.ExecContext(ctx, Rebind(query), args...)
}

// BeginTx 开启事务并返回带占位符改写的包装。
func (d *RebindDB) BeginTx(ctx context.Context, opts *sql.TxOptions) (*RebindTx, error) {
	tx, err := d.DB.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &RebindTx{Tx: tx}, nil
}
