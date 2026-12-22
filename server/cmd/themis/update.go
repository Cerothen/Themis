package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/Cerothen/themis/server/internal/guard"
	"github.com/Cerothen/themis/server/internal/updater"
	"github.com/Cerothen/themis/server/internal/version"
)

func updateCmd() *cobra.Command {
	var check, requested, stable bool
	var to string
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Install the newest release and restart the service (run as root for an installed service)",
		Long: `Install the newest release and restart the service.

Run it as root where the server is an installed service. The web app does the same under
Settings, Updates, and makes a backup first; here, run "themis backup" yourself before it.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := load(cmd)
			if err != nil {
				return err
			}
			if cfg.Updates.ReleasesURL == "" {
				return errors.New("updates.releasesUrl is empty in the configuration")
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), 20*time.Minute)
			defer cancel()
			if !requested {
				return update(ctx, cfg.Updates.ReleasesURL, to, !stable, check)
			}
			v, err := updater.Requested(updater.Spool)
			if v == "" && err == nil {
				return nil
			}
			if err == nil {
				err = update(ctx, cfg.Updates.ReleasesURL, v, true, false)
			}
			o := updater.Outcome{Version: v, Done: err == nil, At: time.Now()}
			if err != nil {
				o.Error = err.Error()
			}
			return errors.Join(err, updater.Report(updater.Status, o))
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "only say whether there is a newer release")
	cmd.Flags().StringVar(&to, "to", "", "install this version instead of the newest")
	cmd.Flags().BoolVar(&stable, "stable", false, "leave out releases marked as a preview")
	cmd.Flags().BoolVar(&requested, "requested", false, "install what the web app asked for (the helper service runs this)")
	_ = cmd.Flags().MarkHidden("requested")
	return cmd
}

func update(ctx context.Context, list, to string, previews, check bool) error {
	client := guard.NewClient(guard.Options{AllowPrivate: true, Timeout: 10 * time.Minute})
	rels, err := updater.Fetch(ctx, client, list)
	if err != nil {
		return err
	}
	rel := updater.Newest(rels, previews)
	if to != "" {
		rel = nil
		for i := range rels {
			if rels[i].Version == to {
				rel = &rels[i]
			}
		}
		if rel == nil {
			return fmt.Errorf("there is no release %s", to)
		}
	}
	if rel == nil || version.Number(rel.Version) <= version.Number(version.Version) {
		if to != "" && rel.Version != version.Version {
			return updater.ErrOlder
		}
		fmt.Println(version.Version, "is the newest version")
		return nil
	}
	if check {
		fmt.Println(rel.Version, "is available;", version.Version, "is installed")
		return nil
	}
	fmt.Println("Installing", rel.Version)
	if err := updater.Apply(ctx, client, rel, updater.Executable()); err != nil {
		return err
	}
	fmt.Println("Updated to", rel.Version)
	return nil
}
