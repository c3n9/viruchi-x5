package application

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
)

type Notice struct {
	ID      string     `json:"id"`
	Title   string     `json:"title"`
	OrderID *uuid.UUID `json:"order_id,omitempty"`
	At      time.Time  `json:"at"`
	Read    bool       `json:"read"`
}

var eventTitles = map[string]string{
	"funded":         "Поручение опубликовано",
	"claimed":        "Помощник назначен",
	"start-shopping": "Помощник собирает покупки",
	"start-delivery": "Покупки в пути",
	"delay":          "Помощник сообщил о задержке",
	"arrive":         "Помощник прибыл",
	"submit-review":  "Открыта фотосверка",
	"accept-review":  "Список сверен",
	"dispute":        "Открыт спор",
	"settled":        "Демо-расчёт завершён",
	"cancelled":      "Поручение закрыто",
}

func (s *Service) Notices(ctx context.Context, actor Actor) ([]Notice, error) {
	notices := []Notice{}
	err := s.store.View(ctx, func(tx Reader) error {
		read := tx.NoticeReads(actor.ID)
		for _, order := range tx.Orders(OrderQuery{Participant: actor.ID}) {
			if !order.Participant(actor.ID) {
				continue
			}
			for _, ev := range order.Events {
				title, ok := eventTitles[ev.Action]
				if !ok {
					continue
				}
				key := order.ID.String() + ":" + ev.At.Format(time.RFC3339Nano) + ":" + ev.Action
				notices = append(notices, Notice{ID: key, Title: title, OrderID: &order.ID, At: ev.At, Read: read[key]})
			}
		}
		if s.shelfActor(actor) {
			for _, owner := range []uuid.UUID{s.catalog.CustomerID, s.catalog.RecipientID} {
				shelf, ok := tx.Shelf(owner)
				if !ok {
					continue
				}
				for _, invite := range shelf.Pending {
					if invite.Access.Member != actor.ID || !invite.ExpiresAt.After(s.now()) {
						continue
					}
					key := invite.ID.String()
					notices = append(notices, Notice{ID: key, Title: "Приглашение к семейной полке", At: invite.ExpiresAt.Add(-24 * time.Hour), Read: read[key]})
				}
				for _, item := range shelf.Items {
					if item.Category != shelfFood || item.UpdatedAt == nil || shelf.permission(actor.ID, item.Category) == "" || item.Author == nil || *item.Author == actor.ID {
						continue
					}
					key := item.ID.String() + ":" + item.UpdatedAt.Format(time.RFC3339Nano)
					notices = append(notices, Notice{ID: key, Title: "Обновились запасы продуктов", At: *item.UpdatedAt, Read: read[key]})
				}
			}
		}
		return nil
	})
	slices.SortFunc(notices, func(a, b Notice) int { return b.At.Compare(a.At) })
	if len(notices) > 100 {
		notices = notices[:100]
	}
	return notices, err
}

func (s *Service) ReadNotices(ctx context.Context, actor Actor) error {
	notices, err := s.Notices(ctx, actor)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(notices))
	for _, notice := range notices {
		if !notice.Read {
			ids = append(ids, notice.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return s.store.Within(ctx, func(tx Transaction) error { tx.MarkNotices(actor.ID, ids); return nil })
}
