package main

import (
	"autoGrocery/internal/flow"
	"context"
	"flag"
	"log/slog"
	"os"
)

// Version, Commit and BuildDate are set via ldflags at build time.
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildDate = "unknown"
)

// setupLogger configures the default slog handler. The level defaults to Info;
// set LOG_LEVEL=debug for troubleshooting (debug output contains ticket details).
func setupLogger() {
	level := slog.LevelDebug
	if envLevel, ok := os.LookupEnv("LOG_LEVEL"); ok {
		var parsed slog.Level
		if err := parsed.UnmarshalText([]byte(envLevel)); err != nil {
			slog.Warn("Invalid LOG_LEVEL, defaulting to info", "LOG_LEVEL", envLevel)
		} else {
			level = parsed
		}
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: level,
	}))
	slog.SetDefault(logger)
}

// ------------------------------------------------------------------
// main — thin entry point.  All business logic lives in flow.Run().
// ------------------------------------------------------------------
func main() {
	setupLogger()

	startDate := flag.String("start", "01-01-0001",
		"Override the default start date (1st of current month). Format: DD-MM-YYYY")
	showVersion := flag.Bool("version", false, "Show version and build date")
	stores := flag.String("stores", "",
		"Comma-separated list of stores to fetch (e.g. DIA,MERCADONA). Use OCR or DIGITAL as shortcuts.")
	flag.Parse()

	if *showVersion {
		slog.Info("version info", "VERSION", Version, "COMMIT", Commit, "BUILD_DATE", BuildDate)
		os.Exit(0)
	}

	cfg := flow.Config{
		StartTime:      flow.ParseCurrentTimeOverride(startDate),
		Stores:         flow.ParseStoreOverride(stores),
		CredsPath:      flow.CredsFilePath,
		TokenPath:      flow.TokenFilePath,
		CookiesPath:    flow.CookiesPath,
		KnownItems:     "config/known-items.json",
		ExcludedPath:   flow.ExcludedFilePath,
		SheetReadRange: flow.SheetReadRange,
	}

	if _, err := flow.Run(context.Background(), cfg); err != nil {
		slog.Error("run failed", "ERROR", err)
		os.Exit(1)
	}
}
