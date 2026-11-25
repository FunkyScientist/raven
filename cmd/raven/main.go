package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/FunkyScientist/raven/internal/admin"
	"github.com/FunkyScientist/raven/internal/app"
	"github.com/FunkyScientist/raven/internal/config"
	"github.com/FunkyScientist/raven/internal/db"
	"github.com/FunkyScientist/raven/internal/logx"
)

var version = "dev"

func main() {
	config.LoadDotEnv(".env")
	root := &cobra.Command{Use: "raven", Short: "Self-hosted alerting hub", SilenceUsage: true}
	root.AddCommand(serveCmd(), migrateCmd(), versionCmd(), openapiCmd())
	root.AddCommand(adminCmd())
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

func signalCtx() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

func serveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run the API, dashboard and workers",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			log := logx.New(os.Stderr, cfg.LogLevel, cfg.LogFormat)
			ctx, cancel := signalCtx()
			defer cancel()
			if err := app.Run(ctx, cfg, log, version); err != nil {
				log.Error("fatal", "err", err)
				return err
			}
			return nil
		},
	}
}

func migrateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "migrate",
		Short: "Apply database migrations and exit",
		RunE: func(cmd *cobra.Command, _ []string) error {
			url, err := config.LoadDB()
			if err != nil {
				return err
			}
			log := logx.New(os.Stderr, "info", "text")
			ctx, cancel := signalCtx()
			defer cancel()
			pool, err := db.Open(ctx, url)
			if err != nil {
				return err
			}
			defer pool.Close()
			return db.Migrate(ctx, pool, log)
		},
	}
}

func openapiCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "openapi",
		Short:  "Print the admin API OpenAPI spec",
		Hidden: true,
		RunE: func(*cobra.Command, []string) error {
			b, err := json.MarshalIndent(admin.OpenAPI(), "", "  ")
			if err != nil {
				return err
			}
			_, err = os.Stdout.Write(append(b, '\n'))
			return err
		},
	}
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use: "version",
		Run: func(*cobra.Command, []string) { fmt.Println(version) },
	}
}
