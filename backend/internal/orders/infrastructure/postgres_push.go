package infrastructure

import (
	"context"
	"errors"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	"github.com/c3n9/viruchi-x5/backend/internal/push"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (p *Postgres) SavePushDevice(ctx context.Context, id, actor uuid.UUID, token string) error {
	err := pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		// Serialize registrations even before this installation has a row.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 50319))", id.String()); err != nil {
			return err
		}
		// A role switch forgets the old profile's delivery history. A token
		// refresh for the same profile keeps it.
		if _, err := tx.Exec(ctx, "DELETE FROM push_devices WHERE id=$1 AND actor_id<>$2", id, actor); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO push_devices(id, actor_id, token, generation) VALUES ($1,$2,$3,$4)
			ON CONFLICT (id) DO UPDATE SET token=EXCLUDED.token, refreshed_at=now()`, id, actor, token, uuid.New())
		return err
	})
	var violation *pgconn.PgError
	if errors.As(err, &violation) && violation.Code == "23505" && violation.ConstraintName == "push_devices_token_key" {
		return push.ErrInvalidDevice
	}
	return err
}

func (p *Postgres) DeletePushDevice(ctx context.Context, id, actor uuid.UUID) error {
	_, err := p.pool.Exec(ctx, "DELETE FROM push_devices WHERE id=$1 AND actor_id=$2", id, actor)
	return err
}

func (p *Postgres) PushDevices(ctx context.Context) ([]push.Device, error) {
	if _, err := p.pool.Exec(ctx, "DELETE FROM push_devices WHERE refreshed_at < now()-interval '30 days'"); err != nil {
		return nil, err
	}
	if _, err := p.pool.Exec(ctx, "DELETE FROM push_deliveries WHERE occurred_at < now()-interval '1 day'"); err != nil {
		return nil, err
	}
	rows, err := p.pool.Query(ctx, "SELECT id, actor_id, token, generation, started_at FROM push_devices")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (push.Device, error) {
		var device push.Device
		err := row.Scan(&device.ID, &device.ActorID, &device.Token, &device.Generation, &device.StartedAt)
		return device, err
	})
}

func (p *Postgres) ClaimPush(ctx context.Context, device push.Device, notice application.Notice) (int, error) {
	var attempt int
	err := p.pool.QueryRow(ctx, `INSERT INTO push_deliveries(generation, notice_id, occurred_at, next_attempt, attempts)
		SELECT generation, $3, $4, now()+interval '1 minute', 1 FROM push_devices WHERE generation=$1 AND token=$2 FOR KEY SHARE
		ON CONFLICT (generation, notice_id) DO UPDATE SET
			next_attempt=EXCLUDED.next_attempt, attempts=push_deliveries.attempts+1
		WHERE NOT push_deliveries.delivered AND push_deliveries.next_attempt <= now()
		RETURNING attempts`, device.Generation, device.Token, notice.ID, notice.At).Scan(&attempt)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return attempt, err
}

func (p *Postgres) FinishPush(ctx context.Context, device push.Device, noticeID string, attempt int, sent bool, backoff time.Duration) error {
	_, err := p.pool.Exec(ctx, `UPDATE push_deliveries SET delivered=$4, next_attempt=now()+$5::interval
		WHERE generation=$1 AND notice_id=$2 AND attempts=$3`, device.Generation, noticeID, attempt, sent, backoff)
	return err
}

func (p *Postgres) DiscardPushDevice(ctx context.Context, device push.Device) error {
	_, err := p.pool.Exec(ctx, "DELETE FROM push_devices WHERE generation=$1 AND token=$2", device.Generation, device.Token)
	return err
}
