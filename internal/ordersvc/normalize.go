package ordersvc

import (
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
)

const (
	maxLines = 20
	maxQty   = 100
)

var ErrInvalidInput = errors.New("order: invalid input")

type LineInput struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

type CreateInput struct {
	CustomerID     string      `json:"customerId"`
	Items          []LineInput `json:"items"`
	IdempotencyKey string      `json:"idempotencyKey"`
}

// normalize validates input and merges duplicate product lines (first-seen order kept).
// Copied from internal/order (unexported there, monolith must stay untouched).
func normalize(in CreateInput) ([]LineInput, error) {
	if strings.TrimSpace(in.CustomerID) == "" {
		return nil, fmt.Errorf("%w: customerId required", ErrInvalidInput)
	}
	if strings.TrimSpace(in.IdempotencyKey) == "" {
		return nil, fmt.Errorf("%w: idempotencyKey required", ErrInvalidInput)
	}
	if len(in.Items) < 1 || len(in.Items) > maxLines {
		return nil, fmt.Errorf("%w: items must have 1..%d lines", ErrInvalidInput, maxLines)
	}
	idx := map[string]int{}
	var out []LineInput
	for _, l := range in.Items {
		if l.ProductID == "" {
			return nil, fmt.Errorf("%w: productId required", ErrInvalidInput)
		}
		if l.Quantity < 1 || l.Quantity > maxQty {
			return nil, fmt.Errorf("%w: quantity must be 1..%d", ErrInvalidInput, maxQty)
		}
		if i, ok := idx[l.ProductID]; ok {
			out[i].Quantity += l.Quantity
			if out[i].Quantity > maxQty {
				return nil, fmt.Errorf("%w: merged quantity for %s exceeds %d", ErrInvalidInput, l.ProductID, maxQty)
			}
			continue
		}
		idx[l.ProductID] = len(out)
		out = append(out, l)
	}
	return out, nil
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}
