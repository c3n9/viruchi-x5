package infrastructure

import (
	"context"
	"crypto/rand"
	"embed"
	"errors"
	"fmt"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Postgres struct {
	pool    *pgxpool.Pool
	codeKey [32]byte
}

func OpenPostgres(ctx context.Context, dsn string) (*Postgres, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("неверный VYRUCHI_DATABASE_URL")
	}
	if schema := cfg.ConnConfig.RuntimeParams["search_path"]; schema != "" {
		cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	}
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	store := &Postgres{pool: pool}
	if err := store.migrate(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("PostgreSQL migration: %w", err)
	}
	return store, nil
}

func (p *Postgres) Close()                         { p.pool.Close() }
func (p *Postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }
func (p *Postgres) CodeKey() [32]byte              { return p.codeKey }

func (p *Postgres) migrate(ctx context.Context) error {
	return pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(801234606)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())"); err != nil {
			return err
		}
		files, err := migrations.ReadDir("migrations")
		if err != nil {
			return err
		}
		for _, file := range files {
			var applied bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name=$1)", file.Name()).Scan(&applied); err != nil {
				return err
			}
			if applied {
				continue
			}
			sql, err := migrations.ReadFile("migrations/" + file.Name())
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, string(sql), pgx.QueryExecModeSimpleProtocol); err != nil {
				return fmt.Errorf("%s: %w", file.Name(), err)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations(name) VALUES ($1)", file.Name()); err != nil {
				return err
			}
		}
		if _, err := rand.Read(p.codeKey[:]); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO app_settings(key,value) VALUES ('delivery-key',$1) ON CONFLICT DO NOTHING", p.codeKey[:]); err != nil {
			return err
		}
		var stored []byte
		if err := tx.QueryRow(ctx, "SELECT value FROM app_settings WHERE key='delivery-key'").Scan(&stored); err != nil {
			return err
		}
		if len(stored) != len(p.codeKey) {
			return errors.New("invalid delivery verification key")
		}
		copy(p.codeKey[:], stored)
		return nil
	})
}

func (p *Postgres) View(ctx context.Context, fn func(application.Reader) error) error {
	return pgx.BeginTxFunc(ctx, p.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(raw pgx.Tx) error {
		tx := postgresTx{ctx: ctx, tx: raw}
		domainErr := fn(&tx)
		if tx.err != nil {
			return tx.err
		}
		return domainErr
	})
}

func (p *Postgres) Within(ctx context.Context, fn func(application.Transaction) error) error {
	for attempt := 0; attempt < 5; attempt++ {
		err := pgx.BeginTxFunc(ctx, p.pool, pgx.TxOptions{IsoLevel: pgx.Serializable}, func(raw pgx.Tx) error {
			tx := postgresTx{ctx: ctx, tx: raw}
			domainErr := fn(&tx)
			if tx.err != nil {
				return tx.err
			}
			return domainErr
		})
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			return err
		}
		if pgErr.Code == "23505" && pgErr.ConstraintName == "orders_receipt_idx" {
			return application.ErrReceiptUsed
		}
		if pgErr.Code != "40001" && pgErr.Code != "40P01" &&
			!(pgErr.Code == "23505" && pgErr.ConstraintName == "request_log_pkey") {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 15 * time.Millisecond):
		}
	}
	return errors.New("конкурирующие записи в PostgreSQL")
}

type postgresTx struct {
	ctx context.Context
	tx  pgx.Tx
	err error
}

func (p *postgresTx) exec(query string, args ...any) {
	if p.err != nil {
		return
	}
	_, p.err = p.tx.Exec(p.ctx, query, args...)
}

func (p *postgresTx) found(err error) bool {
	if errors.Is(err, pgx.ErrNoRows) {
		return false
	}
	p.err = err
	return err == nil
}

func scanRows[T any](p *postgresTx, query string, decode func(pgx.CollectableRow) (T, error), args ...any) []T {
	if p.err != nil {
		return nil
	}
	res, err := p.tx.Query(p.ctx, query, args...)
	if err != nil {
		p.err = err
		return nil
	}
	out, err := pgx.CollectRows(res, decode)
	p.err = err
	return out
}
