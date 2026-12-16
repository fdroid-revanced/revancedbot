package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"

	lewlog "github.com/lewtec/lewkit/x/logging"
	"github.com/lewtec/lewkit/x/taskgroup"
	"github.com/lewtec/lewkit/x/taskgroup/progress"
	"github.com/lucasew/revancedbot/internal/afterwait"
	"github.com/lucasew/revancedbot/internal/app"
	"github.com/lucasew/revancedbot/internal/config"
	"github.com/lucasew/revancedbot/internal/logging"
	"github.com/lucasew/revancedbot/internal/version"
	"github.com/spf13/cobra"
)

var (
	cfgFile   string
	cacheFlag string

	sessionMu  sync.Mutex
	session    *taskgroup.Session
	sessionCtx context.Context
)

// NewRoot builds the revancedbot command tree.
func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "revancedbot",
		Short:         "Build a simple binary F-Droid repo of ReVanced-patched apps",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       version.Version,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if err := requireConfigIfSet(); err != nil {
				return err
			}
			cfg := optionalConfig(args)
			if err := installLogLevel(cmd, cfg.LogLevelOrDefault()); err != nil {
				return err
			}
			baseCtx := cmd.Context()
			if baseCtx == nil {
				baseCtx = context.Background()
			}
			baseCtx = afterwait.With(baseCtx)
			sess, ctx := taskgroup.New(baseCtx, limitsFromConfig(cfg))
			sessionMu.Lock()
			session = sess
			sessionCtx = ctx
			sessionMu.Unlock()
			cmd.SetContext(ctx)
			return nil
		},
		PersistentPostRunE: func(cmd *cobra.Command, args []string) error {
			return CloseSession()
		},
	}

	root.PersistentFlags().StringVar(&cfgFile, "config", "", "override path to revancedbot.yaml (default: REPO/revancedbot.yaml)")
	root.PersistentFlags().StringVar(&cacheFlag, "cache", "", "cache directory (default: mkdtemp; tools/stock/signing)")

	root.AddCommand(
		newVersionCmd(),
		newKeysCmd(),
		newFetchToolsCmd(),
		newListJobsCmd(),
		newDownloadCmd(),
		newPatchCmd(),
		newFDroidInitCmd(),
		newFDroidUpdateCmd(),
		newRunCmd(),
		newSmokeCmd(),
	)
	wrapRunE(root)
	return root
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintln(cmd.OutOrStdout(), version.Version)
		},
	}
}

// requireConfigIfSet enforces the public --config contract: when the flag is
// set the file must exist, including on commands that take no REPO.
func requireConfigIfSet() error {
	if cfgFile == "" {
		return nil
	}
	if _, err := os.Stat(cfgFile); err != nil {
		return fmt.Errorf("config %s: %w", cfgFile, err)
	}
	return nil
}

func optionalConfig(args []string) *config.Config {
	if len(args) < 1 {
		return nil
	}
	cfg, err := config.LoadFromRepo(args[0], cacheFlag, cfgFile)
	if err != nil {
		return nil
	}
	return cfg
}

func installLogLevel(cmd *cobra.Command, name string) error {
	level, err := config.ParseLogLevel(name)
	if err != nil {
		return err
	}
	h := lewlog.NewHandler(os.Stderr, &slog.HandlerOptions{Level: level})
	logger := slog.New(h)
	// Keep slog.Default in sync so any leftover stdlib slog calls match.
	slog.SetDefault(logger)
	ctx := cmd.Context()
	if ctx == nil {
		ctx = logging.NewRootContext(logger)
	} else {
		ctx = logging.ContextWithLogger(ctx, logger)
	}
	cmd.SetContext(ctx)
	return nil
}

// limitsFromConfig returns lewkit DefaultLimits with a tighter Internet cap,
// optionally overridden by pool_* in REPO/revancedbot.yaml when present.
//
// Map pool trick: child tasks use PoolKind; Control is unlimited, Internet/IO/CPU
// share the session semaphores. Packages Map stays Control (orchestrate only);
// stock HTTP goes through httpclient.WithProgress as Internet tasks — so this
// Internet limit is what caps concurrent APK downloads/scrapes (not the Map).
// Do not put packages Map on Internet while downloads also take Internet or
// you can deadlock (parent holds a slot, child HTTP wants another).
func limitsFromConfig(cfg *config.Config) taskgroup.Limits {
	limits := taskgroup.DefaultLimits()
	// Prefer fewer parallel store scrapes (403/429). lewkit default is 4.
	limits.Internet = 2
	if cfg == nil {
		return limits
	}
	if cfg.PoolIO > 0 {
		limits.IO = cfg.PoolIO
	}
	if cfg.PoolCPU > 0 {
		limits.CPU = cfg.PoolCPU
	}
	if cfg.PoolInternet > 0 {
		limits.Internet = cfg.PoolInternet
	}
	return limits
}

// CloseSession waits for the taskgroup Session and runs after-wait hooks.
// The progress TUI is owned by progress.Run around each RunE. Cobra skips
// PersistentPostRun when RunE fails, so main must call this after Execute as
// well. Idempotent.
func CloseSession() error {
	sessionMu.Lock()
	sess := session
	sctx := sessionCtx
	session = nil
	sessionCtx = nil
	sessionMu.Unlock()
	var err error
	if sess != nil {
		err = sess.Wait()
	}
	if sctx != nil {
		if hookErr := afterwait.Run(sctx); err == nil {
			err = hookErr
		}
	}
	return err
}

// wrapRunE runs each command's RunE under the shared taskgroup progress view.
// The view stays lazy: commands that schedule no task never take over the tty.
func wrapRunE(cmd *cobra.Command) {
	if cmd.RunE != nil {
		run := cmd.RunE
		cmd.RunE = func(c *cobra.Command, args []string) error {
			sess := taskgroup.FromContext(c.Context())
			if sess == nil {
				return run(c, args)
			}
			return progress.Run(sess, c.Context(), func(ctx context.Context) error {
				c.SetContext(ctx)
				return run(c, args)
			})
		}
	}
	for _, child := range cmd.Commands() {
		wrapRunE(child)
	}
}

type loadOpts struct {
	requireDoc bool
}

func loadApp(args []string, opts loadOpts) (*app.App, error) {
	if len(args) < 1 {
		return nil, fmt.Errorf("missing REPO path (F-Droid simple-binary root): %w", ErrBase)
	}
	var (
		cfg *config.Config
		err error
	)
	if opts.requireDoc {
		cfg, err = config.LoadFromRepoRequired(args[0], cacheFlag, cfgFile)
	} else {
		cfg, err = config.LoadFromRepo(args[0], cacheFlag, cfgFile)
	}
	if err != nil {
		return nil, err
	}
	// PersistentPreRunE may have used a default handler; YAML is authoritative.
	if err := installLogLevel(&cobra.Command{Use: "load"}, cfg.LogLevelOrDefault()); err != nil {
		return nil, err
	}
	return app.New(cfg)
}

func ctxOf(cmd *cobra.Command) context.Context {
	ctx := cmd.Context()
	if ctx == nil {
		return logging.NewRootContext(nil)
	}
	if !logging.ContextHasLogger(ctx) {
		ctx = logging.ContextWithLogger(ctx, slog.Default())
	}
	return ctx
}

// schedule runs fn as a named isolated task and waits for it (error returns to RunE).
// Prefer this for subcommands that should show progress bars. Do not use for pure
// stdout producers (keys generate) — short Unit tasks + TUI teardown can deadlock.
func schedule(ctx context.Context, name string, pool taskgroup.PoolKind, fn func(context.Context, *taskgroup.Status) error) error {
	return taskgroup.GoIsolated(ctx, name, pool, fn)
}
