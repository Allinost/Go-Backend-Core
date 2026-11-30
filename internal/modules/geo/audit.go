package geo

import (
	"context"
	"database/sql"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
	geosvc "github.com/Allinost/go-backend-core/internal/services/geo"
)

// AuditRow 地图调用审计记录。
type AuditRow struct {
	ID        int64     `json:"id"`
	Provider  string    `json:"provider"`
	Operation string    `json:"operation"`
	Status    string    `json:"status"`
	LatencyMS int       `json:"latency_ms"`
	Error     string    `json:"error,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type auditStore struct {
	db *sql.DB
	ch chan geosvc.AuditEvent
}

func newAuditStore(db *sql.DB) *auditStore {
	s := &auditStore{db: db, ch: make(chan geosvc.AuditEvent, 256)}
	go s.loop()
	return s
}

// Record 非阻塞写入审计队列；队列满时丢弃，不阻塞地图请求。
func (s *auditStore) Record(ev geosvc.AuditEvent) {
	if s == nil {
		return
	}
	select {
	case s.ch <- ev:
	default:
	}
}

func (s *auditStore) loop() {
	for ev := range s.ch {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, _ = s.db.ExecContext(ctx, dbutil.Rebind(`INSERT INTO zzz_geo_audit
			(provider, operation, status, latency_ms, error, created_at) VALUES (?,?,?,?,?,?)`),
			ev.Provider, ev.Operation, ev.Status, ev.LatencyMS, ev.Error, ev.CreatedAt)
		cancel()
	}
}

// List 查询最近的审计记录。
func (s *auditStore) List(ctx context.Context, limit int) ([]AuditRow, error) {
	if s == nil {
		return []AuditRow{}, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, dbutil.Rebind(`SELECT id, provider, operation, status, latency_ms, error, created_at
		FROM zzz_geo_audit ORDER BY id DESC LIMIT ?`), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]AuditRow, 0)
	for rows.Next() {
		var item AuditRow
		if err := rows.Scan(&item.ID, &item.Provider, &item.Operation, &item.Status, &item.LatencyMS, &item.Error, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
