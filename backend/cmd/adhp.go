package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/alfuveam/adhp/backend/config"
	"github.com/alfuveam/adhp/backend/generated"
	"github.com/alfuveam/adhp/backend/internal"
	"github.com/alfuveam/adhp/backend/internal/migrations"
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
	poolCfg, err := pgxpool.ParseConfig(fmt.Sprintf(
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
	poolCfg.MaxConns = 25
	poolCfg.MinConns = 2
	poolCfg.MaxConnLifetime = time.Hour
	poolCfg.MaxConnIdleTime = 30 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)

	if err != nil {
		log.Fatal(err)
	}

	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		panic(err)
	}

	migrateCtx, cancel := context.WithTimeout(ctx, time.Minute)
	err = migrations.Up(migrateCtx, pool)
	cancel()
	if err != nil {
		log.Fatalf("migrations: %v", err)
	}
	log.Println("migrations applied")

	server := internal.NewAPIServer(port, generated.New(pool))
	server.Run()
}
