package application

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/domain"
	"github.com/google/uuid"
)

type Role string

const (
	Customer  Role = "customer"
	Recipient Role = "recipient"
	Helper    Role = "helper"
)

type Actor struct {
	ID   uuid.UUID
	Role Role
}

type DemoCatalog struct {
	CustomerID, RecipientID, AddressID, StoreID uuid.UUID
}

type BatchLimits struct {
	MaxOrders      int
	MaxWeightGrams int
}

var (
	ErrForbidden    = errors.New("действие недоступно для этой роли")
	ErrNotFound     = errors.New("ресурс не найден")
	ErrKeyConflict  = errors.New("ключ идемпотентности использован для другого запроса")
	ErrBatchFull    = errors.New("достигнут лимит количества или веса поручений")
	ErrIncompatible = errors.New("поручение несовместимо с текущими остановками или окнами доставки")
	ErrNeedsConsent = errors.New("для принятия нужно согласие на авансирование корзины")
)

type PaymentStatus string

const (
	Pending PaymentStatus = "pending"
	Funded  PaymentStatus = "funded"
)

type Payment struct {
	ID       uuid.UUID
	OrderID  uuid.UUID
	Amount   int64
	Currency string
	Status   PaymentStatus
}

type Result struct {
	Order   domain.Order
	Payment Payment
}

type Mutation struct {
	ActorID  uuid.UUID
	Resource uuid.UUID
	Action   string
	Key      string
}

type RecordedMutation struct {
	Version int
	Consent bool
	Result  Result
}

type Reader interface {
	Order(uuid.UUID) (domain.Order, bool)
	Orders() []domain.Order
}

type Transaction interface {
	Reader
	PutOrder(domain.Order)
	Payment(uuid.UUID) (Payment, bool)
	PutPayment(Payment)
	Mutation(Mutation) (RecordedMutation, bool)
	PutMutation(Mutation, RecordedMutation)
}

type UnitOfWork interface {
	View(context.Context, func(Reader) error) error
	Within(context.Context, func(Transaction) error) error
}

type Service struct {
	store   UnitOfWork
	catalog DemoCatalog
	limits  BatchLimits
	now     func() time.Time
	newID   func() uuid.UUID
}

func NewService(store UnitOfWork, catalog DemoCatalog, limits BatchLimits, now func() time.Time, newID func() uuid.UUID) *Service {
	return &Service{store: store, catalog: catalog, limits: limits, now: now, newID: newID}
}

func (s *Service) Create(ctx context.Context, actor Actor, details domain.Details) (domain.Order, error) {
	if actor.Role != Customer || actor.ID != s.catalog.CustomerID || details.RecipientID != s.catalog.RecipientID ||
		details.AddressID != s.catalog.AddressID || details.StoreID != s.catalog.StoreID {
		return domain.Order{}, ErrForbidden
	}
	order, err := domain.NewOrder(s.newID(), actor.ID, details, s.now())
	if err != nil {
		return domain.Order{}, err
	}
	err = s.store.Within(ctx, func(tx Transaction) error {
		tx.PutOrder(order)
		return nil
	})
	return order, err
}

func (s *Service) Get(ctx context.Context, actor Actor, id uuid.UUID) (domain.Order, error) {
	var order domain.Order
	err := s.store.View(ctx, func(tx Reader) error {
		var found bool
		order, found = tx.Order(id)
		if !found || (actor.ID != order.CustomerID && actor.ID != order.Details.RecipientID && actor.ID != order.HelperID) {
			return ErrNotFound
		}
		return nil
	})
	return order, err
}

func (s *Service) Nearby(ctx context.Context, actor Actor) ([]domain.Order, error) {
	if actor.Role != Helper {
		return nil, ErrForbidden
	}
	orders := make([]domain.Order, 0)
	err := s.store.View(ctx, func(tx Reader) error {
		now := s.now()
		for _, order := range tx.Orders() {
			if order.Status == domain.Open && order.Details.WindowEnd.After(now) {
				orders = append(orders, order)
			}
		}
		return nil
	})
	slices.SortFunc(orders, func(a, b domain.Order) int {
		if order := a.Details.WindowEnd.Compare(b.Details.WindowEnd); order != 0 {
			return order
		}
		return strings.Compare(a.ID.String(), b.ID.String())
	})
	return orders, err
}

func (s *Service) Checkout(ctx context.Context, actor Actor, id uuid.UUID, version int, key string) (Result, error) {
	if actor.Role != Customer {
		return Result{}, ErrForbidden
	}
	return s.mutate(ctx, Mutation{actor.ID, id, "checkout", key}, version, false, func(tx Transaction) (Result, error) {
		order, found := tx.Order(id)
		if !found || order.CustomerID != actor.ID {
			return Result{}, ErrNotFound
		}
		payment := Payment{ID: s.newID(), OrderID: order.ID, Amount: order.Total(), Currency: "RUB", Status: Pending}
		if err := order.StartCheckout(payment.ID, version, s.now()); err != nil {
			return Result{}, err
		}
		tx.PutPayment(payment)
		tx.PutOrder(order)
		return Result{Order: order, Payment: payment}, nil
	})
}

func (s *Service) ConfirmDemoPayment(ctx context.Context, actor Actor, id uuid.UUID, key string) (Result, error) {
	if actor.Role != Customer {
		return Result{}, ErrForbidden
	}
	return s.mutate(ctx, Mutation{actor.ID, id, "confirm-demo-payment", key}, 0, false, func(tx Transaction) (Result, error) {
		payment, found := tx.Payment(id)
		if !found {
			return Result{}, ErrNotFound
		}
		order, found := tx.Order(payment.OrderID)
		if !found || order.CustomerID != actor.ID {
			return Result{}, ErrNotFound
		}
		if payment.Status == Pending {
			if err := order.OpenAfterFunding(payment.ID, payment.Amount, payment.Currency, s.now()); err != nil {
				return Result{}, err
			}
			payment.Status = Funded
			tx.PutPayment(payment)
			tx.PutOrder(order)
		}
		return Result{Order: order, Payment: payment}, nil
	})
}

func (s *Service) Claim(ctx context.Context, actor Actor, id uuid.UUID, version int, consent bool, key string) (Result, error) {
	if actor.Role != Helper {
		return Result{}, ErrForbidden
	}
	return s.mutate(ctx, Mutation{actor.ID, id, "claim", key}, version, consent, func(tx Transaction) (Result, error) {
		if !consent {
			return Result{}, ErrNeedsConsent
		}
		order, found := tx.Order(id)
		if !found || order.Status == domain.Draft || order.Status == domain.AwaitingPayment {
			return Result{}, ErrNotFound
		}
		payment, found := tx.Payment(order.PaymentID)
		if !found || payment.Status != Funded {
			return Result{}, domain.ErrConflict
		}
		if err := order.Claim(actor.ID, version, s.now()); err != nil {
			return Result{}, err
		}
		count, weight := 1, order.Details.WeightGrams
		for _, active := range tx.Orders() {
			if active.HelperID != actor.ID || active.Status != domain.Claimed {
				continue
			}
			// This demo has one store and one delivery zone. A route planner will verify actual stops.
			if active.Details.StoreID != order.Details.StoreID || !active.Details.WindowStart.Before(order.Details.WindowEnd) ||
				!order.Details.WindowStart.Before(active.Details.WindowEnd) {
				return Result{}, ErrIncompatible
			}
			count++
			weight += active.Details.WeightGrams
		}
		if count > s.limits.MaxOrders || weight > s.limits.MaxWeightGrams {
			return Result{}, ErrBatchFull
		}
		tx.PutOrder(order)
		return Result{Order: order}, nil
	})
}

func (s *Service) mutate(ctx context.Context, request Mutation, version int, consent bool, apply func(Transaction) (Result, error)) (Result, error) {
	var result Result
	err := s.store.Within(ctx, func(tx Transaction) error {
		if saved, found := tx.Mutation(request); found {
			if saved.Version != version || saved.Consent != consent {
				return ErrKeyConflict
			}
			result = saved.Result
			return nil
		}
		var err error
		result, err = apply(tx)
		if err == nil {
			tx.PutMutation(request, RecordedMutation{Version: version, Consent: consent, Result: result})
		}
		return err
	})
	return result, err
}
