package main

import (
	"os"

	"github.com/c3n9/viruchi-x5/backend/internal/app"
	"go.uber.org/fx"
)

func main() {
	fx.New(fx.Supply(app.Config{Address: os.Getenv("VYRUCHI_ADDR")}), app.APIModule).Run()
}
