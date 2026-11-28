package main

import (
	"log/slog"
	"os"

	"github.com/c3n9/viruchi-x5/backend/internal/app"
	"go.uber.org/fx"
)

func main() {
	config := app.Config{
		Address:     os.Getenv("VYRUCHI_ADDR"),
		DatabaseURL: os.Getenv("VYRUCHI_DATABASE_URL"),
		WebDir:      os.Getenv("VYRUCHI_WEB_DIR"),
		Container:   os.Getenv("VYRUCHI_CONTAINER") == "1",
		FCMProject:  os.Getenv("VYRUCHI_FCM_PROJECT"),
	}
	if config.DatabaseURL == "" && os.Getenv("VYRUCHI_MEMORY") != "1" {
		slog.Error("Укажите VYRUCHI_DATABASE_URL или запустите docker compose up --build")
		os.Exit(1)
	}
	fx.New(fx.Supply(config), app.APIModule).Run()
}
