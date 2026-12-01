package main

import (
	"autoGrocery/internal/flow"
	"context"
	"flag"
	"log/slog"
	"os"
)

// Version and BuildDate are set via ldflags at build time.
var (
	Version   = "dev"
	BuildDate = "unknown"
)

func setupLogger() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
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
		slog.Info("Version: %s\nBuild Date: %s\n", Version, BuildDate)
		os.Exit(0)
	}

	cfg := flow.Config{
		StartTime:      flow.ParseCurrentTimeOverride(startDate),
		Stores:         flow.ParseStoreOverride(stores),
		CredsPath:      flow.CredsFilePath,
		TokenPath:      flow.TokenFilePath,
		CookiesPath:    flow.CookiesPath,
		KnownItems:     "config/known-items.json",
		SheetReadRange: flow.SheetReadRange,
	}

	if _, err := flow.Run(context.Background(), cfg); err != nil {
		slog.Error("run failed", "ERROR", err)
		os.Exit(1)
	}
}
