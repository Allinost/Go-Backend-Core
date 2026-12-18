package asset

import (
	"context"

	ret "github.com/Allinost/go-backend-core/zzz/retirement"
	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
	"github.com/Allinost/go-backend-core/zzz/wellness"
)

// wellnessHealthProvider 将个人健康管理（zzz/wellness）的预算/情景摘要适配为退休规划的
// 可选 HealthRetirementRiskProvider。只提供规划假设，不修改退休方案、预期寿命或保险单。
type wellnessHealthProvider struct {
	svc *wellness.Service
}

func newWellnessHealthProvider(svc *wellness.Service) *wellnessHealthProvider {
	return &wellnessHealthProvider{svc: svc}
}

func (p *wellnessHealthProvider) RetirementHealthRisk(ctx context.Context, subjectID *int64, scope ret.AccessScope) (*ret.HealthRiskProfile, error) {
	if p == nil || p.svc == nil {
		return nil, nil
	}
	summary, err := p.svc.RetirementHealthRisk(ctx, subjectID, wellness.AccessScope{UserID: scope.UserID, All: scope.All})
	if err != nil || summary == nil {
		return nil, err
	}
	quality := engine.DataQualityPartial
	if summary.DataQuality == wellness.DataQualityUserConfirmed {
		quality = engine.DataQualityGood
	}
	return &ret.HealthRiskProfile{
		AsOf:                  summary.AsOf,
		MedicalExpenseMonthly: summary.MedicalExpenseMonthly,
		LongTermCareMonthly:   summary.LongTermCareMonthly,
		LongTermCareStartAge:  summary.LongTermCareStartAge,
		HealthSpanYears:       summary.HealthSpanYears,
		Source:                summary.Source,
		DataQuality:           quality,
		Warnings:              append([]string(nil), summary.Warnings...),
	}, nil
}
