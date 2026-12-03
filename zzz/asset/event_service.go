package asset

import (
	"context"

	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/Allinost/go-backend-core/internal/services/outbox"
)

const EventReminderCreated = "asset.reminder.created"

// SetEventEmitter 注入集成外盒，供 OpenClaw/Webhook 订阅。
func (s *Service) SetEventEmitter(emitter outbox.Emitter) {
	s.events = emitter
}

func (s *Service) emitEvent(ctx context.Context, topic, aggregateType, aggregateID string, payload any) {
	if s.events == nil {
		return
	}
	if _, err := s.events.Emit(ctx, outbox.EmitInput{
		Topic: topic, Source: "asset", AggregateType: aggregateType, AggregateID: aggregateID, Payload: payload,
	}); err != nil {
		logger.Error().Err(err).Str("topic", topic).Str("aggregate_id", aggregateID).
			Msg("asset: 写入外盒事件失败")
	}
}
