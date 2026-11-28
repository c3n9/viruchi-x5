package infrastructure

import (
	"context"
	"maps"
	"sync"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	"github.com/c3n9/viruchi-x5/backend/internal/orders/domain"
	"github.com/google/uuid"
)

type MemoryStore struct {
	mu    sync.RWMutex
	state *memoryTransaction
}

type memoryTransaction struct {
	orders    map[uuid.UUID]domain.Order
	payments  map[uuid.UUID]application.Payment
	mutations map[application.Mutation]application.RecordedMutation
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{state: &memoryTransaction{
		orders:    make(map[uuid.UUID]domain.Order),
		payments:  make(map[uuid.UUID]application.Payment),
		mutations: make(map[application.Mutation]application.RecordedMutation),
	}}
}

func (s *MemoryStore) View(ctx context.Context, fn func(application.Reader) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	return fn(s.state)
}

func (s *MemoryStore) Within(ctx context.Context, fn func(application.Transaction) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	tx := &memoryTransaction{maps.Clone(s.state.orders), maps.Clone(s.state.payments), maps.Clone(s.state.mutations)}
	if err := fn(tx); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.state = tx
	return nil
}

func (tx *memoryTransaction) Order(id uuid.UUID) (domain.Order, bool) {
	order, found := tx.orders[id]
	return order, found
}

func (tx *memoryTransaction) PutOrder(order domain.Order) { tx.orders[order.ID] = order }

func (tx *memoryTransaction) Orders() []domain.Order {
	orders := make([]domain.Order, 0, len(tx.orders))
	for _, order := range tx.orders {
		orders = append(orders, order)
	}
	return orders
}

func (tx *memoryTransaction) Payment(id uuid.UUID) (application.Payment, bool) {
	payment, found := tx.payments[id]
	return payment, found
}

func (tx *memoryTransaction) PutPayment(payment application.Payment) {
	tx.payments[payment.ID] = payment
}

func (tx *memoryTransaction) Mutation(key application.Mutation) (application.RecordedMutation, bool) {
	value, found := tx.mutations[key]
	return value, found
}

func (tx *memoryTransaction) PutMutation(key application.Mutation, value application.RecordedMutation) {
	tx.mutations[key] = value
}
