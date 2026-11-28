package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	orderhttp "github.com/c3n9/viruchi-x5/backend/internal/orders/delivery/http"
	"github.com/c3n9/viruchi-x5/backend/internal/orders/infrastructure"
	"github.com/google/uuid"
	"go.uber.org/fx"
)

type Config struct {
	Address     string
	DatabaseURL string
	WebDir      string
	Container   bool
	FCMProject  string
}

var APIModule = fx.Module("api",
	fx.Provide(
		demoConfig,
		demoBatchLimits,
		func() func() time.Time { return time.Now },
		func() func() uuid.UUID { return uuid.New },
		openStore,
		infrastructure.NewDemoRoads,
		func(config orderhttp.DemoConfig) application.DemoCatalog { return config.Catalog },
		application.NewService,
		orderhttp.New,
		newServer,
	),
	fx.Invoke(registerPush, registerServer, registerExpiry),
)

func demoBatchLimits() application.BatchLimits {
	return application.BatchLimits{MaxOrders: 3, MaxWeightGrams: 4_000}
}

func demoConfig() orderhttp.DemoConfig {
	catalog := application.DemoCatalog{
		CustomerID:  uuid.MustParse("00000000-0000-4000-8000-000000000001"),
		RecipientID: uuid.MustParse("00000000-0000-4000-8000-000000000002"),
		AddressID:   uuid.MustParse("00000000-0000-4000-8000-000000000003"),
		StoreID:     uuid.MustParse("00000000-0000-4000-8000-000000000004"),
	}
	return orderhttp.DemoConfig{Catalog: catalog, Profiles: map[string]application.Actor{
		"customer":  {ID: catalog.CustomerID, Role: application.Customer},
		"recipient": {ID: catalog.RecipientID, Role: application.Recipient},
		"helper":    {ID: uuid.MustParse("00000000-0000-4000-8000-000000000005"), Role: application.Helper},
		"helper-2":  {ID: uuid.MustParse("00000000-0000-4000-8000-000000000006"), Role: application.Helper},
		"moderator": {ID: uuid.MustParse("00000000-0000-4000-8000-000000000007"), Role: application.Moderator},
	}}
}

func openStore(lifecycle fx.Lifecycle, config Config) (application.UnitOfWork, error) {
	if config.DatabaseURL == "" {
		return infrastructure.NewMemoryStore(), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store, err := infrastructure.OpenPostgres(ctx, config.DatabaseURL)
	if err != nil {
		return nil, err
	}
	lifecycle.Append(fx.Hook{OnStop: func(context.Context) error { store.Close(); return nil }})
	return store, nil
}

func newServer(api *orderhttp.API, config Config, store application.UnitOfWork) (*http.Server, error) {
	address := config.Address
	if address == "" {
		address = "127.0.0.1:8080"
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || (!net.ParseIP(host).IsLoopback() && !(config.Container && host == "0.0.0.0" && config.DatabaseURL != "")) {
		return nil, fmt.Errorf("VYRUCHI_ADDR должен быть loopback-адресом с портом, например 127.0.0.1:8080")
	}
	handler := api.Handler()
	mux := http.NewServeMux()
	mux.Handle("/readyz", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if database, ok := store.(interface{ Ping(context.Context) error }); ok {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if database.Ping(ctx) != nil {
				http.Error(w, "database unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		handler.ServeHTTP(w, r)
	}))
	mux.Handle("/api/", handler)
	mux.Handle("/healthz", handler)
	if config.WebDir != "" {
		root, err := filepath.Abs(config.WebDir)
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(filepath.Join(root, "index.html")); err != nil {
			return nil, fmt.Errorf("Flutter Web: %w", err)
		}
		mux.Handle("/", http.FileServer(http.Dir(root)))
	}
	return &http.Server{
		Addr: address, Handler: mux, ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second,
		MaxHeaderBytes: 16 << 10,
	}, nil
}

func registerExpiry(lifecycle fx.Lifecycle, service *application.Service) {
	var cancel context.CancelFunc
	done := make(chan struct{})
	lifecycle.Append(fx.Hook{OnStart: func(start context.Context) error {
		if err := service.Expire(start); err != nil {
			return err
		}
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background())
		go func() {
			defer close(done)
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if err := service.Expire(ctx); err != nil && ctx.Err() == nil {
						slog.Error("Не удалось закрыть просроченные заявки", "error", err)
					}
				}
			}
		}()
		return nil
	}, OnStop: func(ctx context.Context) error {
		cancel()
		select {
		case <-done:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}})
}

func registerServer(lifecycle fx.Lifecycle, shutdown fx.Shutdowner, server *http.Server) {
	lifecycle.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			var config net.ListenConfig
			listener, err := config.Listen(ctx, "tcp", server.Addr)
			if err != nil {
				return err
			}
			slog.Info("Демо API запущен", "address", listener.Addr().String())
			go func() {
				if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
					slog.Error("HTTP-сервер остановился с ошибкой", "error", err)
					_ = shutdown.Shutdown(fx.ExitCode(1))
				}
			}()
			return nil
		},
		OnStop: server.Shutdown,
	})
}
