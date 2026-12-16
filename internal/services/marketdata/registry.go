// Package marketdata 提供共享的行情/汇率 Provider 元数据、优先级、启用状态、
// 独立断路器与健康状态，以及多币种 FX 解析（反向/交叉/最近日期/小币种归一化）。
package marketdata

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

const (
	KindQuote = "quote"
	KindFX    = "fx"
)

var (
	ErrProviderDisabled = errors.New("marketdata: provider 已禁用")
	ErrCircuitOpen      = errors.New("marketdata: provider 熔断中")
)

// ProviderSpec Provider 注册配置；每个 Provider 拥有独立断路器。
type ProviderSpec struct {
	Name             string
	Kind             string
	Priority         int
	Enabled          bool
	FailureThreshold int
	Cooldown         time.Duration
}

// ProviderHealth Provider 运行状态快照。
type ProviderHealth struct {
	Name                string     `json:"name"`
	Kind                string     `json:"kind"`
	Priority            int        `json:"priority"`
	Enabled             bool       `json:"enabled"`
	CircuitState        string     `json:"circuit_state"` // closed / open / half_open / disabled
	FailureThreshold    int        `json:"failure_threshold"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	Successes           int64      `json:"successes"`
	Failures            int64      `json:"failures"`
	LastError           string     `json:"last_error,omitempty"`
	LastErrorAt         *time.Time `json:"last_error_at,omitempty"`
	LastSuccessAt       *time.Time `json:"last_success_at,omitempty"`
	OpenUntil           *time.Time `json:"open_until,omitempty"`
	CooldownSeconds     float64    `json:"cooldown_seconds"`
}

type providerEntry struct {
	spec                ProviderSpec
	order               int
	consecutiveFailures int
	successes           int64
	failures            int64
	lastError           string
	lastErrorAt         *time.Time
	lastSuccessAt       *time.Time
	openUntil           *time.Time
}

// Registry 管理多个逻辑类型的 Provider（quote / fx 等），每个 Provider 独立熔断与健康统计。
type Registry struct {
	mu      sync.Mutex
	entries map[string]*providerEntry
	order   int
	now     func() time.Time
}

func NewRegistry() *Registry {
	return &Registry{entries: make(map[string]*providerEntry), now: time.Now}
}

func providerKey(kind, name string) string { return kind + ":" + name }

// Register 幂等注册或更新 Provider 配置（保留已累计的运行态统计）。
func (r *Registry) Register(spec ProviderSpec) {
	if spec.Name == "" || spec.Kind == "" {
		return
	}
	if spec.FailureThreshold <= 0 {
		spec.FailureThreshold = 3
	}
	if spec.Cooldown <= 0 {
		spec.Cooldown = 30 * time.Second
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	key := providerKey(spec.Kind, spec.Name)
	if existing, ok := r.entries[key]; ok {
		existing.spec = spec
		return
	}
	r.order++
	r.entries[key] = &providerEntry{spec: spec, order: r.order}
}

// SetEnabled 启用/禁用指定 Provider。
func (r *Registry) SetEnabled(kind, name string, enabled bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.entries[providerKey(kind, name)]
	if !ok {
		return false
	}
	entry.spec.Enabled = enabled
	return true
}

// SetPriority 调整 Provider 优先级（数值越小越优先）。
func (r *Registry) SetPriority(kind, name string, priority int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.entries[providerKey(kind, name)]
	if !ok {
		return false
	}
	entry.spec.Priority = priority
	return true
}

// Ordered 返回指定类型已启用 Provider 名称，按 priority 升序、注册顺序稳定排序。
func (r *Registry) Ordered(kind string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	entries := make([]*providerEntry, 0)
	for _, entry := range r.entries {
		if entry.spec.Kind == kind && entry.spec.Enabled {
			entries = append(entries, entry)
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].spec.Priority != entries[j].spec.Priority {
			return entries[i].spec.Priority < entries[j].spec.Priority
		}
		return entries[i].order < entries[j].order
	})
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entry.spec.Name)
	}
	return out
}

// Execute 在独立断路器保护下执行 Provider 调用。
// 熔断打开期间直接返回 ErrCircuitOpen；冷却结束后进入半开状态允许探测，成功则恢复闭合。
func (r *Registry) Execute(ctx context.Context, kind, name string, fn func(context.Context) error) error {
	key := providerKey(kind, name)
	now := r.now()
	r.mu.Lock()
	entry, ok := r.entries[key]
	if !ok {
		r.mu.Unlock()
		return fmt.Errorf("marketdata: provider %s/%s 未注册", kind, name)
	}
	if !entry.spec.Enabled {
		r.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrProviderDisabled, name)
	}
	if entry.openUntil != nil && now.Before(*entry.openUntil) {
		until := *entry.openUntil
		r.mu.Unlock()
		return fmt.Errorf("%w: %s 至 %s", ErrCircuitOpen, name, until.Format(time.RFC3339))
	}
	r.mu.Unlock()

	err := fn(ctx)
	finished := r.now()

	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		entry.consecutiveFailures++
		entry.failures++
		entry.lastError = err.Error()
		at := finished
		entry.lastErrorAt = &at
		if entry.consecutiveFailures >= entry.spec.FailureThreshold {
			until := finished.Add(entry.spec.Cooldown)
			entry.openUntil = &until
		}
		return err
	}
	entry.consecutiveFailures = 0
	entry.successes++
	at := finished
	entry.lastSuccessAt = &at
	entry.openUntil = nil
	return nil
}

// List 返回健康状态；kind 为空时返回全部类型。
func (r *Registry) List(kind string) []ProviderHealth {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	entries := make([]*providerEntry, 0, len(r.entries))
	for _, entry := range r.entries {
		if kind == "" || entry.spec.Kind == kind {
			entries = append(entries, entry)
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].spec.Kind != entries[j].spec.Kind {
			return entries[i].spec.Kind < entries[j].spec.Kind
		}
		if entries[i].spec.Priority != entries[j].spec.Priority {
			return entries[i].spec.Priority < entries[j].spec.Priority
		}
		return entries[i].order < entries[j].order
	})
	out := make([]ProviderHealth, 0, len(entries))
	for _, entry := range entries {
		state := "closed"
		if !entry.spec.Enabled {
			state = "disabled"
		} else if entry.openUntil != nil {
			if now.Before(*entry.openUntil) {
				state = "open"
			} else {
				state = "half_open"
			}
		}
		item := ProviderHealth{
			Name: entry.spec.Name, Kind: entry.spec.Kind, Priority: entry.spec.Priority,
			Enabled: entry.spec.Enabled, CircuitState: state,
			FailureThreshold:    entry.spec.FailureThreshold,
			ConsecutiveFailures: entry.consecutiveFailures,
			Successes:           entry.successes, Failures: entry.failures,
			LastError: entry.lastError, LastErrorAt: cloneTime(entry.lastErrorAt),
			LastSuccessAt: cloneTime(entry.lastSuccessAt), OpenUntil: cloneTime(entry.openUntil),
			CooldownSeconds: entry.spec.Cooldown.Seconds(),
		}
		out = append(out, item)
	}
	return out
}

func cloneTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}
