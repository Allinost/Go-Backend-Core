package geo

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// 行政区划数据来源：
// https://github.com/modood/Administrative-divisions-of-China
// 通过 npm 包 china-area-data@5.0.1 的 data.json 引入（MIT）。
//
//go:embed data/china-area-data.json
var chinaAreaData []byte

// Region 行政区划节点。
type Region struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Level       string `json:"level"` // province / city / district
	ParentCode  string `json:"parent_code"`
	HasChildren bool   `json:"has_children"`
}

// RegionStore 行政区划字典（离线，不调用地图 API）。
type RegionStore struct {
	children map[string]map[string]string
}

// DefaultRegions 返回内置中国行政区划字典。
func DefaultRegions() (*RegionStore, error) {
	var raw map[string]map[string]string
	if err := json.Unmarshal(chinaAreaData, &raw); err != nil {
		return nil, fmt.Errorf("geo: 解析行政区划数据失败: %w", err)
	}
	return &RegionStore{children: raw}, nil
}

// Regions 返回指定父级下的行政区划；parent 为空时返回省级（父级 86）。
func (s *RegionStore) Regions(parent string) []Region {
	parent = strings.TrimSpace(parent)
	if parent == "" {
		parent = "86"
	}
	items := s.children[parent]
	result := make([]Region, 0, len(items))
	for code, name := range items {
		_, hasChildren := s.children[code]
		result = append(result, Region{
			Code:        code,
			Name:        name,
			Level:       regionLevel(code),
			ParentCode:  parent,
			HasChildren: hasChildren,
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Code < result[j].Code })
	return result
}

// Name 返回行政区划名称；不存在时返回空字符串。
func (s *RegionStore) Name(code string) string {
	for _, children := range s.children {
		if name, ok := children[code]; ok {
			return name
		}
	}
	return ""
}

func regionLevel(code string) string {
	switch {
	case strings.HasSuffix(code, "0000"):
		return "province"
	case strings.HasSuffix(code, "00"):
		return "city"
	default:
		return "district"
	}
}
