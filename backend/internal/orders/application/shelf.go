package application

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/domain"
	"github.com/google/uuid"
)

const (
	shelfFood     = "food"
	shelfMedicine = "medicine"
)

var ErrInvalidShelf = errors.New("проверьте категорию, статус, получателя или права на полку")

type StockItem struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	Category  string     `json:"category"`
	Status    string     `json:"status"`
	Version   int        `json:"version"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
	Author    *uuid.UUID `json:"author,omitempty"`
}
type ShelfAccess struct {
	Member   uuid.UUID `json:"member"`
	Food     string    `json:"food"`
	Medicine string    `json:"medicine"`
}
type Invitation struct {
	ID        uuid.UUID   `json:"id"`
	Owner     uuid.UUID   `json:"owner"`
	Access    ShelfAccess `json:"access"`
	ExpiresAt time.Time   `json:"expires_at"`
}
type Shelf struct {
	Owner   uuid.UUID     `json:"owner"`
	Items   []StockItem   `json:"items"`
	Shares  []ShelfAccess `json:"shares,omitempty"`
	Pending []Invitation  `json:"pending,omitempty"`
	Own     bool          `json:"own"`
	Access  *ShelfAccess  `json:"access,omitempty"`
}
type ShelfView struct {
	Shelves     []Shelf      `json:"shelves"`
	Invitations []Invitation `json:"invitations"`
}
type StockChange struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Category string    `json:"category"`
	Status   string    `json:"status"`
	Version  int       `json:"version"`
}

func (a ShelfAccess) scope(category string) string {
	if category == shelfFood {
		return a.Food
	}
	return a.Medicine
}
func (h Shelf) permission(user uuid.UUID, category string) string {
	if user == h.Owner {
		return "edit"
	}
	for _, access := range h.Shares {
		if access.Member == user {
			return access.scope(category)
		}
	}
	return ""
}
func (s *Service) shelfActor(actor Actor) bool {
	return (actor.Role == Customer && actor.ID == s.catalog.CustomerID) || (actor.Role == Recipient && actor.ID == s.catalog.RecipientID)
}
func defaultShelf(owner uuid.UUID) Shelf {
	items := make([]StockItem, 0, 2)
	for _, name := range []string{"Молоко", "Хлеб"} {
		items = append(items, StockItem{ID: uuid.NewSHA1(owner, []byte(name)), Name: name, Category: shelfFood, Status: "unknown", Version: 1})
	}
	return Shelf{Owner: owner, Items: items}
}
func (s *Service) Shelves(ctx context.Context, actor Actor) (ShelfView, error) {
	out := ShelfView{Shelves: []Shelf{}, Invitations: []Invitation{}}
	if !s.shelfActor(actor) {
		return out, ErrForbidden
	}
	err := s.store.View(ctx, func(tx Reader) error {
		for _, owner := range []uuid.UUID{s.catalog.CustomerID, s.catalog.RecipientID} {
			shelf, exists := tx.Shelf(owner)
			if !exists {
				shelf = defaultShelf(owner)
			}
			if owner == actor.ID {
				shelf.Own = true
				out.Shelves = append(out.Shelves, shelf)
				continue
			}
			for _, invite := range shelf.Pending {
				if invite.Access.Member == actor.ID && invite.ExpiresAt.After(s.now()) {
					out.Invitations = append(out.Invitations, invite)
				}
			}
			for _, access := range shelf.Shares {
				if access.Member != actor.ID {
					continue
				}
				items := []StockItem{}
				for _, item := range shelf.Items {
					if access.scope(item.Category) != "" {
						items = append(items, item)
					}
				}
				out.Shelves = append(out.Shelves, Shelf{Owner: owner, Items: items, Access: &access})
			}
		}
		return nil
	})
	return out, err
}

func validStock(change StockChange) bool {
	if change.Category != shelfFood && change.Category != shelfMedicine {
		return false
	}
	switch change.Status {
	case "unknown", "in_stock", "running_low", "out_of_stock":
		return true
	}
	return false
}
func (s *Service) ChangeStock(ctx context.Context, actor Actor, owner uuid.UUID, change StockChange) (StockItem, error) {
	var item StockItem
	if !s.shelfActor(actor) {
		return item, ErrForbidden
	}
	if !validStock(change) {
		return item, ErrInvalidShelf
	}
	err := s.store.Within(ctx, func(tx Transaction) error {
		shelf, ok := tx.Shelf(owner)
		if !ok {
			if owner != actor.ID {
				return ErrNotFound
			}
			shelf = defaultShelf(owner)
		}
		if shelf.permission(actor.ID, change.Category) != "edit" {
			return ErrForbidden
		}
		shelf.Items = slices.Clone(shelf.Items)
		index := slices.IndexFunc(shelf.Items, func(item StockItem) bool { return item.ID == change.ID })
		if change.ID == uuid.Nil {
			name := strings.TrimSpace(change.Name)
			if change.Version != 0 || name == "" || utf8.RuneCountInString(name) > 100 || len(shelf.Items) >= 100 {
				return ErrInvalidShelf
			}
			for _, other := range shelf.Items {
				if other.Category == change.Category && strings.EqualFold(other.Name, name) {
					return domain.ErrConflict
				}
			}
			item = StockItem{ID: s.newID(), Name: name, Category: change.Category}
		} else {
			if index < 0 {
				return ErrNotFound
			}
			item = shelf.Items[index]
			if item.Version != change.Version || item.Category != change.Category {
				return domain.ErrConflict
			}
		}
		now := s.now().UTC()
		item.Status = change.Status
		item.UpdatedAt = &now
		item.Author = &actor.ID
		item.Version++
		if index < 0 {
			shelf.Items = append(shelf.Items, item)
		} else {
			shelf.Items[index] = item
		}
		tx.PutShelf(shelf)
		return nil
	})
	return item, err
}

func validPermission(value string) bool { return value == "" || value == "view" || value == "edit" }

func (s *Service) Invite(ctx context.Context, actor Actor, access ShelfAccess) (Invitation, error) {
	if !s.shelfActor(actor) {
		return Invitation{}, ErrForbidden
	}
	if access.Member == actor.ID || (access.Member != s.catalog.CustomerID && access.Member != s.catalog.RecipientID) ||
		!validPermission(access.Food) || !validPermission(access.Medicine) || (access.Food == "" && access.Medicine == "") {
		return Invitation{}, ErrInvalidShelf
	}
	invite := Invitation{ID: s.newID(), Owner: actor.ID, Access: access, ExpiresAt: s.now().Add(24 * time.Hour)}
	err := s.store.Within(ctx, func(tx Transaction) error {
		shelf, ok := tx.Shelf(actor.ID)
		if !ok {
			shelf = defaultShelf(actor.ID)
		}
		shelf.Pending = slices.DeleteFunc(slices.Clone(shelf.Pending), func(old Invitation) bool { return old.Access.Member == access.Member })
		shelf.Pending = append(shelf.Pending, invite)
		tx.PutShelf(shelf)
		return nil
	})
	return invite, err
}
func (s *Service) AcceptInvite(ctx context.Context, actor Actor, id uuid.UUID) error {
	if !s.shelfActor(actor) {
		return ErrForbidden
	}
	return s.store.Within(ctx, func(tx Transaction) error {
		for _, owner := range []uuid.UUID{s.catalog.CustomerID, s.catalog.RecipientID} {
			shelf, ok := tx.Shelf(owner)
			if !ok {
				continue
			}
			for _, invite := range shelf.Pending {
				if invite.ID != id || invite.Access.Member != actor.ID || !invite.ExpiresAt.After(s.now()) {
					continue
				}
				shelf.Pending = slices.DeleteFunc(slices.Clone(shelf.Pending), func(other Invitation) bool { return other.ID == id })
				replacement := invite.Access
				shares := slices.Clone(shelf.Shares)
				for _, current := range shares {
					if current.Member != actor.ID {
						continue
					}
					if replacement.Food == "" {
						replacement.Food = current.Food
					}
					if replacement.Medicine == "" {
						replacement.Medicine = current.Medicine
					}
				}
				shelf.Shares = slices.DeleteFunc(shares, func(access ShelfAccess) bool { return access.Member == actor.ID })
				shelf.Shares = append(shelf.Shares, replacement)
				tx.PutShelf(shelf)
				return nil
			}
		}
		return ErrNotFound
	})
}
func (s *Service) Revoke(ctx context.Context, actor Actor, member uuid.UUID, category string) error {
	if !s.shelfActor(actor) {
		return ErrForbidden
	}
	if category != "" && category != shelfFood && category != shelfMedicine {
		return ErrInvalidShelf
	}
	return s.store.Within(ctx, func(tx Transaction) error {
		shelf, ok := tx.Shelf(actor.ID)
		if !ok {
			return ErrNotFound
		}
		shelf.Shares = slices.Clone(shelf.Shares)
		for i, access := range shelf.Shares {
			if access.Member != member {
				continue
			}
			if category == shelfFood {
				access.Food = ""
			}
			if category == shelfMedicine {
				access.Medicine = ""
			}
			if category == "" {
				access.Food = ""
				access.Medicine = ""
			}
			shelf.Shares[i] = access
		}
		shelf.Shares = slices.DeleteFunc(shelf.Shares, func(access ShelfAccess) bool { return access.Food == "" && access.Medicine == "" })
		pending := slices.Clone(shelf.Pending)
		for i, invite := range pending {
			if invite.Access.Member != member {
				continue
			}
			if category == "" || category == shelfFood {
				invite.Access.Food = ""
			}
			if category == "" || category == shelfMedicine {
				invite.Access.Medicine = ""
			}
			pending[i] = invite
		}
		shelf.Pending = slices.DeleteFunc(pending, func(invite Invitation) bool {
			return invite.Access.Food == "" && invite.Access.Medicine == ""
		})
		tx.PutShelf(shelf)
		return nil
	})
}

func (s *Service) Replenish(ctx context.Context, actor Actor, id uuid.UUID, items []int) error {
	if !s.shelfActor(actor) {
		return ErrForbidden
	}
	return s.store.Within(ctx, func(tx Transaction) error {
		order, ok := tx.Order(id)
		if !ok || order.Details.RecipientID != actor.ID || order.Status != domain.Completed ||
			order.Delivery.Resolution != "accepted" || !slices.ContainsFunc(order.Events, func(ev domain.Event) bool { return ev.Action == "accept-review" }) {
			return ErrNotFound
		}
		if len(items) == 0 || len(items) > len(order.Details.Items) {
			return ErrInvalidShelf
		}
		shelf, ok := tx.Shelf(actor.ID)
		if !ok {
			shelf = defaultShelf(actor.ID)
		}
		shelf.Items = slices.Clone(shelf.Items)
		replenished := slices.Clone(order.Delivery.Replenished)
		now := s.now().UTC()
		for _, index := range items {
			if index < 0 || index >= len(order.Details.Items) {
				return ErrInvalidShelf
			}
			if slices.Contains(replenished, index) {
				continue
			}
			replenished = append(replenished, index)
			name := order.Details.Items[index].Name
			i := slices.IndexFunc(shelf.Items, func(item StockItem) bool { return item.Category == shelfFood && strings.EqualFold(item.Name, name) })
			if i < 0 {
				if len(shelf.Items) >= 100 {
					return ErrInvalidShelf
				}
				shelf.Items = append(shelf.Items, StockItem{ID: s.newID(), Name: name, Category: shelfFood})
				i = len(shelf.Items) - 1
			}
			item := &shelf.Items[i]
			item.Status = "in_stock"
			item.Version++
			item.Author = &actor.ID
			item.UpdatedAt = &now
		}
		if len(replenished) > len(order.Delivery.Replenished) {
			order.Delivery.Replenished = replenished
			order.Transition(domain.Completed, "shelf-replenished", now)
			tx.PutOrder(order)
			tx.PutShelf(shelf)
		}
		return nil
	})
}
