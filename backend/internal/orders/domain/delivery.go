package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	Shopping   Status = "shopping"
	Bought     Status = "bought"
	Delivering Status = "delivering"
	Arrived    Status = "arrived"
	Reviewing  Status = "reviewing"
	Accepted   Status = "accepted"
	Completed  Status = "completed"
	Disputed   Status = "disputed"
	Cancelled  Status = "cancelled"
)

var ErrInvalidDelivery = errors.New("проверьте сумму, чек, фото или состав заказа")

type Delivery struct {
	Actual           int64
	ReceiptReference string
	ReceiptPhoto     []byte
	Photo            []byte
	CodeDigest       []byte
	CodeUntil        time.Time
	Attempts         int
	Payout           int64
	Refund           int64
	Problem          string
	Delayed          bool
	Position         *Location
	Replenished      []int
	Resolution       string
}

type Location struct {
	Latitude  float64
	Longitude float64
	At        time.Time
}

type Event struct {
	Version int       `json:"version"`
	Action  string    `json:"action"`
	Status  Status    `json:"status"`
	At      time.Time `json:"at"`
}

func (o Order) Participant(id uuid.UUID) bool {
	return id == o.CustomerID || id == o.Details.RecipientID || (o.HelperID != uuid.Nil && id == o.HelperID)
}

func (o Order) Active() bool {
	switch o.Status {
	case Claimed, Shopping, Bought, Delivering, Arrived, Reviewing, Accepted:
		return true
	default:
		return false
	}
}

func (o *Order) Event(action string, now time.Time) {
	// Copy first because the transaction may roll back.
	events := make([]Event, len(o.Events)+1)
	copy(events, o.Events)
	events[len(events)-1] = Event{Version: o.Version, Action: action, Status: o.Status, At: now.UTC()}
	o.Events = events
}

func (o *Order) Transition(status Status, action string, now time.Time) {
	o.Status = status
	o.Version++
	o.Event(action, now)
}

func (o *Order) Settle(accept bool, now time.Time) {
	o.Delivery.Payout = o.Delivery.Actual
	o.Delivery.Refund = o.Total() - o.Delivery.Actual
	if accept {
		o.Delivery.Resolution = "accepted"
		o.Delivery.Payout += o.Details.Reward
		o.Delivery.Refund -= o.Details.Reward
	} else {
		o.Delivery.Resolution = "refund"
	}
	o.Delivery.CodeDigest = nil
	o.Delivery.Position = nil
	o.Transition(Completed, "settled", now)
}
