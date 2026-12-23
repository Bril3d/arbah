package orders

import (
	"fmt"
	"strings"
)

var allowedOrderTransitions = map[OrderStatus]map[OrderStatus]bool{
	OrderStatusPending: {
		OrderStatusConfirmed:  true,
		OrderStatusProcessing: true,
		OrderStatusCancelled:  true,
	},
	OrderStatusConfirmed: {
		OrderStatusProcessing: true,
		OrderStatusShipped:    true,
		OrderStatusCancelled:  true,
	},
	OrderStatusProcessing: {
		OrderStatusShipped:   true,
		OrderStatusCancelled: true,
	},
	OrderStatusShipped: {
		OrderStatusDelivered: true,
	},
	OrderStatusDelivered: {},
	OrderStatusCancelled: {},
}

// NormalizeOrderStatus validates and normalizes an order status value.
func NormalizeOrderStatus(raw string) (OrderStatus, error) {
	s := OrderStatus(strings.ToLower(strings.TrimSpace(raw)))
	if _, ok := allowedOrderTransitions[s]; !ok {
		return "", fmt.Errorf("%w: order_status must be one of pending, confirmed, processing, shipped, delivered, cancelled", ErrInvalidInput)
	}
	return s, nil
}

// NormalizePaymentStatus validates and normalizes a payment status value.
func NormalizePaymentStatus(raw string) (PaymentStatus, error) {
	s := PaymentStatus(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case PaymentStatusUnpaid, PaymentStatusPending, PaymentStatusPaid, PaymentStatusFailed, PaymentStatusRefunded, PaymentStatusPartiallyRefunded:
		return s, nil
	default:
		return "", fmt.Errorf("%w: invalid payment_status", ErrInvalidInput)
	}
}

// NormalizeFulfillmentStatus validates and normalizes a fulfillment status value.
func NormalizeFulfillmentStatus(raw string) (FulfillmentStatus, error) {
	s := FulfillmentStatus(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case FulfillmentStatusUnfulfilled, FulfillmentStatusPartiallyFulfilled, FulfillmentStatusFulfilled:
		return s, nil
	default:
		return "", fmt.Errorf("%w: fulfillment_status must be unfulfilled, partially_fulfilled, or fulfilled", ErrInvalidInput)
	}
}

// ValidateOrderTransition verifies whether an order may transition from current to next.
func ValidateOrderTransition(current, next OrderStatus) error {
	if current == next {
		return fmt.Errorf("%w: order is already in status %s", ErrInvalidTransition, current)
	}
	allowed, ok := allowedOrderTransitions[current]
	if !ok || !allowed[next] {
		return fmt.Errorf("%w: cannot transition order from %s to %s", ErrInvalidTransition, current, next)
	}
	return nil
}

// CanCancel reports whether an order in current status is eligible for merchant cancellation.
func CanCancel(current OrderStatus) bool {
	return current == OrderStatusPending || current == OrderStatusConfirmed || current == OrderStatusProcessing
}

// IsTerminalOrderStatus reports whether an order status allows no further lifecycle changes.
func IsTerminalOrderStatus(s OrderStatus) bool {
	return s == OrderStatusDelivered || s == OrderStatusCancelled
}

// ValidateFulfillmentForOrder checks fulfillment status consistency against the resulting order status.
func ValidateFulfillmentForOrder(orderStatus OrderStatus, fulfillment FulfillmentStatus) error {
	if orderStatus == OrderStatusCancelled && fulfillment != FulfillmentStatusUnfulfilled {
		return fmt.Errorf("%w: cancelled orders cannot be marked %s", ErrInvalidTransition, fulfillment)
	}
	if orderStatus == OrderStatusDelivered && fulfillment == FulfillmentStatusUnfulfilled {
		return fmt.Errorf("%w: delivered orders must be fulfilled or partially_fulfilled", ErrInvalidTransition)
	}
	return nil
}
