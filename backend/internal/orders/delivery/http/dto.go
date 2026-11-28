package orderhttp

import (
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	"github.com/c3n9/viruchi-x5/backend/internal/orders/domain"
	"github.com/google/uuid"
)

type profile struct {
	ID          uuid.UUID        `json:"id"`
	Role        application.Role `json:"role"`
	RecipientID *uuid.UUID       `json:"recipient_id,omitempty"`
	AddressID   *uuid.UUID       `json:"address_id,omitempty"`
	StoreID     *uuid.UUID       `json:"store_id,omitempty"`
}

type itemView struct {
	Name                 string `json:"name"`
	Quantity             int64  `json:"quantity"`
	Unit                 string `json:"unit"`
	ExpectedMaxPrice     int64  `json:"expected_max_price"`
	SubstitutionsAllowed bool   `json:"substitutions_allowed"`
}

type createOrder struct {
	RecipientID uuid.UUID  `json:"recipient_id"`
	AddressID   uuid.UUID  `json:"address_id"`
	StoreID     uuid.UUID  `json:"store_id"`
	Items       []itemView `json:"items"`
	ItemBudget  int64      `json:"item_budget"`
	Reward      int64      `json:"reward"`
	WeightGrams int        `json:"weight_grams"`
	WindowStart time.Time  `json:"window_start"`
	WindowEnd   time.Time  `json:"window_end"`
}

func (input createOrder) details() domain.Details {
	items := make([]domain.Item, 0, len(input.Items))
	for _, item := range input.Items {
		items = append(items, domain.Item(item))
	}
	return domain.Details{
		RecipientID: input.RecipientID, AddressID: input.AddressID, StoreID: input.StoreID,
		Items: items, ItemBudget: input.ItemBudget, Reward: input.Reward, WeightGrams: input.WeightGrams,
		WindowStart: input.WindowStart, WindowEnd: input.WindowEnd,
	}
}

type orderView struct {
	ID          uuid.UUID     `json:"id"`
	RecipientID *uuid.UUID    `json:"recipient_id,omitempty"`
	AddressID   *uuid.UUID    `json:"address_id,omitempty"`
	HelperID    *uuid.UUID    `json:"helper_id,omitempty"`
	StoreID     uuid.UUID     `json:"store_id"`
	Status      domain.Status `json:"status"`
	Version     int           `json:"version"`
	Items       []itemView    `json:"items"`
	ItemBudget  int64         `json:"item_budget"`
	Reward      int64         `json:"reward"`
	Fee         int64         `json:"fee"`
	Total       int64         `json:"total"`
	WeightGrams int           `json:"weight_grams"`
	WindowStart time.Time     `json:"window_start"`
	WindowEnd   time.Time     `json:"window_end"`
}

func orderResponse(order domain.Order, participant bool) orderView {
	details := order.Details
	response := orderView{
		ID: order.ID, StoreID: details.StoreID, Status: order.Status, Version: order.Version,
		ItemBudget: details.ItemBudget, Reward: details.Reward, Fee: 0, Total: order.Total(), WeightGrams: details.WeightGrams,
		WindowStart: details.WindowStart, WindowEnd: details.WindowEnd,
	}
	if participant {
		response.RecipientID = &details.RecipientID
		response.AddressID = &details.AddressID
		if order.HelperID != uuid.Nil {
			response.HelperID = &order.HelperID
		}
	}
	response.Items = make([]itemView, 0, len(details.Items))
	for _, item := range details.Items {
		response.Items = append(response.Items, itemView(item))
	}
	return response
}

type paymentView struct {
	ID       uuid.UUID                 `json:"id"`
	Amount   int64                     `json:"amount"`
	Currency string                    `json:"currency"`
	Status   application.PaymentStatus `json:"status"`
	Demo     bool                      `json:"demo"`
}

func paymentResponse(payment application.Payment) paymentView {
	return paymentView{payment.ID, payment.Amount, payment.Currency, payment.Status, true}
}
