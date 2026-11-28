package application

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/domain"
	"github.com/google/uuid"
)

var (
	ErrCode        = errors.New("неверный, просроченный или заблокированный код")
	ErrCodeLocked  = errors.New("лимит попыток исчерпан")
	ErrReceiptUsed = errors.New("этот чек уже привязан к другому заказу")
)

type Command struct {
	Version   int      `json:"version"`
	Actual    int64    `json:"actual"`
	Reference string   `json:"reference"`
	Checks    []int    `json:"checks"`
	Code      string   `json:"code"`
	Reason    string   `json:"reason"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Photo     []byte   `json:"-"`
}

func (s *Service) List(ctx context.Context, actor Actor) ([]domain.Order, error) {
	orders := make([]domain.Order, 0)
	err := s.store.View(ctx, func(tx Reader) error {
		query := OrderQuery{Participant: actor.ID}
		if actor.Role == Moderator {
			query = OrderQuery{Statuses: []domain.Status{domain.Disputed}}
		}
		orders = append(orders, tx.Orders(query)...)
		return nil
	})
	slices.SortFunc(orders, func(a, b domain.Order) int {
		if d := a.Details.WindowEnd.Compare(b.Details.WindowEnd); d != 0 {
			return d
		}
		return strings.Compare(a.ID.String(), b.ID.String())
	})
	return orders, err
}

func (s *Service) Act(ctx context.Context, actor Actor, id uuid.UUID, action, key string, input Command) (domain.Order, error) {
	raw, _ := json.Marshal(input)
	h := sha256.New()
	if action == "confirm-delivery" {
		h = hmac.New(sha256.New, s.codeKey[:])
	}
	h.Write(raw)
	h.Write(input.Photo)
	fingerprint := hex.EncodeToString(h.Sum(nil))
	request := Mutation{actor.ID, id, action, key}
	var result domain.Order
	var attemptError error
	err := s.store.Within(ctx, func(tx Transaction) error {
		attemptError = nil
		if saved, ok := tx.Mutation(request); ok {
			if saved.Fingerprint != fingerprint {
				return ErrKeyConflict
			}
			result = saved.Result.Order
			if saved.Consent {
				attemptError = ErrCode
			}
			return nil
		}
		order, found := tx.Order(id)
		if !found || (!order.Participant(actor.ID) && !(actor.Role == Moderator && order.Status == domain.Disputed)) {
			return ErrNotFound
		}
		if input.Version != order.Version {
			return domain.ErrConflict
		}
		now := s.now()
		if err := s.apply(tx, &order, actor, action, input, now); err != nil {
			if !errors.Is(err, ErrCode) {
				return err
			}
			attemptError = err
		}
		tx.PutOrder(order)
		result = order
		if action != "position" && action != "stop-position" {
			saved := order
			saved.Delivery.CodeDigest = nil
			saved.Delivery.Position = nil
			if len(saved.Delivery.ReceiptPhoto) > 0 {
				saved.Delivery.ReceiptPhoto = []byte{1}
			}
			if len(saved.Delivery.Photo) > 0 {
				saved.Delivery.Photo = []byte{1}
			}
			tx.PutMutation(request, RecordedMutation{Fingerprint: fingerprint, Consent: attemptError != nil, Result: Result{Order: saved}})
		}
		return nil
	})
	if err != nil {
		return domain.Order{}, err
	}
	return result, attemptError
}

func (s *Service) apply(tx Transaction, o *domain.Order, actor Actor, action string, in Command, now time.Time) error {
	helper := actor.Role == Helper && actor.ID == o.HelperID
	recipient := actor.ID == o.Details.RecipientID
	customer := actor.ID == o.CustomerID
	allowed := false
	target := o.Status
	switch action {
	case "start-shopping":
		allowed = helper && o.Status == domain.Claimed
		target = domain.Shopping
	case "receipt-photo", "delivery-photo":
		receipt := action == "receipt-photo"
		allowed = helper && ((receipt && o.Status == domain.Shopping) || (!receipt && o.Status == domain.Arrived))
		if len(in.Photo) == 0 {
			return domain.ErrInvalidDelivery
		}
		if allowed {
			if receipt {
				o.Delivery.ReceiptPhoto = in.Photo
			} else {
				o.Delivery.Photo = in.Photo
			}
		}
	case "receipt":
		allowed = helper && o.Status == domain.Shopping
		if !allowed {
			break
		}
		reference := strings.TrimSpace(in.Reference)
		if len(o.Delivery.ReceiptPhoto) == 0 || in.Actual <= 0 || in.Actual > o.Details.ItemBudget || utf8.RuneCountInString(reference) < 3 || utf8.RuneCountInString(reference) > 128 {
			return domain.ErrInvalidDelivery
		}
		if tx.ReceiptUsed(reference, o.ID) {
			return ErrReceiptUsed
		}
		o.Delivery.Actual = in.Actual
		o.Delivery.ReceiptReference = reference
		target = domain.Bought
	case "start-delivery":
		allowed = helper && o.Status == domain.Bought
		target = domain.Delivering
	case "delay", "position", "stop-position":
		allowed = helper && o.Status == domain.Delivering
		if !allowed {
			break
		}
		if action == "delay" {
			o.Delivery.Delayed = true
			break
		}
		if action == "stop-position" {
			o.Delivery.Position = nil
			break
		}
		if in.Latitude == nil || in.Longitude == nil || math.Abs(*in.Latitude) > 90 || math.Abs(*in.Longitude) > 180 {
			return domain.ErrInvalidDelivery
		}
		const rounding = 300.0
		o.Delivery.Position = &domain.Location{
			Latitude:  math.Round(*in.Latitude*rounding) / rounding,
			Longitude: math.Round(*in.Longitude*rounding) / rounding,
			At:        now.UTC(),
		}
	case "arrive":
		allowed = helper && o.Status == domain.Delivering
		if allowed {
			o.Delivery.Position = nil
		}
		target = domain.Arrived
	case "submit-review":
		allowed = helper && o.Status == domain.Arrived
		if allowed && len(o.Delivery.Photo) == 0 {
			return domain.ErrInvalidDelivery
		}
		target = domain.Reviewing
	case "accept-review":
		allowed = recipient && o.Status == domain.Reviewing
		if allowed && !allChecked(in.Checks, len(o.Details.Items)) {
			return domain.ErrInvalidDelivery
		}
		target = domain.Accepted
	case "dispute":
		allowed = (recipient || customer || helper) && o.Delivery.Actual > 0 && o.Active()
		if !allowed {
			break
		}
		reason := strings.TrimSpace(in.Reason)
		if reason == "" || utf8.RuneCountInString(reason) > 280 {
			return domain.ErrInvalidDelivery
		}
		o.Delivery.Problem = reason
		o.Delivery.CodeDigest = nil
		o.Delivery.Position = nil
		target = domain.Disputed
	case "confirm-delivery":
		if !helper || o.Status != domain.Accepted {
			break
		}
		if o.Delivery.Attempts >= 5 {
			return ErrCodeLocked
		}
		if len(o.Delivery.CodeDigest) == 0 || !o.Delivery.CodeUntil.After(now) || !hmac.Equal(o.Delivery.CodeDigest, s.digest(o.ID, in.Code)) {
			o.Delivery.Attempts++
			return ErrCode
		}
		settle(tx, o, true, now)
		return nil
	case "resolve-accept", "resolve-refund":
		if actor.Role != Moderator || o.Status != domain.Disputed {
			break
		}
		settle(tx, o, action == "resolve-accept", now)
		return nil
	case "cancel":
		allowed = customer && (o.Status == domain.Draft || o.Status == domain.AwaitingPayment || o.Status == domain.Open || o.Status == domain.Claimed)
		if allowed {
			cancel(tx, o, now)
			return nil
		}
	default:
		return ErrNotFound
	}
	if !allowed {
		return domain.ErrConflict
	}
	if action == "position" || action == "stop-position" {
		return nil
	}
	o.Transition(target, action, now)
	return nil
}

func allChecked(checks []int, count int) bool {
	if len(checks) != count {
		return false
	}
	seen := make([]bool, count)
	for _, check := range checks {
		if check < 0 || check >= count || seen[check] {
			return false
		}
		seen[check] = true
	}
	return true
}

func (s *Service) digest(id uuid.UUID, code string) []byte {
	h := hmac.New(sha256.New, s.codeKey[:])
	h.Write(id[:])
	h.Write([]byte(code))
	return h.Sum(nil)
}

func (s *Service) IssueCode(ctx context.Context, actor Actor, id uuid.UUID) (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	err = s.store.Within(ctx, func(tx Transaction) error {
		order, ok := tx.Order(id)
		if !ok || actor.ID != order.Details.RecipientID {
			return ErrNotFound
		}
		if order.Status != domain.Accepted {
			return domain.ErrConflict
		}
		if order.Delivery.Attempts >= 5 && order.Delivery.CodeUntil.After(s.now()) {
			return ErrCodeLocked
		}
		order.Delivery.CodeDigest = s.digest(id, code)
		order.Delivery.CodeUntil = s.now().Add(15 * time.Minute)
		order.Delivery.Attempts = 0
		tx.PutOrder(order)
		return nil
	})
	if err != nil {
		return "", err
	}
	return code, nil
}

func cancel(tx Transaction, order *domain.Order, now time.Time) {
	if payment, ok := tx.Payment(order.PaymentID); ok {
		if payment.Status == Funded {
			order.Delivery.Refund = order.Total()
			payment.Status = Refunded
		} else {
			payment.Status = Voided
		}
		tx.PutPayment(payment)
	}
	order.Transition(domain.Cancelled, "cancelled", now)
}

func settle(tx Transaction, order *domain.Order, accept bool, now time.Time) {
	if payment, ok := tx.Payment(order.PaymentID); ok {
		payment.Status = Settled
		tx.PutPayment(payment)
	}
	order.Settle(accept, now)
}

func (s *Service) Expire(ctx context.Context) error {
	return s.store.Within(ctx, func(tx Transaction) error {
		now := s.now()
		for _, order := range tx.Orders(OrderQuery{Statuses: []domain.Status{domain.Open, domain.AwaitingPayment}}) {
			if (order.Status == domain.Open || order.Status == domain.AwaitingPayment) && !order.Details.WindowEnd.After(now) {
				cancel(tx, &order, now)
				tx.PutOrder(order)
			}
		}
		tx.ClearExpiredLocations(now.Add(-2 * time.Minute))
		return nil
	})
}
