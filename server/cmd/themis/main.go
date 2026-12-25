// Command themis is the parental control server.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/Cerothen/themis/server/internal/api"
	v1 "github.com/Cerothen/themis/server/internal/api/v1"
	"github.com/Cerothen/themis/server/internal/app"
	"github.com/Cerothen/themis/server/internal/backup"
	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/db"
	"github.com/Cerothen/themis/server/internal/guard"
	"github.com/Cerothen/themis/server/internal/policyspec"
	"github.com/Cerothen/themis/server/internal/store"
	"github.com/Cerothen/themis/server/internal/updater"
	"github.com/Cerothen/themis/server/internal/version"
)

func main() {
	if err := root().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func root() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "themis",
		Short:         "Self-hosted parental control server",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	config.RegisterFlags(cmd.PersistentFlags())
	cmd.AddCommand(serveCmd(), migrateCmd(), userCmd(), versionCmd(), openapiCmd(), backupCmd(), restoreCmd(), demoCmd(), updateCmd())
	return cmd
}

func load(cmd *cobra.Command) (config.Config, error) {
	cfg, path, err := config.Load(cmd.Flags())
	if err != nil {
		return cfg, err
	}
	setupLogging(cfg.Log)
	if path != "" {
		slog.Debug("config loaded", "path", path)
	}
	return cfg, nil
}

func setupLogging(l config.Log) {
	var level slog.Level
	_ = level.UnmarshalText([]byte(l.Level))
	opts := &slog.HandlerOptions{Level: level}
	var h slog.Handler = slog.NewTextHandler(os.Stderr, opts)
	if l.Format == "json" {
		h = slog.NewJSONHandler(os.Stderr, opts)
	}
	slog.SetDefault(slog.New(h))
}

func serveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run the server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := load(cmd)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			if !cfg.Security.AllowPrivateFetch {
				guard.Default()
			}
			exe := updater.Executable() // before an update moves it
			a, err := app.Open(ctx, cfg)
			if err != nil {
				return err
			}
			n, _ := a.Auth.UserCount(ctx)
			if n == 0 {
				slog.Warn("no accounts yet: open the web UI to create the first admin, or run `themis user create`")
			}
			err = a.Serve(ctx)
			if closed := a.Close(); !errors.Is(err, app.ErrRestart) {
				return errors.Join(err, closed)
			}
			stop()
			slog.Info("starting the new version")
			return updater.Restart(exe)
		},
	}
}

func migrateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "migrate",
		Short: "Apply database migrations and exit",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := load(cmd)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
				return err
			}
			d, err := store.Open(cmd.Context(), cfg.DataDir)
			if err != nil {
				return err
			}
			return d.Close()
		},
	}
}

func userCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "user", Short: "Manage built-in accounts"}

	var name string
	var admin bool
	create := &cobra.Command{
		Use:   "create <username>",
		Short: "Create a built-in account (password read from stdin or prompted)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := openForCLI(cmd)
			if err != nil {
				return err
			}
			defer a.Close()
			pw, err := readPassword()
			if err != nil {
				return err
			}
			id, err := a.Auth.CreateBuiltinUser(cmd.Context(), args[0], name, pw, admin)
			if err != nil {
				return err
			}
			fmt.Println("created", args[0], id)
			return nil
		},
	}
	create.Flags().StringVar(&name, "name", "", "display name")
	create.Flags().BoolVar(&admin, "admin", true, "make an application administrator")

	reset := &cobra.Command{
		Use:   "reset-password <username>",
		Short: "Set a new password (read from stdin or prompted)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := openForCLI(cmd)
			if err != nil {
				return err
			}
			defer a.Close()
			pw, err := readPassword()
			if err != nil {
				return err
			}
			id, err := userID(cmd.Context(), a, args[0])
			if err != nil {
				return err
			}
			if err := a.Auth.SetPassword(cmd.Context(), id, pw, ""); err != nil {
				return err
			}
			if err := a.Auth.RevokeTokens(cmd.Context(), id); err != nil {
				return err
			}
			fmt.Println("password updated for", args[0])
			return nil
		},
	}
	second := &cobra.Command{
		Use:   "reset-second-step <username>",
		Short: "Take away the authenticator app, passkeys and recovery codes of somebody who lost them",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := openForCLI(cmd)
			if err != nil {
				return err
			}
			defer a.Close()
			id, err := userID(cmd.Context(), a, args[0])
			if err != nil {
				return err
			}
			if err := a.Auth.ResetSecondStep(cmd.Context(), id); err != nil {
				return err
			}
			fmt.Println(args[0], "signs in with the password alone now")
			return nil
		},
	}
	cmd.AddCommand(create, reset, second)
	return cmd
}

// openForCLI opens storage without OIDC discovery or TLS, which the CLI doesn't need.
func backupCmd() *cobra.Command {
	var out string
	var media bool
	cmd := &cobra.Command{
		Use:   "backup",
		Short: "Write the data directory to a .tar.gz archive (safe while the server runs)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := load(cmd)
			if err != nil {
				return err
			}
			d, err := db.Open(cfg.DataDir)
			if err != nil {
				return err
			}
			defer d.Close()
			if out == "" {
				out = "themis-backup-" + time.Now().UTC().Format("20060102-150405") + ".tar.gz"
			}
			f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				return err
			}
			if err := errors.Join(backup.Write(cmd.Context(), d, cfg.DataDir, f, media), f.Close()); err != nil {
				os.Remove(out)
				return err
			}
			fmt.Fprintln(os.Stderr, "Backup written to", out)
			return nil
		},
	}
	cmd.Flags().StringVarP(&out, "output", "o", "", "archive to write (default themis-backup-<time>.tar.gz)")
	cmd.Flags().BoolVar(&media, "media", false, "include screenshots")
	return cmd
}

func restoreCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "restore <archive>",
		Short: "Restore a backup archive into the data directory (stop the server first)",
		Long:  "Restore a backup archive into the data directory (stop the server first). For an encrypted backup set THEMIS_BACKUP_PASSPHRASE.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := load(cmd)
			if err != nil {
				return err
			}
			f, err := os.Open(args[0])
			if err != nil {
				return err
			}
			defer f.Close()
			src, err := backup.Decrypt(f, os.Getenv("THEMIS_BACKUP_PASSPHRASE"))
			if err != nil {
				return err
			}
			moved, err := backup.Restore(src, cfg.DataDir, force)
			if err != nil {
				return err
			}
			if moved != "" {
				fmt.Fprintln(os.Stderr, "Previous data moved to", moved)
			}
			fmt.Fprintln(os.Stderr, "Restored into", cfg.DataDir+". Start the server; it updates the database if the backup is older.")
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "move an existing data directory aside instead of refusing")
	return cmd
}

func openForCLI(cmd *cobra.Command) (*app.App, error) {
	cfg, err := load(cmd)
	if err != nil {
		return nil, err
	}
	cfg.Auth.OIDC.Enabled = false
	cfg.Listen.TLS = config.TLSProxy
	return app.Open(cmd.Context(), cfg)
}

func userID(ctx context.Context, a *app.App, username string) (id string, err error) {
	if err := a.DB.QueryRowContext(ctx, `SELECT id FROM user WHERE username = lower(?)`, username).Scan(&id); err != nil {
		return "", fmt.Errorf("no user %q", username)
	}
	return id, nil
}

func readPassword() (string, error) {
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		fmt.Fprint(os.Stderr, "Password (not shown): ")
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", fmt.Errorf("read password: %w", err)
		}
		return string(b), nil
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return "", fmt.Errorf("read password: %w", err)
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Run: func(*cobra.Command, []string) {
			fmt.Printf("%s (commit %s, built %s)\n", version.Version, version.Commit, version.BuiltAt)
		},
	}
}

func openapiCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "openapi",
		Short: "Print the OpenAPI document as YAML",
		RunE: func(cmd *cobra.Command, _ []string) error {
			spec, err := policyspec.Load()
			if err != nil {
				return err
			}
			a := api.New(chi.NewRouter(), &v1.Deps{Spec: spec})
			b, err := a.OpenAPI().YAML()
			if err != nil {
				return err
			}
			_, err = os.Stdout.Write(b)
			return err
		},
	}
}
