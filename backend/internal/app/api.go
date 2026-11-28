package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	orderhttp "github.com/c3n9/viruchi-x5/backend/internal/orders/delivery/http"
	"github.com/c3n9/viruchi-x5/backend/internal/orders/infrastructure"
	"github.com/google/uuid"
	"go.uber.org/fx"
)

type Config struct {
	Address string
}

var APIModule = fx.Module("api",
	fx.Provide(
		demoConfig,
		demoBatchLimits,
		func() func() time.Time { return time.Now },
		func() func() uuid.UUID { return uuid.New },
		fx.Annotate(infrastructure.NewMemoryStore, fx.As(new(application.UnitOfWork))),
		func(config orderhttp.DemoConfig) application.DemoCatalog { return config.Catalog },
		application.NewService,
		orderhttp.New,
		newServer,
	),
	fx.Invoke(registerServer),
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
	}}
}

func newServer(api *orderhttp.API, config Config) (*http.Server, error) {
	address := config.Address
	if address == "" {
		address = "127.0.0.1:8080"
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return nil, fmt.Errorf("VYRUCHI_ADDR должен быть loopback-адресом с портом, например 127.0.0.1:8080")
	}
	return &http.Server{
		Addr: address, Handler: api.Handler(), ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second,
		MaxHeaderBytes: 16 << 10,
	}, nil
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
