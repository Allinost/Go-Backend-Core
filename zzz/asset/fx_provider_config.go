package asset

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Allinost/go-backend-core/internal/services/configcenter"
	"github.com/Allinost/go-backend-core/internal/services/marketdata"
)

const fxProviderConfigKey = "marketdata.fx.providers"

type fxProviderOverride struct {
	Enabled  *bool `json:"enabled,omitempty"`
	Priority *int  `json:"priority,omitempty"`
}

type fxProviderConfig struct {
	Providers map[string]fxProviderOverride `json:"providers"`
}

// SetFxProviderStore 注入配置中心存储，用于持久化 FX Provider 启用状态与优先级。
func (s *Service) SetFxProviderStore(store configcenter.Store) {
	s.fxProviderStore = store
}

// LoadFxProviderConfig 读取配置中心中保存的 FX Provider 配置并应用到当前注册表。
// 无存储、无记录时为空操作；未知 Provider 名称会被忽略。
func (s *Service) LoadFxProviderConfig(ctx context.Context) error {
	if s.fxProviderStore == nil || s.fxProviders == nil {
		return nil
	}
	values, err := s.fxProviderStore.Load(ctx)
	if err != nil {
		return err
	}
	raw, ok := values[fxProviderConfigKey]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var cfg fxProviderConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	for name, override := range cfg.Providers {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if override.Enabled != nil {
			s.fxProviders.SetEnabled(marketdata.KindFX, name, *override.Enabled)
		}
		if override.Priority != nil {
			s.fxProviders.SetPriority(marketdata.KindFX, name, *override.Priority)
		}
	}
	return nil
}

func (s *Service) saveFxProviderConfig(ctx context.Context, operator string) error {
	if s.fxProviderStore == nil || s.fxProviders == nil {
		return nil
	}
	cfg := fxProviderConfig{Providers: make(map[string]fxProviderOverride)}
	for _, health := range s.fxProviders.List(marketdata.KindFX) {
		enabled := health.Enabled
		priority := health.Priority
		cfg.Providers[health.Name] = fxProviderOverride{Enabled: &enabled, Priority: &priority}
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return s.fxProviderStore.Save(ctx, map[string]json.RawMessage{fxProviderConfigKey: raw},
		strings.TrimSpace(operator), "update fx provider config")
}
