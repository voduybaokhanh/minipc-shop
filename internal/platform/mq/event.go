// Package mq is the shared event plumbing for the microservices: event contracts,
// RabbitMQ publish/consume, transactional outbox and idempotent inbox.
package mq

import (
	"encoding/json"
	"time"
)

// Exchange is one durable topic exchange; routing key == event type.
const Exchange = "shop.events"

const (
	TypeOrderCreated     = "OrderCreated"
	TypeStockReserved    = "StockReserved"
	TypeStockRejected    = "StockRejected"
	TypePaymentSucceeded = "PaymentSucceeded"
	TypePaymentFailed    = "PaymentFailed"
	TypeOrderConfirmed   = "OrderConfirmed"
	TypeOrderFailed      = "OrderFailed"
	TypePaymentRefunded  = "PaymentRefunded"
)

// Event is the wire envelope. ID is the dedupe key for consumers (inbox).
type Event struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	OccurredAt time.Time       `json:"occurredAt"`
	Data       json.RawMessage `json:"data"`
	// Traceparent is the W3C trace context of the span that produced the event; empty when tracing is off.
	Traceparent string `json:"traceparent,omitempty"`
}

type Item struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

// Saga flow (choreography):
//   order      -> OrderCreated
//   inventory  : OrderCreated  -> StockReserved | StockRejected
//   payment    : StockReserved -> PaymentSucceeded | PaymentFailed
//   inventory  : PaymentFailed -> releases stock (compensation)
//   order      : PaymentSucceeded -> confirmed + OrderConfirmed ; StockRejected|PaymentFailed -> failed + OrderFailed
//   payment    : OrderFailed -> refunds an existing charge (PaymentRefunded) and refuses a later one
//   notification: OrderConfirmed | OrderFailed -> stores message

type OrderCreated struct {
	OrderID    string `json:"orderId"`
	CustomerID string `json:"customerId"`
	Items      []Item `json:"items"`
	TotalCents int64  `json:"totalCents"`
}

type StockReserved struct {
	OrderID    string `json:"orderId"`
	TotalCents int64  `json:"totalCents"` // passed through so payment needs no call back to order
}

type StockRejected struct {
	OrderID string `json:"orderId"`
	Reason  string `json:"reason"`
}

type PaymentSucceeded struct {
	OrderID   string `json:"orderId"`
	PaymentID string `json:"paymentId"`
}

type PaymentFailed struct {
	OrderID string `json:"orderId"`
	Reason  string `json:"reason"`
}

type OrderConfirmed struct {
	OrderID    string `json:"orderId"`
	CustomerID string `json:"customerId"`
}

type OrderFailed struct {
	OrderID    string `json:"orderId"`
	CustomerID string `json:"customerId"`
	Reason     string `json:"reason"`
}

type PaymentRefunded struct {
	OrderID   string `json:"orderId"`
	PaymentID string `json:"paymentId"`
	Reason    string `json:"reason"`
}
