// Command nook is the single server binary.
// With no arguments it serves HTTP. `nook healthcheck` probes the local
// /healthz endpoint and is what the image HEALTHCHECK runs.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/anpoltanov/nook/internal/auth"
	"github.com/anpoltanov/nook/internal/config"
	"github.com/anpoltanov/nook/internal/httpapi"
	"github.com/anpoltanov/nook/internal/store/sqlite"
	"github.com/anpoltanov/nook/web"
)

const usage = `usage: nook [serve|healthcheck|user]

  serve           start the HTTP server (default)
  healthcheck     exit 0 when local GET /healthz returns 200
  user add        create an account
  user password   set a password from NOOK_PASSWORD or --password
`

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "nook: %v\n", err)
		os.Exit(1)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(log)

	args := os.Args[1:]
	cmd, args, err := splitCommand(args)
	if err != nil {
		fmt.Fprint(os.Stderr, err.Error())
		os.Exit(2)
	}

	var runErr error
	switch cmd {
	case "serve":
		runErr = serve(log, cfg)
	case "healthcheck":
		runErr = healthcheck(cfg)
	case "user":
		runErr = userCommand(cfg, args)
	case "help", "-h", "--help":
		fmt.Fprint(os.Stdout, usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "nook: unknown command %q\n%s", cmd, usage)
		os.Exit(2)
	}
	if runErr != nil {
		log.Error("stopped", "err", runErr.Error(), "command", cmd)
		os.Exit(1)
	}
}

// splitCommand separates the subcommand from its arguments.
// serve and healthcheck take none. user keeps the rest, including flags.
func splitCommand(args []string) (string, []string, error) {
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
		args = args[1:]
	}
	switch cmd {
	case "user", "help", "-h", "--help":
		return cmd, args, nil
	case "serve", "healthcheck":
		if len(args) > 0 {
			return "", nil, fmt.Errorf("nook: %s: unexpected argument %q\n%s", cmd, args[0], usage)
		}
		return cmd, args, nil
	default:
		return "", nil, fmt.Errorf("nook: unknown command %q\n%s", cmd, usage)
	}
}

func openStore(cfg config.Config) (*sqlite.DB, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return nil, fmt.Errorf("data dir: %w", err)
	}
	return sqlite.Open(context.Background(), cfg.DBPath())
}

func serve(log *slog.Logger, cfg config.Config) error {
	st, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer func() {
		if err := st.Close(); err != nil {
			log.Error("close store", "err", err.Error())
		}
	}()

	created, err := auth.Bootstrap(context.Background(), st, auth.BootstrapInput{
		Username:    cfg.BootstrapUsername,
		Password:    cfg.BootstrapPassword,
		DisplayName: cfg.BootstrapDisplayName,
		Locale:      cfg.DefaultLocale,
		Timezone:    cfg.DefaultTimezone,
	})
	if err != nil {
		return err
	}
	if created {
		log.Info("created bootstrap admin", "username", cfg.BootstrapUsername)
	}

	srv := &http.Server{
		Addr: cfg.Addr(),
		Handler: httpapi.New(log, st, web.FS(), httpapi.Options{
			CookieSecure:    cfg.CookieSecure(),
			DefaultLocale:   cfg.DefaultLocale,
			DefaultTimezone: cfg.DefaultTimezone,
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening",
			"addr", srv.Addr,
			"data_dir", cfg.DataDir,
			"base_url", cfg.BaseURL,
		)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		log.Info("shutting down")
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(sctx); err != nil {
			return err
		}
		return nil
	}
}

func healthcheck(cfg config.Config) error {
	return checkHealth(cfg.HealthURL())
}

func checkHealth(rawURL string) error {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(rawURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %s", rawURL, resp.Status)
	}
	return nil
}
