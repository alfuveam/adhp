package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/alfuveam/adhp/backend/config"
	"github.com/alfuveam/adhp/backend/generated"
	"github.com/alfuveam/adhp/backend/internal"
	"github.com/alfuveam/adhp/backend/internal/resilience"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	port := config.Port
	if port == "" {
		port = ":8301"
	} else if port[0] != ':' {
		port = ":" + port
	}

	// "adhp healthcheck": usado pelo healthcheck do Docker (imagem scratch, sem
	// wget/curl). Sai 0 se a API responde em /v1/health.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(resilience.Healthcheck("http://127.0.0.1" + port + "/v1/health"))
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, fmt.Sprintf(
		"user=%s password=%s host=%s port=%s dbname=%s",
		config.DatabaseUser,
		config.DatabasePassword,
		config.DatabaseHost,
		config.DatabasePort,
		config.DatabaseName,
	))

	if err != nil {
		log.Fatal(err)
	}

	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		panic(err)
	}

	server := internal.NewAPIServer(port, generated.New(pool))
	server.Run()
}
