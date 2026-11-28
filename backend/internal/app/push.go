package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	orderhttp "github.com/c3n9/viruchi-x5/backend/internal/orders/delivery/http"
	"github.com/c3n9/viruchi-x5/backend/internal/push"
	"go.uber.org/fx"
)

func registerPush(lifecycle fx.Lifecycle, config Config, demo orderhttp.DemoConfig, api *orderhttp.API, inbox *application.Service, store application.UnitOfWork) error {
	if config.FCMProject == "" {
		return nil
	}
	devices, ok := store.(push.Store)
	if !ok {
		return errors.New("Android push requires PostgreSQL")
	}
	ctx, cancel := context.WithCancel(context.Background())
	sender, err := push.NewFCM(ctx, config.FCMProject)
	if err != nil {
		cancel()
		return err
	}
	service := push.New(devices, inbox, sender, demo.Profiles)
	api.EnablePush(service)
	done := make(chan struct{})
	lifecycle.Append(fx.Hook{
		OnStart: func(context.Context) error {
			go func() {
				defer close(done)
				ticker := time.NewTicker(5 * time.Second)
				defer ticker.Stop()
				for {
					if err := service.Dispatch(ctx); err != nil && ctx.Err() == nil {
						slog.Warn("Не удалось проверить очередь Android push", "error", err)
					}
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
					}
				}
			}()
			return nil
		},
		OnStop: func(stop context.Context) error {
			cancel()
			select {
			case <-done:
				return nil
			case <-stop.Done():
				return stop.Err()
			}
		},
	})
	return nil
}
