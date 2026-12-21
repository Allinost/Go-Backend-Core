package food

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
)

const (
	tableMerchant    = "zzz_food_merchant"
	tableBranch      = "zzz_food_branch"
	tableOffer       = "zzz_food_offer"
	tableOfferRule   = "zzz_food_offer_rule"
	tableStoredValue = "zzz_food_stored_value"
	tableStoredTxn   = "zzz_food_stored_value_txn"
	tableTag         = "zzz_food_merchant_tag"

	merchantColumns = `id, name, COALESCE(category, ''), rating, COALESCE(note, ''), COALESCE(address_default, ''),
		status, deleted, deleted_at, COALESCE(created_by, ''), COALESCE(updated_by, ''), created_at, updated_at`
	branchColumns = `id, merchant_id, name, COALESCE(province, ''), COALESCE(city, ''), COALESCE(district, ''),
		COALESCE(address, ''), lat, lng, COALESCE(phone, ''), COALESCE(business_hours, '{}'::jsonb), COALESCE(note, ''),
		sort_order, deleted, deleted_at, COALESCE(created_by, ''), COALESCE(updated_by, ''), created_at, updated_at`
	offerSelect = `o.id, o.merchant_id, o.branch_id, o.title, o.channel, COALESCE(o.platform, ''),
		o.price, o.original_price, COALESCE(o.purchase_url, ''), o.valid_from, o.valid_to, o.stock,
		o.status, COALESCE(o.note, ''), o.deleted, o.deleted_at, COALESCE(o.created_by, ''), COALESCE(o.updated_by, ''),
		o.created_at, o.updated_at, m.name, COALESCE(m.rating, 0), COALESCE(b.name, ''),
		COALESCE(b.province, ''), COALESCE(b.city, ''), COALESCE(b.district, ''), b.lat, b.lng,
		COALESCE(jsonb_agg(jsonb_build_object(
			'id', r.id, 'weekday', r.weekday, 'day_part', r.day_part, 'day_scope', r.day_scope,
			'start_time', r.start_time, 'end_time', r.end_time, 'valid_from', r.valid_from,
			'valid_to', r.valid_to, 'note', COALESCE(r.note, '')
		)) FILTER (WHERE r.id IS NOT NULL), '[]'::jsonb)`
	offerFrom = ` FROM ` + tableOffer + ` o
		JOIN ` + tableMerchant + ` m ON m.id = o.merchant_id
		LEFT JOIN ` + tableBranch + ` b ON b.id = o.branch_id
		LEFT JOIN ` + tableOfferRule + ` r ON r.offer_id = o.id AND r.deleted = false`
	offerGroupBy = ` GROUP BY o.id, m.name, m.rating, b.name, b.province, b.city, b.district, b.lat, b.lng`
)

type rowScanner interface {
	Scan(dest ...any) error
}

// Repository 美食管理数据访问。
type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return r.db.QueryContext(ctx, dbutil.Rebind(q), args...)
}
func (r *Repository) queryRow(ctx context.Context, q string, args ...any) *sql.Row {
	return r.db.QueryRowContext(ctx, dbutil.Rebind(q), args...)
}
func (r *Repository) exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return r.db.ExecContext(ctx, dbutil.Rebind(q), args...)
}

func isNotFound(err error) bool { return errors.Is(err, sql.ErrNoRows) }

// ---------- 店铺 ----------

func (r *Repository) ListMerchants(ctx context.Context, req *ListMerchantsReq) ([]Merchant, bool, int, error) {
	req.Normalize()
	where, args := merchantWhere(req)
	var total int
	if err := r.queryRow(ctx, "SELECT COUNT(*) FROM "+tableMerchant+" m WHERE "+where, args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}
	q := "SELECT " + merchantColumns + " FROM " + tableMerchant + " m WHERE " + where +
		" ORDER BY rating DESC, id DESC LIMIT ? OFFSET ?"
	rows, err := r.query(ctx, q, append(args, req.PageSize+1, req.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()
	items, err := scanMerchants(rows)
	if err != nil {
		return nil, false, 0, err
	}
	hasMore := len(items) > req.PageSize
	if hasMore {
		items = items[:req.PageSize]
	}
	return items, hasMore, total, nil
}

func merchantWhere(req *ListMerchantsReq) (string, []any) {
	conditions := []string{}
	args := []any{}
	if !req.IncludeDeleted {
		conditions = append(conditions, "m.deleted = false")
	}
	if kw := strings.TrimSpace(req.Keyword); kw != "" {
		like := "%" + kw + "%"
		conditions = append(conditions, "(m.name ILIKE ? OR m.note ILIKE ? OR m.address_default ILIKE ?)")
		args = append(args, like, like, like)
	}
	if req.Province != "" || req.City != "" || req.District != "" {
		sub := []string{"b.merchant_id = m.id", "b.deleted = false"}
		if req.Province != "" {
			sub = append(sub, "b.province = ?")
			args = append(args, req.Province)
		}
		if req.City != "" {
			sub = append(sub, "b.city = ?")
			args = append(args, req.City)
		}
		if req.District != "" {
			sub = append(sub, "b.district = ?")
			args = append(args, req.District)
		}
		conditions = append(conditions, "EXISTS (SELECT 1 FROM "+tableBranch+" b WHERE "+strings.Join(sub, " AND ")+")")
	}
	if len(conditions) == 0 {
		return "1=1", args
	}
	return strings.Join(conditions, " AND "), args
}

func scanMerchants(rows *sql.Rows) ([]Merchant, error) {
	var items []Merchant
	for rows.Next() {
		m, err := scanMerchant(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *m)
	}
	return items, rows.Err()
}

func scanMerchant(row rowScanner) (*Merchant, error) {
	var m Merchant
	var deletedAt sql.NullTime
	if err := row.Scan(&m.ID, &m.Name, &m.Category, &m.Rating, &m.Note, &m.AddressDefault,
		&m.Status, &m.Deleted, &deletedAt, &m.CreatedBy, &m.UpdatedBy, &m.CreatedAt, &m.UpdatedAt); err != nil {
		return nil, err
	}
	if deletedAt.Valid {
		m.DeletedAt = &deletedAt.Time
	}
	return &m, nil
}

func (r *Repository) GetMerchant(ctx context.Context, id int64) (*Merchant, error) {
	m, err := scanMerchant(r.queryRow(ctx, "SELECT "+merchantColumns+" FROM "+tableMerchant+" WHERE id = ?", id))
	if err != nil {
		return nil, err
	}
	m.Pros, m.Cons, err = r.loadMerchantTags(ctx, id)
	return m, err
}

func (r *Repository) CreateMerchant(ctx context.Context, m *Merchant, pros, cons []string) (*Merchant, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableMerchant+`
		(name, category, rating, note, address_default, status, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		m.Name, m.Category, m.Rating, m.Note, m.AddressDefault, m.Status, m.CreatedBy, m.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	if err := r.replaceTags(ctx, id, pros, cons); err != nil {
		return nil, err
	}
	return r.GetMerchant(ctx, id)
}

func (r *Repository) UpdateMerchant(ctx context.Context, m *Merchant, pros, cons []string, replaceTags bool) error {
	res, err := r.exec(ctx, `UPDATE `+tableMerchant+`
		SET name = ?, category = ?, rating = ?, note = ?, address_default = ?, status = ?, updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		m.Name, m.Category, m.Rating, m.Note, m.AddressDefault, m.Status, m.UpdatedBy, m.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if replaceTags {
		return r.replaceTags(ctx, m.ID, pros, cons)
	}
	return nil
}

func (r *Repository) DeleteMerchant(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableMerchant+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	_, _ = r.exec(ctx, `UPDATE `+tableBranch+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE merchant_id = ? AND deleted = false`, id)
	_, _ = r.exec(ctx, `UPDATE `+tableOffer+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE merchant_id = ? AND deleted = false`, id)
	return nil
}

func (r *Repository) loadMerchantTags(ctx context.Context, merchantID int64) ([]string, []string, error) {
	rows, err := r.query(ctx, `SELECT tag_type, tag FROM `+tableTag+` WHERE merchant_id = ? ORDER BY sort_order, id`, merchantID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var pros, cons []string
	for rows.Next() {
		var typ, tag string
		if err := rows.Scan(&typ, &tag); err != nil {
			return nil, nil, err
		}
		if typ == "con" {
			cons = append(cons, tag)
		} else {
			pros = append(pros, tag)
		}
	}
	return pros, cons, rows.Err()
}

func (r *Repository) replaceTags(ctx context.Context, merchantID int64, pros, cons []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`DELETE FROM `+tableTag+` WHERE merchant_id = ?`), merchantID); err != nil {
		return err
	}
	sort := 0
	for _, tag := range pros {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, dbutil.Rebind(`INSERT INTO `+tableTag+` (merchant_id, tag_type, tag, sort_order) VALUES (?, 'pro', ?, ?)`), merchantID, tag, sort); err != nil {
			return err
		}
		sort++
	}
	for _, tag := range cons {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, dbutil.Rebind(`INSERT INTO `+tableTag+` (merchant_id, tag_type, tag, sort_order) VALUES (?, 'con', ?, ?)`), merchantID, tag, sort); err != nil {
			return err
		}
		sort++
	}
	return tx.Commit()
}

// ---------- 店铺优缺点/标签 ----------

func (r *Repository) ListMerchantTags(ctx context.Context, merchantID int64, tagType string) ([]MerchantTag, error) {
	q := `SELECT id, merchant_id, tag_type, tag, sort_order FROM ` + tableTag + ` WHERE merchant_id = ?`
	args := []any{merchantID}
	if tagType != "" {
		q += ` AND tag_type = ?`
		args = append(args, tagType)
	}
	q += ` ORDER BY sort_order, id`
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]MerchantTag, 0)
	for rows.Next() {
		var t MerchantTag
		if err := rows.Scan(&t.ID, &t.MerchantID, &t.TagType, &t.Tag, &t.SortOrder); err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

func (r *Repository) GetMerchantTag(ctx context.Context, id int64) (*MerchantTag, error) {
	var t MerchantTag
	err := r.queryRow(ctx, `SELECT id, merchant_id, tag_type, tag, sort_order FROM `+tableTag+` WHERE id = ?`, id).
		Scan(&t.ID, &t.MerchantID, &t.TagType, &t.Tag, &t.SortOrder)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *Repository) CreateMerchantTag(ctx context.Context, t *MerchantTag) (*MerchantTag, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableTag+` (merchant_id, tag_type, tag, sort_order) VALUES (?, ?, ?, ?) RETURNING id`,
		t.MerchantID, t.TagType, t.Tag, t.SortOrder).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetMerchantTag(ctx, id)
}

func (r *Repository) UpdateMerchantTag(ctx context.Context, t *MerchantTag) error {
	res, err := r.exec(ctx, `UPDATE `+tableTag+` SET tag_type = ?, tag = ?, sort_order = ? WHERE id = ?`,
		t.TagType, t.Tag, t.SortOrder, t.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteMerchantTag(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `DELETE FROM `+tableTag+` WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ---------- 分店 ----------

func (r *Repository) ListBranches(ctx context.Context, merchantID int64, includeDeleted bool) ([]Branch, error) {
	where := "merchant_id = ?"
	if !includeDeleted {
		where += " AND deleted = false"
	}
	rows, err := r.query(ctx, "SELECT "+branchColumns+" FROM "+tableBranch+" WHERE "+where+" ORDER BY sort_order, id", merchantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Branch
	for rows.Next() {
		b, err := scanBranch(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *b)
	}
	return items, rows.Err()
}

func (r *Repository) GetBranch(ctx context.Context, id int64) (*Branch, error) {
	return scanBranch(r.queryRow(ctx, "SELECT "+branchColumns+" FROM "+tableBranch+" WHERE id = ?", id))
}

func scanBranch(row rowScanner) (*Branch, error) {
	var b Branch
	var lat, lng sql.NullFloat64
	var hours []byte
	var deletedAt sql.NullTime
	if err := row.Scan(&b.ID, &b.MerchantID, &b.Name, &b.Province, &b.City, &b.District, &b.Address,
		&lat, &lng, &b.Phone, &hours, &b.Note, &b.SortOrder, &b.Deleted, &deletedAt,
		&b.CreatedBy, &b.UpdatedBy, &b.CreatedAt, &b.UpdatedAt); err != nil {
		return nil, err
	}
	if lat.Valid {
		b.Lat = &lat.Float64
	}
	if lng.Valid {
		b.Lng = &lng.Float64
	}
	if len(hours) > 0 {
		_ = json.Unmarshal(hours, &b.BusinessHours)
	}
	if deletedAt.Valid {
		b.DeletedAt = &deletedAt.Time
	}
	return &b, nil
}

func (r *Repository) CreateBranch(ctx context.Context, b *Branch) (*Branch, error) {
	hours, _ := json.Marshal(b.BusinessHours)
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableBranch+`
		(merchant_id, name, province, city, district, address, lat, lng, phone, business_hours, note, sort_order, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?, ?, ?) RETURNING id`,
		b.MerchantID, b.Name, b.Province, b.City, b.District, b.Address, b.Lat, b.Lng, b.Phone, string(hours), b.Note, b.SortOrder, b.CreatedBy, b.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetBranch(ctx, id)
}

func (r *Repository) UpdateBranch(ctx context.Context, b *Branch) error {
	hours, _ := json.Marshal(b.BusinessHours)
	res, err := r.exec(ctx, `UPDATE `+tableBranch+`
		SET name = ?, province = ?, city = ?, district = ?, address = ?, lat = ?, lng = ?, phone = ?,
		    business_hours = ?::jsonb, note = ?, sort_order = ?, updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		b.Name, b.Province, b.City, b.District, b.Address, b.Lat, b.Lng, b.Phone, string(hours), b.Note, b.SortOrder, b.UpdatedBy, b.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteBranch(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableBranch+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ---------- 优惠 ----------

func (r *Repository) ListOffers(ctx context.Context, req *ListOffersReq) ([]Offer, bool, int, error) {
	req.Normalize()
	where, args := offerWhere(req)
	var total int
	countQ := "SELECT COUNT(DISTINCT o.id)" + offerFrom + " WHERE " + where
	if err := r.queryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}
	q := "SELECT " + offerSelect + offerFrom + " WHERE " + where + offerGroupBy + " ORDER BY o.id DESC LIMIT ? OFFSET ?"
	rows, err := r.query(ctx, q, append(args, req.PageSize+1, req.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()
	items, err := scanOffers(rows)
	if err != nil {
		return nil, false, 0, err
	}
	hasMore := len(items) > req.PageSize
	if hasMore {
		items = items[:req.PageSize]
	}
	return items, hasMore, total, nil
}

func offerWhere(req *ListOffersReq) (string, []any) {
	conditions := []string{}
	args := []any{}
	if !req.IncludeDeleted {
		conditions = append(conditions, "o.deleted = false", "m.deleted = false")
	}
	if kw := strings.TrimSpace(req.Keyword); kw != "" {
		like := "%" + kw + "%"
		conditions = append(conditions, "(o.title ILIKE ? OR m.name ILIKE ? OR o.note ILIKE ?)")
		args = append(args, like, like, like)
	}
	if req.MerchantID > 0 {
		conditions = append(conditions, "o.merchant_id = ?")
		args = append(args, req.MerchantID)
	}
	if req.BranchID > 0 {
		conditions = append(conditions, "o.branch_id = ?")
		args = append(args, req.BranchID)
	}
	if req.Channel != "" {
		conditions = append(conditions, "o.channel = ?")
		args = append(args, req.Channel)
	}
	if req.Platform != "" {
		conditions = append(conditions, "o.platform = ?")
		args = append(args, req.Platform)
	}
	if req.MinPrice != nil {
		conditions = append(conditions, "o.price >= ?")
		args = append(args, *req.MinPrice)
	}
	if req.MaxPrice != nil {
		conditions = append(conditions, "o.price <= ?")
		args = append(args, *req.MaxPrice)
	}
	if req.Province != "" || req.City != "" || req.District != "" {
		sub := []string{"ab.merchant_id = o.merchant_id", "ab.deleted = false", "(o.branch_id IS NULL OR ab.id = o.branch_id)"}
		if req.Province != "" {
			sub = append(sub, "ab.province = ?")
			args = append(args, req.Province)
		}
		if req.City != "" {
			sub = append(sub, "ab.city = ?")
			args = append(args, req.City)
		}
		if req.District != "" {
			sub = append(sub, "ab.district = ?")
			args = append(args, req.District)
		}
		conditions = append(conditions, "EXISTS (SELECT 1 FROM "+tableBranch+" ab WHERE "+strings.Join(sub, " AND ")+")")
	}
	if len(conditions) == 0 {
		return "1=1", args
	}
	return strings.Join(conditions, " AND "), args
}

func (r *Repository) GetOffer(ctx context.Context, id int64) (*Offer, error) {
	q := "SELECT " + offerSelect + offerFrom + " WHERE o.id = ?" + offerGroupBy
	rows, err := r.query(ctx, q, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items, err := scanOffers(rows)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, sql.ErrNoRows
	}
	return &items[0], nil
}

func scanOffers(rows *sql.Rows) ([]Offer, error) {
	var items []Offer
	for rows.Next() {
		o, err := scanOffer(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *o)
	}
	return items, rows.Err()
}

func scanOffer(row rowScanner) (*Offer, error) {
	var o Offer
	var branchID, stock sql.NullInt64
	var validFrom, validTo, deletedAt sql.NullTime
	var lat, lng sql.NullFloat64
	var rules []byte
	if err := row.Scan(&o.ID, &o.MerchantID, &branchID, &o.Title, &o.Channel, &o.Platform,
		&o.Price, &o.OriginalPrice, &o.PurchaseURL, &validFrom, &validTo, &stock,
		&o.Status, &o.Note, &o.Deleted, &deletedAt, &o.CreatedBy, &o.UpdatedBy,
		&o.CreatedAt, &o.UpdatedAt, &o.MerchantName, &o.Rating, &o.BranchName,
		&o.Province, &o.City, &o.District, &lat, &lng, &rules); err != nil {
		return nil, err
	}
	if lat.Valid {
		o.Lat = &lat.Float64
	}
	if lng.Valid {
		o.Lng = &lng.Float64
	}
	if branchID.Valid {
		o.BranchID = &branchID.Int64
	}
	if stock.Valid {
		v := int(stock.Int64)
		o.Stock = &v
	}
	if validFrom.Valid {
		o.ValidFrom = &validFrom.Time
	}
	if validTo.Valid {
		o.ValidTo = &validTo.Time
	}
	if deletedAt.Valid {
		o.DeletedAt = &deletedAt.Time
	}
	if len(rules) > 0 {
		_ = json.Unmarshal(rules, &o.Rules)
	}
	if o.Rules == nil {
		o.Rules = []OfferRule{}
	}
	return &o, nil
}

func (r *Repository) CreateOffer(ctx context.Context, o *Offer) (*Offer, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, dbutil.Rebind(`INSERT INTO `+tableOffer+`
		(merchant_id, branch_id, title, channel, platform, price, original_price, purchase_url, valid_from, valid_to, stock, status, note, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`),
		o.MerchantID, o.BranchID, o.Title, o.Channel, o.Platform, o.Price, o.OriginalPrice, o.PurchaseURL,
		o.ValidFrom, o.ValidTo, o.Stock, o.Status, o.Note, o.CreatedBy, o.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	if err := insertOfferRulesTx(ctx, tx, id, o.Rules); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetOffer(ctx, id)
}

func (r *Repository) UpdateOffer(ctx context.Context, o *Offer, replaceRules bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, dbutil.Rebind(`UPDATE `+tableOffer+`
		SET branch_id = ?, title = ?, channel = ?, platform = ?, price = ?, original_price = ?, purchase_url = ?,
		    valid_from = ?, valid_to = ?, stock = ?, status = ?, note = ?, updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`),
		o.BranchID, o.Title, o.Channel, o.Platform, o.Price, o.OriginalPrice, o.PurchaseURL,
		o.ValidFrom, o.ValidTo, o.Stock, o.Status, o.Note, o.UpdatedBy, o.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if replaceRules {
		if _, err := tx.ExecContext(ctx, dbutil.Rebind(`DELETE FROM `+tableOfferRule+` WHERE offer_id = ?`), o.ID); err != nil {
			return err
		}
		if err := insertOfferRulesTx(ctx, tx, o.ID, o.Rules); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func insertOfferRulesTx(ctx context.Context, tx *sql.Tx, offerID int64, rules []OfferRule) error {
	for _, rule := range rules {
		scope := rule.DayScope
		if scope == "" {
			scope = DayScopeAny
		}
		_, err := tx.ExecContext(ctx, dbutil.Rebind(`INSERT INTO `+tableOfferRule+`
			(offer_id, weekday, day_part, day_scope, start_time, end_time, valid_from, valid_to, note)
			VALUES (?, ?::smallint[], ?::text[], ?, ?::time, ?::time, ?::date, ?::date, ?)`),
			offerID, int16ArrayLiteral(rule.Weekday), textArrayLiteral(rule.DayPart), scope,
			rule.StartTime, rule.EndTime, rule.ValidFrom, rule.ValidTo, rule.Note)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) DeleteOffer(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableOffer+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func int16ArrayLiteral(values []int16) string {
	if len(values) == 0 {
		return "{}"
	}
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = fmt.Sprintf("%d", v)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func textArrayLiteral(values []string) string {
	if len(values) == 0 {
		return "{}"
	}
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = `"` + strings.ReplaceAll(strings.ReplaceAll(v, `\`, `\\`), `"`, `\"`) + `"`
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// ---------- 储值 ----------

const storedValueSelect = `s.id, s.merchant_id, s.branch_id, s.card_name, s.balance, s.principal, s.bonus,
	s.currency, s.expire_at, s.status, COALESCE(s.note, ''), s.deleted, s.created_at, s.updated_at,
	m.name, COALESCE(b.name, '')
	FROM ` + tableStoredValue + ` s
	JOIN ` + tableMerchant + ` m ON m.id = s.merchant_id
	LEFT JOIN ` + tableBranch + ` b ON b.id = s.branch_id`

func (r *Repository) ListStoredValues(ctx context.Context, req *ListStoredValuesReq) ([]StoredValue, error) {
	conditions := []string{}
	args := []any{}
	if !req.IncludeDeleted {
		conditions = append(conditions, "s.deleted = false")
	}
	if req.MerchantID > 0 {
		conditions = append(conditions, "s.merchant_id = ?")
		args = append(args, req.MerchantID)
	}
	if req.Status != "" {
		conditions = append(conditions, "s.status = ?")
		args = append(args, req.Status)
	}
	if len(conditions) == 0 {
		conditions = append(conditions, "1=1")
	}
	q := "SELECT " + storedValueSelect + " WHERE " + strings.Join(conditions, " AND ") + " ORDER BY s.id DESC"
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []StoredValue
	for rows.Next() {
		item, err := scanStoredValue(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, rows.Err()
}

func (r *Repository) GetStoredValue(ctx context.Context, id int64) (*StoredValue, error) {
	return scanStoredValue(r.queryRow(ctx, "SELECT "+storedValueSelect+" WHERE s.id = ?", id))
}

func scanStoredValue(row rowScanner) (*StoredValue, error) {
	var s StoredValue
	var branchID sql.NullInt64
	var expireAt sql.NullTime
	if err := row.Scan(&s.ID, &s.MerchantID, &branchID, &s.CardName, &s.Balance, &s.Principal, &s.Bonus,
		&s.Currency, &expireAt, &s.Status, &s.Note, &s.Deleted, &s.CreatedAt, &s.UpdatedAt,
		&s.MerchantName, &s.BranchName); err != nil {
		return nil, err
	}
	if branchID.Valid {
		s.BranchID = &branchID.Int64
	}
	if expireAt.Valid {
		s.ExpireAt = &expireAt.Time
	}
	return &s, nil
}

func (r *Repository) CreateStoredValue(ctx context.Context, s *StoredValue, actor string) (*StoredValue, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableStoredValue+`
		(merchant_id, branch_id, card_name, balance, principal, bonus, currency, expire_at, status, note, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		s.MerchantID, s.BranchID, s.CardName, s.Balance, s.Principal, s.Bonus, s.Currency,
		s.ExpireAt, s.Status, s.Note, actor, actor).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetStoredValue(ctx, id)
}

// UpdateStoredValue 在同一事务内锁定储值卡、应用字段修改、按余额差额写入 adjust 流水并同步关联资产条目余额。
func (r *Repository) UpdateStoredValue(ctx context.Context, id int64, actor string, apply func(*StoredValue) error) (*StoredValue, *StoredValueTxn, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()

	var lockedID int64
	if err := tx.QueryRowContext(ctx, dbutil.Rebind(`SELECT id FROM `+tableStoredValue+` WHERE id = ? AND deleted = false FOR UPDATE`), id).Scan(&lockedID); err != nil {
		return nil, nil, err
	}
	cur, err := scanStoredValue(tx.QueryRowContext(ctx, dbutil.Rebind("SELECT "+storedValueSelect+" WHERE s.id = ?"), id))
	if err != nil {
		return nil, nil, err
	}
	oldBalance := round2(cur.Balance)
	if err := apply(cur); err != nil {
		return nil, nil, err
	}
	cur.Balance = round2(cur.Balance)
	cur.Principal = round2(cur.Principal)
	cur.Bonus = round2(cur.Bonus)
	cur.Status = strings.ToLower(strings.TrimSpace(cur.Status))
	res, err := tx.ExecContext(ctx, dbutil.Rebind(`UPDATE `+tableStoredValue+`
		SET branch_id = ?, card_name = ?, balance = ?, principal = ?, bonus = ?, currency = ?, expire_at = ?,
		    status = ?, note = ?, updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`),
		cur.BranchID, cur.CardName, cur.Balance, cur.Principal, cur.Bonus, cur.Currency, cur.ExpireAt,
		cur.Status, cur.Note, actor, id)
	if err != nil {
		return nil, nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, nil, sql.ErrNoRows
	}
	delta := round2(cur.Balance - oldBalance)
	var txn *StoredValueTxn
	if delta != 0 {
		newBalance, _, _, aerr := applyStoredValueTxn(oldBalance, cur.Principal, cur.Bonus, StoredTxnAdjust, delta)
		if aerr != nil {
			return nil, nil, aerr
		}
		if newBalance != cur.Balance {
			return nil, nil, newFoodErrorDetail(ErrParam, "储值卡余额调整结果不一致")
		}
		occurredAt := time.Now()
		note := "编辑储值卡调整余额"
		var txnID int64
		if err := tx.QueryRowContext(ctx, dbutil.Rebind(`INSERT INTO `+tableStoredTxn+`
			(card_id, txn_type, amount, balance_after, occurred_at, note) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`),
			id, StoredTxnAdjust, delta, cur.Balance, occurredAt, note).Scan(&txnID); err != nil {
			return nil, nil, err
		}
		txn = &StoredValueTxn{
			ID: txnID, CardID: id, TxnType: StoredTxnAdjust, Amount: delta,
			BalanceAfter: cur.Balance, OccurredAt: occurredAt, Note: note, CreatedAt: time.Now(),
		}
	}
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`UPDATE zzz_asset_item SET balance = ?, updated_at = now() WHERE food_card_id = ? AND deleted = false`), cur.Balance, id); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	return cur, txn, nil
}

func (r *Repository) DeleteStoredValue(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableStoredValue+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) ListStoredValueTxns(ctx context.Context, cardID int64, limit int) ([]StoredValueTxn, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := r.query(ctx, `SELECT id, card_id, txn_type, amount, balance_after, occurred_at, COALESCE(note, ''), created_at
		FROM `+tableStoredTxn+` WHERE card_id = ? ORDER BY occurred_at DESC, id DESC LIMIT ?`, cardID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []StoredValueTxn
	for rows.Next() {
		var t StoredValueTxn
		if err := rows.Scan(&t.ID, &t.CardID, &t.TxnType, &t.Amount, &t.BalanceAfter, &t.OccurredAt, &t.Note, &t.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

func (r *Repository) AddStoredValueTxn(ctx context.Context, cardID int64, txnType string, amount float64, occurredAt time.Time, note string) (*StoredValueTxn, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var balance, principal, bonus float64
	if err := tx.QueryRowContext(ctx, dbutil.Rebind(`SELECT balance, principal, bonus FROM `+tableStoredValue+` WHERE id = ? AND deleted = false FOR UPDATE`), cardID).Scan(&balance, &principal, &bonus); err != nil {
		return nil, err
	}
	newBalance, newPrincipal, newBonus, err := applyStoredValueTxn(balance, principal, bonus, txnType, amount)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`UPDATE `+tableStoredValue+` SET balance = ?, principal = ?, bonus = ?, updated_at = now() WHERE id = ?`), newBalance, newPrincipal, newBonus, cardID); err != nil {
		return nil, err
	}
	// 如果资产条目关联了该美食储值卡，同步余额，保证两边一致。
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`UPDATE zzz_asset_item SET balance = ?, updated_at = now() WHERE food_card_id = ? AND deleted = false`), newBalance, cardID); err != nil {
		return nil, err
	}
	var id int64
	if err := tx.QueryRowContext(ctx, dbutil.Rebind(`INSERT INTO `+tableStoredTxn+`
		(card_id, txn_type, amount, balance_after, occurred_at, note) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`),
		cardID, txnType, amount, newBalance, occurredAt, note).Scan(&id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &StoredValueTxn{
		ID: id, CardID: cardID, TxnType: txnType, Amount: amount, BalanceAfter: newBalance,
		OccurredAt: occurredAt, Note: note, CreatedAt: time.Now(),
	}, nil
}

// ---------- 汇总 ----------

// AllOffersForRecommendation 拉取候选优惠（默认最多 500 条），由服务层做可用性/排序。
func (r *Repository) AllOffersForRecommendation(ctx context.Context, req *ListOffersReq) ([]Offer, error) {
	local := *req
	local.Page = 1
	local.PageSize = 100
	var all []Offer
	for page := 1; page <= 5; page++ {
		local.Page = page
		items, hasMore, _, err := r.ListOffers(ctx, &local)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if !hasMore {
			break
		}
	}
	return all, nil
}

// CountMerchants 统计店铺数量。
func (r *Repository) CountMerchants(ctx context.Context) (int, error) {
	var total int
	err := r.queryRow(ctx, "SELECT COUNT(*) FROM "+tableMerchant+" WHERE deleted = false").Scan(&total)
	return total, err
}

// Ping 检查数据库可用。
func (r *Repository) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return r.db.PingContext(ctx)
}
