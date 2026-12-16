// Package dataquality 提供统一的指标质量契约：
// 每个指标以 value + data_quality + warnings + na_reason + as_of + method 表达，
// 避免 N/A 被静默写成 0 或无法解释的计算口径。
package dataquality

import "encoding/json"

const (
	StatusGood        = "good"
	StatusPartial     = "partial"
	StatusStale       = "stale"
	StatusUnavailable = "unavailable"
)

// MetricResult 单个可解释指标结果。Value 为 nil 表示 N/A，NAReason 必须说明原因。
type MetricResult struct {
	Value       *float64 `json:"value"`
	DataQuality string   `json:"data_quality"`
	Warnings    []string `json:"warnings"`
	NAReason    string   `json:"na_reason,omitempty"`
	AsOf        string   `json:"as_of"`
	Method      string   `json:"method"`
}

func floatPtr(v float64) *float64 { return &v }

func cleanWarnings(warnings []string) []string {
	out := make([]string, 0, len(warnings))
	seen := make(map[string]bool, len(warnings))
	for _, w := range warnings {
		if w == "" || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

// Available 正常可用指标。
func Available(value float64, asOf, method string) MetricResult {
	return MetricResult{
		Value: floatPtr(value), DataQuality: StatusGood, Warnings: []string{},
		AsOf: asOf, Method: method,
	}
}

// Partial 可计算但存在数据口径/覆盖不足警告。
func Partial(value float64, asOf, method string, warnings ...string) MetricResult {
	return MetricResult{
		Value: floatPtr(value), DataQuality: StatusPartial, Warnings: cleanWarnings(warnings),
		AsOf: asOf, Method: method,
	}
}

// Stale 可计算但数据已过期。
func Stale(value float64, asOf, method string, warnings ...string) MetricResult {
	return MetricResult{
		Value: floatPtr(value), DataQuality: StatusStale, Warnings: cleanWarnings(warnings),
		AsOf: asOf, Method: method,
	}
}

// Unavailable 不可用指标（value=null），必须提供 N/A 原因。
func Unavailable(asOf, method, reason string, warnings ...string) MetricResult {
	return MetricResult{
		Value: nil, DataQuality: StatusUnavailable, Warnings: cleanWarnings(warnings),
		NAReason: reason, AsOf: asOf, Method: method,
	}
}

// WithWarning 为已有指标追加警告；good 状态升级为 partial。返回新值避免共享切片。
func (m MetricResult) WithWarning(warning string) MetricResult {
	out := m
	out.Warnings = cleanWarnings(append(append([]string{}, m.Warnings...), warning))
	if out.DataQuality == StatusGood && len(out.Warnings) > 0 {
		out.DataQuality = StatusPartial
	}
	return out
}

// WithWarnings 批量追加警告。
func (m MetricResult) WithWarnings(warnings ...string) MetricResult {
	out := m
	for _, w := range warnings {
		out = out.WithWarning(w)
	}
	return out
}

// WithStale 将指标标记为过期并追加警告。
func (m MetricResult) WithStale(warning string) MetricResult {
	out := m.WithWarning(warning)
	if out.Value != nil {
		out.DataQuality = StatusStale
	}
	return out
}

// IsNA 判断指标是否为 N/A。
func (m MetricResult) IsNA() bool { return m.Value == nil || m.DataQuality == StatusUnavailable }

// WorstStatus 取多个指标中最差的数据质量（unavailable > stale > partial > good）。
func WorstStatus(metrics ...MetricResult) string {
	rank := map[string]int{
		StatusGood: 0, StatusPartial: 1, StatusStale: 2, StatusUnavailable: 3,
	}
	worst := StatusGood
	bestRank := -1
	for _, m := range metrics {
		r, ok := rank[m.DataQuality]
		if !ok {
			r = 3
		}
		if r > bestRank {
			bestRank = r
			if _, ok := rank[m.DataQuality]; ok {
				worst = m.DataQuality
			} else {
				worst = StatusUnavailable
			}
		}
	}
	return worst
}

// Aggregate 计算一组指标的整体质量：
// 全部不可用 -> unavailable；部分不可用 -> partial；否则取最差状态。
func Aggregate(metrics ...MetricResult) string {
	if len(metrics) == 0 {
		return StatusUnavailable
	}
	unavailable := 0
	for _, m := range metrics {
		if m.IsNA() {
			unavailable++
		}
	}
	if unavailable == len(metrics) {
		return StatusUnavailable
	}
	if unavailable > 0 {
		worstOther := StatusGood
		for _, m := range metrics {
			if m.IsNA() {
				continue
			}
			switch m.DataQuality {
			case StatusStale:
				if worstOther == StatusGood || worstOther == StatusPartial {
					worstOther = StatusStale
				}
			case StatusPartial:
				if worstOther == StatusGood {
					worstOther = StatusPartial
				}
			case StatusUnavailable, StatusGood:
			default:
				worstOther = StatusUnavailable
			}
		}
		if worstOther == StatusStale {
			return StatusStale
		}
		return StatusPartial
	}
	return WorstStatus(metrics...)
}

// CollectWarnings 合并所有指标的警告并去重。
func CollectWarnings(metrics ...MetricResult) []string {
	all := make([]string, 0)
	for _, m := range metrics {
		all = append(all, m.Warnings...)
	}
	return cleanWarnings(all)
}

// MarshalValue 将 value 以 JSON number 输出，nil 输出 null。
func (m MetricResult) MarshalValue() (json.RawMessage, error) {
	if m.Value == nil {
		return json.RawMessage("null"), nil
	}
	return json.Marshal(*m.Value)
}
