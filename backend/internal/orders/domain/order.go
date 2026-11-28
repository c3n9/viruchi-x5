package domain

import (
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

type Status string

const (
	Draft           Status = "draft"
	AwaitingPayment Status = "awaiting_payment"
	Open            Status = "open"
	Claimed         Status = "claimed"
	MaxBudget              = 150_000
	MaxOrderWeight         = 2_000
	DemoOrderWeight        = 500
)

var (
	ErrInvalidOrder = errors.New("некорректная корзина, сумма или срок")
	ErrConflict     = errors.New("состояние или версия заказа изменились")
	ErrClaimed      = errors.New("заказ уже принят")
	ErrExpired      = errors.New("срок заказа истёк")
)

type Item struct {
	Name                 string
	Quantity             int64
	Unit                 string
	ExpectedMaxPrice     int64
	SubstitutionsAllowed bool
}

type Details struct {
	RecipientID uuid.UUID
	AddressID   uuid.UUID
	Address     string
	Area        Point
	StoreID     uuid.UUID
	Items       []Item
	ItemBudget  int64
	Reward      int64
	WeightGrams int
	WindowStart time.Time
	WindowEnd   time.Time
}

type Order struct {
	ID         uuid.UUID
	CustomerID uuid.UUID
	Details    Details
	Status     Status
	Version    int
	PaymentID  uuid.UUID
	HelperID   uuid.UUID
	Delivery   Delivery
	Events     []Event
}

func NewOrder(id, customerID uuid.UUID, details Details, now time.Time) (Order, error) {
	if details.WindowStart.IsZero() {
		details.WindowStart = now
	}
	if details.WeightGrams == 0 {
		details.WeightGrams = DemoOrderWeight
	}
	if details.ItemBudget <= 0 || details.ItemBudget > MaxBudget || details.Reward < 0 ||
		details.Reward > math.MaxInt64-details.ItemBudget || details.WeightGrams < 0 || details.WeightGrams > MaxOrderWeight ||
		!details.WindowEnd.After(now) || !details.WindowEnd.After(details.WindowStart) ||
		len(details.Items) == 0 || len(details.Items) > 30 || utf8.RuneCountInString(details.Address) > 160 {
		return Order{}, ErrInvalidOrder
	}
	items := make([]Item, len(details.Items))
	remaining := details.ItemBudget
	for i, item := range details.Items {
		item.Name = strings.TrimSpace(item.Name)
		item.Unit = strings.TrimSpace(item.Unit)
		if item.Name == "" || utf8.RuneCountInString(item.Name) > 100 || item.Unit == "" || utf8.RuneCountInString(item.Unit) > 20 ||
			item.Quantity <= 0 || item.Quantity > 100 || item.ExpectedMaxPrice < 0 || item.ExpectedMaxPrice > remaining/item.Quantity {
			return Order{}, ErrInvalidOrder
		}
		remaining -= item.ExpectedMaxPrice * item.Quantity
		items[i] = item
	}
	details.Items = items
	details.Address = strings.TrimSpace(details.Address)
	details.WindowStart = details.WindowStart.UTC()
	details.WindowEnd = details.WindowEnd.UTC()
	return Order{ID: id, CustomerID: customerID, Details: details, Status: Draft, Version: 1}, nil
}

func (o Order) Total() int64 { return o.Details.ItemBudget + o.Details.Reward }

func (o *Order) StartCheckout(paymentID uuid.UUID, version int, now time.Time) error {
	if o.Status != Draft || o.Version != version {
		return ErrConflict
	}
	if !o.Details.WindowEnd.After(now) {
		return ErrExpired
	}
	o.Status = AwaitingPayment
	o.PaymentID = paymentID
	o.Version++
	return nil
}

func (o *Order) OpenAfterFunding(paymentID uuid.UUID, amount int64, currency string, now time.Time) error {
	if o.Status != AwaitingPayment || o.PaymentID != paymentID || o.Total() != amount || currency != "RUB" {
		return ErrConflict
	}
	if !o.Details.WindowEnd.After(now) {
		return ErrExpired
	}
	o.Status = Open
	o.Version++
	return nil
}

func (o *Order) Claim(helperID uuid.UUID, version int, now time.Time) error {
	if o.Status == Claimed {
		return ErrClaimed
	}
	if o.Status != Open || o.Version != version {
		return ErrConflict
	}
	if !o.Details.WindowEnd.After(now) {
		return ErrExpired
	}
	o.Status = Claimed
	o.HelperID = helperID
	o.Version++
	return nil
}
