package push

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	"github.com/google/uuid"
)

const lifetime = 15 * time.Minute

var ErrUnregistered = errors.New("FCM registration expired")
var ErrInvalidDevice = errors.New("invalid push device")

type Device struct {
	ID         uuid.UUID
	ActorID    uuid.UUID
	Token      string
	Generation uuid.UUID
	StartedAt  time.Time
}

type Store interface {
	SavePushDevice(context.Context, uuid.UUID, uuid.UUID, string) error
	DeletePushDevice(context.Context, uuid.UUID, uuid.UUID) error
	PushDevices(context.Context) ([]Device, error)
	ClaimPush(context.Context, Device, application.Notice) (int, error)
	FinishPush(context.Context, Device, string, int, bool, time.Duration) error
	DiscardPushDevice(context.Context, Device) error
}

type Sender interface {
	Send(context.Context, string, time.Duration) error
}

type Service struct {
	store   Store
	inbox   *application.Service
	sender  Sender
	profile map[uuid.UUID]application.Actor
}

func New(store Store, inbox *application.Service, sender Sender, profiles map[string]application.Actor) *Service {
	actors := make(map[uuid.UUID]application.Actor, len(profiles))
	for _, actor := range profiles {
		actors[actor.ID] = actor
	}
	return &Service{store: store, inbox: inbox, sender: sender, profile: actors}
}

func (s *Service) Register(ctx context.Context, device, actor uuid.UUID, token string) error {
	if len(token) < 20 || len(token) > 4096 {
		return ErrInvalidDevice
	}
	for _, character := range token {
		if character <= ' ' || character >= 127 {
			return ErrInvalidDevice
		}
	}
	return s.store.SavePushDevice(ctx, device, actor, token)
}

func (s *Service) Unregister(ctx context.Context, device, actor uuid.UUID) error {
	return s.store.DeletePushDevice(ctx, device, actor)
}

func (s *Service) Dispatch(ctx context.Context) error {
	devices, err := s.store.PushDevices(ctx)
	if err != nil {
		return err
	}
	for _, device := range devices {
		actor, ok := s.profile[device.ActorID]
		if !ok {
			continue
		}
		if err := s.deliver(ctx, device, actor); err != nil && ctx.Err() == nil {
			slog.Warn("Ошибка доставки Android push", "error", err)
		}
	}
	return ctx.Err()
}

func (s *Service) deliver(ctx context.Context, device Device, actor application.Actor) error {
	notices, err := s.inbox.Notices(ctx, actor)
	if err != nil {
		return err
	}
	seen := make(map[uuid.UUID]bool)
	for _, notice := range notices {
		ttl := time.Until(notice.At.Add(lifetime))
		if ttl <= 0 || !notice.At.After(device.StartedAt) {
			break
		}
		if notice.OrderID != nil {
			if seen[*notice.OrderID] {
				continue
			}
			seen[*notice.OrderID] = true
		}
		if notice.Read {
			continue
		}
		attempt, err := s.store.ClaimPush(ctx, device, notice)
		if err != nil {
			return err
		}
		if attempt == 0 {
			continue
		}
		sendCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err = s.sender.Send(sendCtx, device.Token, ttl)
		cancel()
		if errors.Is(err, ErrUnregistered) {
			return s.store.DiscardPushDevice(ctx, device)
		}
		backoff := time.Duration(1<<min(attempt, 6)) * 5 * time.Second
		finishErr := s.store.FinishPush(ctx, device, notice.ID, attempt, err == nil, backoff)
		if err != nil || finishErr != nil {
			return errors.Join(err, finishErr)
		}
	}
	return nil
}
