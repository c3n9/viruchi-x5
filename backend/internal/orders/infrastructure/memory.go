package infrastructure

import (
	"context"
	"maps"
	"strings"
	"sync"
	"time"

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
	shelves   map[uuid.UUID]application.Shelf
	reads     map[uuid.UUID]map[string]bool
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{state: &memoryTransaction{
		orders:    make(map[uuid.UUID]domain.Order),
		payments:  make(map[uuid.UUID]application.Payment),
		mutations: make(map[application.Mutation]application.RecordedMutation),
		shelves:   make(map[uuid.UUID]application.Shelf),
		reads:     make(map[uuid.UUID]map[string]bool),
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
	tx := &memoryTransaction{
		orders: maps.Clone(s.state.orders), payments: maps.Clone(s.state.payments),
		mutations: maps.Clone(s.state.mutations), shelves: maps.Clone(s.state.shelves),
		reads: maps.Clone(s.state.reads),
	}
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

func (tx *memoryTransaction) PutOrder(order domain.Order) {
	tx.orders[order.ID] = order
}

func (tx *memoryTransaction) Orders(query application.OrderQuery) []domain.Order {
	orders := make([]domain.Order, 0, len(tx.orders))
	for _, order := range tx.orders {
		if query.Matches(order) {
			orders = append(orders, order)
		}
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

func (tx *memoryTransaction) Shelf(owner uuid.UUID) (application.Shelf, bool) {
	shelf, ok := tx.shelves[owner]
	return shelf, ok
}
func (tx *memoryTransaction) PutShelf(shelf application.Shelf) {
	tx.shelves[shelf.Owner] = shelf
}
func (tx *memoryTransaction) NoticeReads(actor uuid.UUID) map[string]bool { return tx.reads[actor] }
func (tx *memoryTransaction) MarkNotices(actor uuid.UUID, ids []string) {
	read := maps.Clone(tx.reads[actor])
	if read == nil {
		read = map[string]bool{}
	}
	for _, id := range ids {
		read[id] = true
	}
	tx.reads[actor] = read
}

func (tx *memoryTransaction) ReceiptUsed(reference string, ignore uuid.UUID) bool {
	for id, order := range tx.orders {
		if id != ignore && strings.EqualFold(order.Delivery.ReceiptReference, reference) {
			return true
		}
	}
	return false
}

func (tx *memoryTransaction) ClearExpiredLocations(cutoff time.Time) {
	for id, order := range tx.orders {
		if order.Delivery.Position != nil && !order.Delivery.Position.At.After(cutoff) {
			order.Delivery.Position = nil
			tx.orders[id] = order
		}
	}
}
