package application

import (
	"context"
	"slices"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/domain"
)

// RoadRouter projects delivery areas onto the public demo road network.
type RoadRouter interface {
	Stop(domain.Point) domain.Point
	Route([]domain.Point) (domain.RoadPath, bool)
}

func (s *Service) RouteOrders(ctx context.Context, actor Actor) ([]domain.Order, error) {
	if actor.Role != Helper {
		return nil, ErrForbidden
	}
	orders, err := s.List(ctx, actor)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(orders, func(order domain.Order) bool {
		if order.HelperID != actor.ID {
			return true
		}
		switch order.Status {
		case domain.Claimed, domain.Shopping, domain.Bought, domain.Delivering:
			return false
		default:
			return true
		}
	}), nil
}
