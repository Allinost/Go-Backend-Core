package food

import (
	"encoding/json"
	"time"
)

// 节点类型
const (
	NodeStart     = "start"
	NodeEnd       = "end"
	NodeStep      = "step"
	NodeItem      = "item"
	NodeSubrecipe = "subrecipe"
)

// 边类型
const (
	EdgeFlow    = "flow"
	EdgeInput   = "input"
	EdgeSubflow = "subflow"
)

// 菜谱状态
const (
	RecipeDraft     = "draft"
	RecipePublished = "published"
)

var validNodeTypes = map[string]bool{NodeStart: true, NodeEnd: true, NodeStep: true, NodeItem: true, NodeSubrecipe: true}
var validEdgeTypes = map[string]bool{EdgeFlow: true, EdgeInput: true, EdgeSubflow: true}
var validRecipeStatuses = map[string]bool{RecipeDraft: true, RecipePublished: true}

// RecipeCategory 菜谱分类。
type RecipeCategory struct {
	ID        int64      `json:"id"`
	ParentID  *int64     `json:"parent_id,omitempty"`
	Name      string     `json:"name"`
	SortOrder int        `json:"sort_order"`
	Deleted   bool       `json:"deleted"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// Recipe 菜谱。
type Recipe struct {
	ID                   int64      `json:"id"`
	Name                 string     `json:"name"`
	CategoryID           *int64     `json:"category_id,omitempty"`
	Description          string     `json:"description"`
	BaseServings         int        `json:"base_servings"`
	Status               string     `json:"status"`
	IsTemplate           bool       `json:"is_template"`
	SourceRecipeID       *int64     `json:"source_recipe_id,omitempty"`
	TotalDurationSeconds int        `json:"total_duration_seconds"`
	TotalCost            float64    `json:"total_cost"`
	Owner                string     `json:"owner"`
	VersionNo            int        `json:"version_no"`
	Deleted              bool       `json:"deleted"`
	DeletedAt            *time.Time `json:"deleted_at,omitempty"`
	CreatedBy            string     `json:"created_by"`
	UpdatedBy            string     `json:"updated_by"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`

	Nodes []RecipeNode `json:"nodes,omitempty"`
	Edges []RecipeEdge `json:"edges,omitempty"`
	Items []RecipeItem `json:"items,omitempty"`
}

// RecipeNode 画布节点。
type RecipeNode struct {
	ID        int64          `json:"id"`
	RecipeID  int64          `json:"recipe_id"`
	NodeKey   string         `json:"node_key"`
	NodeType  string         `json:"node_type"`
	RefID     *int64         `json:"ref_id,omitempty"`
	Name      string         `json:"name"`
	X         float64        `json:"x"`
	Y         float64        `json:"y"`
	Config    map[string]any `json:"config"`
	SortOrder int            `json:"sort_order"`
}

// RecipeEdge 画布边。
type RecipeEdge struct {
	ID          int64  `json:"id"`
	RecipeID    int64  `json:"recipe_id"`
	FromNodeID  int64  `json:"from_node_id"`
	ToNodeID    int64  `json:"to_node_id"`
	FromNodeKey string `json:"from_node_key,omitempty"`
	ToNodeKey   string `json:"to_node_key,omitempty"`
	EdgeType    string `json:"edge_type"`
	Label       string `json:"label"`
	SortOrder   int    `json:"sort_order"`
}

// RecipeItem 菜谱食材/调料用量。
type RecipeItem struct {
	ID       int64   `json:"id"`
	RecipeID int64   `json:"recipe_id"`
	NodeID   *int64  `json:"node_id,omitempty"`
	NodeKey  string  `json:"node_key,omitempty"`
	ItemID   int64   `json:"item_id"`
	Quantity float64 `json:"quantity"`
	Unit     string  `json:"unit"`
	Price    float64 `json:"price"`
	Note     string  `json:"note"`
}

// RecipeVersion 菜谱版本快照。
type RecipeVersion struct {
	ID        int64           `json:"id"`
	RecipeID  int64           `json:"recipe_id"`
	VersionNo int             `json:"version_no"`
	Snapshot  json.RawMessage `json:"snapshot,omitempty"`
	Note      string          `json:"note"`
	CreatedBy string          `json:"created_by"`
	CreatedAt time.Time       `json:"created_at"`
}

// RecipeSnapshot 发布/回滚时的完整快照。
type RecipeSnapshot struct {
	Recipe RecipeSnapshotMeta `json:"recipe"`
	Nodes  []RecipeNode       `json:"nodes"`
	Edges  []RecipeEdge       `json:"edges"`
	Items  []RecipeItem       `json:"items"`
}

// RecipeSnapshotMeta 快照中的菜谱元信息。
type RecipeSnapshotMeta struct {
	Name                 string  `json:"name"`
	CategoryID           *int64  `json:"category_id,omitempty"`
	Description          string  `json:"description"`
	BaseServings         int     `json:"base_servings"`
	IsTemplate           bool    `json:"is_template"`
	SourceRecipeID       *int64  `json:"source_recipe_id,omitempty"`
	TotalDurationSeconds int     `json:"total_duration_seconds"`
	TotalCost            float64 `json:"total_cost"`
}

type PublishRecipeReq struct {
	Note string `json:"note"`
}

// UtensilCategory 厨具分类。
type UtensilCategory struct {
	ID        int64      `json:"id"`
	ParentID  *int64     `json:"parent_id,omitempty"`
	Name      string     `json:"name"`
	SortOrder int        `json:"sort_order"`
	Deleted   bool       `json:"deleted"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// Utensil 厨具。
type Utensil struct {
	ID         int64      `json:"id"`
	CategoryID *int64     `json:"category_id,omitempty"`
	Name       string     `json:"name"`
	Capacity   *float64   `json:"capacity,omitempty"`
	Unit       string     `json:"unit"`
	Note       string     `json:"note"`
	Deleted    bool       `json:"deleted"`
	DeletedAt  *time.Time `json:"deleted_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// UtensilFunction 厨具功能。
type UtensilFunction struct {
	ID                 int64      `json:"id"`
	UtensilID          int64      `json:"utensil_id"`
	Name               string     `json:"name"`
	DurationMode       string     `json:"duration_mode"`
	DurationMinSeconds int        `json:"duration_min_seconds"`
	DurationMaxSeconds int        `json:"duration_max_seconds"`
	Note               string     `json:"note"`
	Deleted            bool       `json:"deleted"`
	DeletedAt          *time.Time `json:"deleted_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// ItemCategory 食材/调料分类。
type ItemCategory struct {
	ID        int64      `json:"id"`
	ParentID  *int64     `json:"parent_id,omitempty"`
	Kind      string     `json:"kind"`
	Name      string     `json:"name"`
	SortOrder int        `json:"sort_order"`
	Deleted   bool       `json:"deleted"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// Item 食材/调料主数据。
type Item struct {
	ID                   int64      `json:"id"`
	CategoryID           *int64     `json:"category_id,omitempty"`
	Kind                 string     `json:"kind"`
	Name                 string     `json:"name"`
	Unit                 string     `json:"unit"`
	DefaultPrice         float64    `json:"default_price"`
	ShopcheckerProductID *int64     `json:"shopchecker_product_id,omitempty"`
	Note                 string     `json:"note"`
	Deleted              bool       `json:"deleted"`
	DeletedAt            *time.Time `json:"deleted_at,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// ItemPrice 价格快照。
type ItemPrice struct {
	ID         int64     `json:"id"`
	ItemID     int64     `json:"item_id"`
	Price      float64   `json:"price"`
	Source     string    `json:"source"`
	ObservedAt time.Time `json:"observed_at"`
	Note       string    `json:"note"`
}

// ---------- 请求 ----------

type ListRecipesReq struct {
	Page           int    `form:"page"`
	PageSize       int    `form:"page_size"`
	Keyword        string `form:"keyword"`
	CategoryID     int64  `form:"category_id"`
	Status         string `form:"status"`
	IsTemplate     *bool  `form:"is_template"`
	IncludeDeleted bool   `form:"include_deleted"`
}

func (r *ListRecipesReq) Normalize() {
	if r.Page < 1 {
		r.Page = 1
	}
	if r.PageSize < 1 || r.PageSize > 100 {
		r.PageSize = 20
	}
}
func (r *ListRecipesReq) Offset() int { return (r.Page - 1) * r.PageSize }

type CreateRecipeReq struct {
	Name           string `json:"name" binding:"required"`
	CategoryID     *int64 `json:"category_id"`
	Description    string `json:"description"`
	BaseServings   int    `json:"base_servings"`
	Status         string `json:"status"`
	IsTemplate     bool   `json:"is_template"`
	SourceRecipeID *int64 `json:"source_recipe_id"`
}

type UpdateRecipeReq struct {
	Name         *string `json:"name"`
	CategoryID   *int64  `json:"category_id"`
	Description  *string `json:"description"`
	BaseServings *int    `json:"base_servings"`
	Status       *string `json:"status"`
	IsTemplate   *bool   `json:"is_template"`
}

type RecipeNodeReq struct {
	NodeKey   string         `json:"node_key" binding:"required"`
	NodeType  string         `json:"node_type" binding:"required"`
	RefID     *int64         `json:"ref_id"`
	Name      string         `json:"name"`
	X         float64        `json:"x"`
	Y         float64        `json:"y"`
	Config    map[string]any `json:"config"`
	SortOrder int            `json:"sort_order"`
}

type RecipeEdgeReq struct {
	FromNodeKey string `json:"from_node_key" binding:"required"`
	ToNodeKey   string `json:"to_node_key" binding:"required"`
	EdgeType    string `json:"edge_type"`
	Label       string `json:"label"`
	SortOrder   int    `json:"sort_order"`
}

type RecipeItemReq struct {
	NodeKey  string  `json:"node_key"`
	ItemID   int64   `json:"item_id" binding:"required"`
	Quantity float64 `json:"quantity"`
	Unit     string  `json:"unit"`
	Price    float64 `json:"price"`
	Note     string  `json:"note"`
}

type SaveRecipeGraphReq struct {
	Nodes []RecipeNodeReq `json:"nodes"`
	Edges []RecipeEdgeReq `json:"edges"`
	Items []RecipeItemReq `json:"items"`
}

type RecipeScaleResp struct {
	RecipeID       int64        `json:"recipe_id"`
	BaseServings   int          `json:"base_servings"`
	TargetServings int          `json:"target_servings"`
	Items          []RecipeItem `json:"items"`
	TotalCost      float64      `json:"total_cost"`
}

type RecipeGraphResp struct {
	Recipe            Recipe       `json:"recipe"`
	Nodes             []RecipeNode `json:"nodes"`
	Edges             []RecipeEdge `json:"edges"`
	Items             []RecipeItem `json:"items"`
	TotalDurationSecs int          `json:"total_duration_seconds"`
	CriticalPath      []string     `json:"critical_path"`
	Warnings          []string     `json:"warnings"`
}

type CategoryReq struct {
	ParentID  *int64 `json:"parent_id"`
	Name      string `json:"name" binding:"required"`
	SortOrder int    `json:"sort_order"`
}

type CreateUtensilReq struct {
	CategoryID *int64   `json:"category_id"`
	Name       string   `json:"name" binding:"required"`
	Capacity   *float64 `json:"capacity"`
	Unit       string   `json:"unit"`
	Note       string   `json:"note"`
}

type CreateUtensilFunctionReq struct {
	Name               string `json:"name" binding:"required"`
	DurationMode       string `json:"duration_mode"`
	DurationMinSeconds int    `json:"duration_min_seconds"`
	DurationMaxSeconds int    `json:"duration_max_seconds"`
	Note               string `json:"note"`
}

type CreateItemReq struct {
	CategoryID           *int64  `json:"category_id"`
	Kind                 string  `json:"kind"`
	Name                 string  `json:"name" binding:"required"`
	Unit                 string  `json:"unit"`
	DefaultPrice         float64 `json:"default_price"`
	ShopcheckerProductID *int64  `json:"shopchecker_product_id"`
	Note                 string  `json:"note"`
}

type CreateItemPriceReq struct {
	Price  float64 `json:"price"`
	Source string  `json:"source"`
	Note   string  `json:"note"`
}

type ScaleItemsReq struct {
	TargetServings int `form:"target_servings"`
}
