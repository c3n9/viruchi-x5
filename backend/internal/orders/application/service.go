package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	Moderator Role = "moderator"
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
	Pending  PaymentStatus = "pending"
	Funded   PaymentStatus = "funded"
	Settled  PaymentStatus = "settled"
	Refunded PaymentStatus = "refunded"
	Voided   PaymentStatus = "voided"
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
	Version     int
	Consent     bool
	Result      Result
	Fingerprint string
}

type Reader interface {
	Order(uuid.UUID) (domain.Order, bool)
	Orders(OrderQuery) []domain.Order
	Shelf(uuid.UUID) (Shelf, bool)
	NoticeReads(uuid.UUID) map[string]bool
}

type Transaction interface {
	Reader
	PutOrder(domain.Order)
	Payment(uuid.UUID) (Payment, bool)
	PutPayment(Payment)
	Mutation(Mutation) (RecordedMutation, bool)
	PutMutation(Mutation, RecordedMutation)
	PutShelf(Shelf)
	MarkNotices(uuid.UUID, []string)
	ReceiptUsed(string, uuid.UUID) bool
	ClearExpiredLocations(time.Time)
}

type OrderQuery struct {
	Participant uuid.UUID
	Helper      uuid.UUID
	Statuses    []domain.Status
	Area        *domain.Point
	Radius      float64
}

func (q OrderQuery) Matches(o domain.Order) bool {
	return (q.Participant == uuid.Nil || o.Participant(q.Participant)) &&
		(q.Helper == uuid.Nil || o.HelperID == q.Helper) &&
		(len(q.Statuses) == 0 || slices.Contains(q.Statuses, o.Status)) &&
		(q.Area == nil || q.Area.Distance(o.Details.Area) <= q.Radius)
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
	codeKey [32]byte
}

func NewService(store UnitOfWork, catalog DemoCatalog, limits BatchLimits, now func() time.Time, newID func() uuid.UUID) *Service {
	s := &Service{store: store, catalog: catalog, limits: limits, now: now, newID: newID}
	rand.Read(s.codeKey[:])
	if persistent, ok := store.(interface{ CodeKey() [32]byte }); ok {
		s.codeKey = persistent.CodeKey()
	}
	return s
}

func (s *Service) Create(ctx context.Context, actor Actor, details domain.Details, key string) (domain.Order, error) {
	if actor.Role != Customer || actor.ID != s.catalog.CustomerID ||
		(details.RecipientID != s.catalog.RecipientID && details.RecipientID != actor.ID) ||
		details.AddressID != s.catalog.AddressID || details.StoreID != s.catalog.StoreID {
		return domain.Order{}, ErrForbidden
	}
	input, _ := json.Marshal(details)
	hash := sha256.Sum256(input)
	fingerprint := hex.EncodeToString(hash[:])
	request := Mutation{actor.ID, uuid.Nil, "create", key}
	var order domain.Order
	err := s.store.Within(ctx, func(tx Transaction) error {
		if key != "" {
			if saved, found := tx.Mutation(request); found {
				if saved.Fingerprint != fingerprint {
					return ErrKeyConflict
				}
				order = saved.Result.Order
				return nil
			}
		}
		now := s.now()
		created, err := domain.NewOrder(s.newID(), actor.ID, details, now)
		if err != nil {
			return err
		}
		order = created
		if order.Details.Address == "" {
			order.Details.Address = "Зелёный посёлок, Демо-улица, 12"
		}
		order.Details.Area = domain.DemoDeliveryArea(order.Details.Address)
		order.Event("created", now)
		tx.PutOrder(order)
		if key != "" {
			tx.PutMutation(request, RecordedMutation{Fingerprint: fingerprint, Result: Result{Order: order}})
		}
		return nil
	})
	return order, err
}

func (s *Service) Get(ctx context.Context, actor Actor, id uuid.UUID) (domain.Order, error) {
	var order domain.Order
	err := s.store.View(ctx, func(tx Reader) error {
		var found bool
		order, found = tx.Order(id)
		if !found || (!order.Participant(actor.ID) && !(actor.Role == Moderator && order.Status == domain.Disputed)) {
			return ErrNotFound
		}
		return nil
	})
	return order, err
}

func (s *Service) Nearby(ctx context.Context, actor Actor, area domain.Point, radius float64) ([]domain.Order, error) {
	if actor.Role != Helper {
		return nil, ErrForbidden
	}
	if !area.Valid() || radius < 100 || radius > 3000 {
		return nil, domain.ErrInvalidOrder
	}
	orders := make([]domain.Order, 0)
	err := s.store.View(ctx, func(tx Reader) error {
		now := s.now()
		for _, order := range tx.Orders(OrderQuery{Statuses: []domain.Status{domain.Open}, Area: &area, Radius: radius}) {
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
		order.Event("checkout", s.now())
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
			order.Event("funded", s.now())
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
		for _, active := range tx.Orders(OrderQuery{Helper: actor.ID}) {
			if active.HelperID != actor.ID || !active.Active() {
				continue
			}
			if active.Details.StoreID != order.Details.StoreID || !active.Details.WindowStart.Before(order.Details.WindowEnd) ||
				!order.Details.WindowStart.Before(active.Details.WindowEnd) || active.Details.Area.Distance(order.Details.Area) > 2000 {
				return Result{}, ErrIncompatible
			}
			count++
			weight += active.Details.WeightGrams
		}
		if count > s.limits.MaxOrders || weight > s.limits.MaxWeightGrams {
			return Result{}, ErrBatchFull
		}
		order.Event("claimed", s.now())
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
