package goodser

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type goodserTestResponse struct {
	Code int             `json:"code"`
	Data json.RawMessage `json:"data"`
}

func newGoodserTestRouter(svc *Service) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewHandler(svc, nil)
	inv := r.Group("/inventories/:id")
	inv.POST("/products", h.CreateProduct)
	inv.POST("/allocate-seq", h.AllocateSeq)
	inv.POST("/inbound/single", h.InboundSingle)
	inv.POST("/inbound/batch", h.InboundBatch)
	inv.POST("/inbound/search-import", h.InboundSearchImport)
	inv.POST("/outbound-orders", h.CreateOutbound)
	return r
}

func postGoodserJSON(t *testing.T, router http.Handler, path string, payload any) (*httptest.ResponseRecorder, goodserTestResponse) {
	t.Helper()
	body, err := json.Marshal(payload)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var resp goodserTestResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp), rec.Body.String())
	return rec, resp
}

// TestGoodserRESTPathInventoryOverridesBody 验证 REST 路由中的 :id 优先于请求体中的 inventory_id。
func TestGoodserRESTPathInventoryOverridesBody(t *testing.T) {
	ctx := context.Background()
	repo := newPGRepository(t)
	svc := NewService(repo, nil)
	router := newGoodserTestRouter(svc)

	invA, err := repo.CreateInventory(ctx, &CreateInventoryReq{Name: "路径目录A"})
	require.NoError(t, err)
	invB, err := repo.CreateInventory(ctx, &CreateInventoryReq{Name: "路径目录B"})
	require.NoError(t, err)

	// 单品入库：请求体故意传错目录，应落到路径目录 A
	rec, resp := postGoodserJSON(t, router, "/inventories/"+invA.ID+"/inbound/single", map[string]any{
		"inventory_id": invB.ID, "code": "REST-01-0001-0000-A", "main_zone": "REST", "sub_zone": "01",
		"seq_number": 1, "quantity": 2, "status_code": "A", "name": "路径覆盖商品",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, 0, resp.Code)
	var product Product
	require.NoError(t, json.Unmarshal(resp.Data, &product))
	require.Equal(t, invA.ID, product.InventoryID)

	productsA, err := repo.ListProducts(ctx, invA.ID)
	require.NoError(t, err)
	require.Len(t, productsA, 1)
	productsB, err := repo.ListProducts(ctx, invB.ID)
	require.NoError(t, err)
	require.Empty(t, productsB)

	// 分配序号：路径目录 A 的独立计数器递增
	rec, resp = postGoodserJSON(t, router, "/inventories/"+invA.ID+"/allocate-seq", map[string]any{
		"inventory_id": invB.ID, "main_zone": "REST", "sub_zone": "02",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, 0, resp.Code)
	var seq AllocateSeqResp
	require.NoError(t, json.Unmarshal(resp.Data, &seq))
	require.Equal(t, 1, seq.SeqNumber)

	// 创建商品：路径目录 A 优先
	rec, resp = postGoodserJSON(t, router, "/inventories/"+invA.ID+"/products", map[string]any{
		"inventory_id": invB.ID, "code": "REST-03-0003-0000-A", "main_zone": "REST", "sub_zone": "03",
		"seq_number": 3, "quantity": 1, "status_code": "A", "name": "路径创建商品",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, 0, resp.Code)
	var created Product
	require.NoError(t, json.Unmarshal(resp.Data, &created))
	require.Equal(t, invA.ID, created.InventoryID)

	// 创建出库单：路径目录 A 优先
	rec, resp = postGoodserJSON(t, router, "/inventories/"+invA.ID+"/outbound-orders", map[string]any{
		"inventory_id": invB.ID, "items": []map[string]any{{"product_id": product.ID, "quantity": 1}},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, 0, resp.Code)
	var order OutboundOrder
	require.NoError(t, json.Unmarshal(resp.Data, &order))
	require.Equal(t, invA.ID, order.InventoryID)
}

// TestGetStatsOverviewRangeRespectsEndDate 验证自定义区间统计同时限制上下界，不包含区间外数据。
func TestGetStatsOverviewRangeRespectsEndDate(t *testing.T) {
	ctx := context.Background()
	repo := newPGRepository(t)
	svc := NewService(repo, nil)

	inv, err := repo.CreateInventory(ctx, &CreateInventoryReq{Name: "区间统计目录"})
	require.NoError(t, err)
	qty := 10
	tx, err := repo.BeginTx(ctx)
	require.NoError(t, err)
	product, err := repo.CreateProductTx(ctx, tx, &CreateProductReq{
		InventoryID: inv.ID, Code: "STAT-01-0001-0000-A", MainZone: "STAT", SubZone: "01",
		SeqNumber: 1, Quantity: &qty, StatusCode: "A", Name: "统计商品", ExpectedPrice: 20,
	})
	require.NoError(t, err)
	require.NoError(t, tx.Commit())

	cst := time.FixedZone("CST", 8*3600)
	inside := time.Date(2026, 1, 10, 12, 0, 0, 0, cst)
	outside := time.Date(2026, 2, 5, 12, 0, 0, 0, cst)
	tx, err = repo.BeginTx(ctx)
	require.NoError(t, err)
	require.NoError(t, repo.AddStockMovementTx(ctx, tx, &StockMovement{
		InventoryID: inv.ID, ProductID: product.ID, ReservedDelta: -2,
		Reason: StockReasonOutboundConfirm, RefType: "outbound_order", RefID: "in-range", CreatedAt: inside,
	}))
	require.NoError(t, repo.AddStockMovementTx(ctx, tx, &StockMovement{
		InventoryID: inv.ID, ProductID: product.ID, ReservedDelta: -5,
		Reason: StockReasonOutboundConfirm, RefType: "outbound_order", RefID: "out-of-range", CreatedAt: outside,
	}))
	orderReq := &CreateOutboundReq{
		InventoryID: inv.ID, OrderNo: "STAT-IN", Type: strPtr(string(OrderTypeOutbound)),
		Items: []OrderItem{{ProductID: product.ID, Quantity: 1}},
	}
	orderIn, err := repo.CreateOutboundOrderTx(ctx, tx, orderReq)
	require.NoError(t, err)
	orderOut, err := repo.CreateOutboundOrderTx(ctx, tx, &CreateOutboundReq{
		InventoryID: inv.ID, OrderNo: "STAT-OUT", Type: strPtr(string(OrderTypeOutbound)),
		Items: []OrderItem{{ProductID: product.ID, Quantity: 1}},
	})
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	_, err = repo.db.ExecContext(ctx, `UPDATE `+tableOutboundOrders+` SET created_at = ? WHERE id = ?`, inside, orderIn.ID)
	require.NoError(t, err)
	_, err = repo.db.ExecContext(ctx, `UPDATE `+tableOutboundOrders+` SET created_at = ? WHERE id = ?`, outside, orderOut.ID)
	require.NoError(t, err)

	start := time.Date(2026, 1, 1, 0, 0, 0, 0, cst)
	end := time.Date(2026, 1, 31, 0, 0, 0, 0, cst)
	stats, err := svc.GetStatsOverviewRange(ctx, inv.ID, start, end)
	require.NoError(t, err)
	require.Equal(t, 1, stats.Orders.PendingOutbound)
	require.Len(t, stats.Trend, 31)
	outboundTotal := 0
	for _, point := range stats.Trend {
		outboundTotal += point.OutboundQuantity
	}
	require.Equal(t, 2, outboundTotal)
	require.Len(t, stats.TopProducts, 1)
	require.Equal(t, 2, stats.TopProducts[0].OutboundQuantity)
	require.Len(t, stats.Profit.TopByProfit, 1)
	require.Equal(t, 2, stats.Profit.TopByProfit[0].Quantity)
}

func TestGoodserBindOptionalJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name    string
		body    string
		chunked bool
		wantErr bool
	}{
		{"空请求体", "", false, false},
		{"正常请求体", `{"save_run":true}`, false, false},
		{"chunked 请求体", `{"save_run":true}`, true, false},
		{"非法 JSON", `{bad`, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(tc.body))
			if tc.chunked {
				req.ContentLength = -1
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = req
			var dst struct {
				SaveRun bool `json:"save_run"`
			}
			err := bindOptionalJSON(c, &dst)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			if tc.body != "" {
				require.True(t, dst.SaveRun)
			}
		})
	}
}
