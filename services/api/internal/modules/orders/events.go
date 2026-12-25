package orders

import (
	"context"
	"log/slog"
)

// EventPublisher defines an internal notifications boundary for future email or webhook adapters.
// Implementations must never log customer PII, tokens, or payment secrets.
type EventPublisher interface {
	PublishOrderCreated(ctx context.Context, orderID, storeID, orderNumber string)
	PublishOrderStatusChanged(ctx context.Context, orderID, storeID, orderNumber string, prevStatus, newStatus OrderStatus)
	PublishOrderCancelled(ctx context.Context, orderID, storeID, orderNumber string, refundRequired bool)
}

// NoopEventPublisher discards domain events cleanly without external dependencies.
type NoopEventPublisher struct{}

func (NoopEventPublisher) PublishOrderCreated(context.Context, string, string, string) {}
func (NoopEventPublisher) PublishOrderStatusChanged(context.Context, string, string, string, OrderStatus, OrderStatus) {
}
func (NoopEventPublisher) PublishOrderCancelled(context.Context, string, string, string, bool) {}

// LoggingEventPublisher records structured non-sensitive order lifecycle events using slog.
type LoggingEventPublisher struct {
	logger *slog.Logger
}

// NewLoggingEventPublisher wraps logger for structured non-PII lifecycle event logging.
func NewLoggingEventPublisher(logger *slog.Logger) EventPublisher {
	if logger == nil {
		return NoopEventPublisher{}
	}
	return &LoggingEventPublisher{logger: logger}
}

func (p *LoggingEventPublisher) PublishOrderCreated(ctx context.Context, orderID, storeID, orderNumber string) {
	p.logger.InfoContext(ctx, "order event created",
		slog.String("order_id", orderID),
		slog.String("store_id", storeID),
		slog.String("order_number", orderNumber),
	)
}

func (p *LoggingEventPublisher) PublishOrderStatusChanged(ctx context.Context, orderID, storeID, orderNumber string, prevStatus, newStatus OrderStatus) {
	p.logger.InfoContext(ctx, "order event status changed",
		slog.String("order_id", orderID),
		slog.String("store_id", storeID),
		slog.String("order_number", orderNumber),
		slog.String("previous_order_status", string(prevStatus)),
		slog.String("new_order_status", string(newStatus)),
	)
}

func (p *LoggingEventPublisher) PublishOrderCancelled(ctx context.Context, orderID, storeID, orderNumber string, refundRequired bool) {
	p.logger.InfoContext(ctx, "order event cancelled",
		slog.String("order_id", orderID),
		slog.String("store_id", storeID),
		slog.String("order_number", orderNumber),
		slog.Bool("refund_required", refundRequired),
	)
}
