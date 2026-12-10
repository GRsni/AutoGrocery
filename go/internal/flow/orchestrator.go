package flow

import (
	"autoGrocery/internal"
	"autoGrocery/internal/flow/types"
	"autoGrocery/internal/google/gm"
	"autoGrocery/internal/google/sh"
	"autoGrocery/internal/ocr"
	"autoGrocery/internal/stores/alcampo"
	"autoGrocery/internal/stores/aldi"
	"autoGrocery/internal/stores/butcher"
	"autoGrocery/internal/stores/carrefour"
	"autoGrocery/internal/stores/dia"
	"autoGrocery/internal/stores/mercadona"
	"autoGrocery/internal/token"
	"autoGrocery/pkg/constants"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/sheets/v4"
)

// Re-export types so existing callers (tests, other packages) don't break.
type StoreItem = types.StoreItem
type Listable = types.Listable
type StoreItems = types.StoreItems
type Stores = types.Stores
type Match = types.Match

// Re-export functions for backward compatibility.
var LoadKnownStoreItems = types.LoadKnownStoreItems
var GetTicketInfo = types.GetTicketInfo
var BestMatch = types.BestMatch
var BestMatchFromStrings = types.BestMatchFromStrings

const CredsFilePath = "config/credentials/secrets.json"
const TokenFilePath = "config/credentials/token.json"
const CookiesPath = "config/credentials/cookies-www-dia-es.txt"
const ExcludedFilePath = "config/excluded.json"

// SheetReadRange bounds the monthly sheet window; keep in sync with sh.MaxSheetRows.
const SheetReadRange = "A2:F1000"

// Config holds all parameters needed for the full ticket-fetching pipeline.
type Config struct {
	Stores         []string
	StartTime      time.Time
	CredsPath      string
	TokenPath      string
	CookiesPath    string
	KnownItems     string
	ExcludedPath   string
	SheetReadRange string
}

// Run executes the full ticket-fetching pipeline.
func Run(ctx context.Context, cfg Config) ([]sh.Entry, error) {
	// Load known store items (for OCR stores that need item price lookups)
	items, err := LoadKnownStoreItems(cfg.KnownItems)
	if err != nil {
		slog.Warn("Unable to load known store items", "ERROR", err)
	}

	// Excluded IDs are mandatory: a missing/unreadable file used to silently
	// skip every store and exit 0. Fail loudly instead.
	excluded, err := internal.LoadExcluded(cfg.ExcludedPath)
	if err != nil {
		return nil, fmt.Errorf("could not load excluded ids from %s: %w", cfg.ExcludedPath, err)
	}

	currentYear, currentMonth, currentDay := cfg.StartTime.Date()
	slog.Info(fmt.Sprintf("Current date: %d %s %d", currentYear, constants.FromTimeMonth(currentMonth), currentDay))

	sheetPageName := GetSheetName(currentYear, currentMonth)

	firstOfMonth := time.Date(currentYear, currentMonth, 1, 0, 0, 0, 0, time.Now().Location())

	oAuthConfig, err := token.GetOauthConfig(cfg.CredsPath, sheets.SpreadsheetsScope, gmail.MailGoogleComScope)
	if err != nil {
		return nil, fmt.Errorf("could not load OAuth config from %s: %w", cfg.CredsPath, err)
	}

	gmailManager, err := gm.GetGmailManager(ctx, oAuthConfig, cfg.TokenPath)
	if err != nil {
		return nil, fmt.Errorf("could not create Gmail manager: %w", err)
	}

	sheetsManager, err := sh.GetSheetManager(ctx, oAuthConfig, cfg.TokenPath, cfg.CredsPath, sheetPageName)
	if err != nil {
		return nil, fmt.Errorf("could not create Sheets manager: %w", err)
	}

	slog.Debug("Fetching date column data from " + cfg.SheetReadRange)

	// Never proceed without the existing sheet contents: a failed read used to
	// degrade into "scrape without dedup", and WriteAllTickets would then
	// overwrite the month's history with only the newly scraped tickets.
	ticketsFromSheet, err := sh.GetSheetTicketList(sheetsManager, cfg.SheetReadRange)
	if err != nil {
		return nil, fmt.Errorf("could not load existing tickets from sheet, aborting to avoid overwriting history: %w", err)
	}
	slog.Info(fmt.Sprintf("Fetched %d tickets for %v %v %v", len(ticketsFromSheet), currentYear, constants.FromTimeMonth(currentMonth), currentDay))

	ocrClient, err := ocr.LoadOCRClient()
	if err != nil {
		slog.Info("OCR Client could not be loaded, ocr stores will be skipped", "ERROR", err)
	}

	newTicketsMap := getAllTicketsFromStores(ctx, gmailManager, ocrClient, ticketsFromSheet, firstOfMonth, cfg.Stores, items, excluded)

	newTicketsList := CombineTickets(newTicketsMap)

	if len(newTicketsList) == 0 {
		slog.Info("No new tickets were loaded from stores, exiting early")
		return []sh.Entry{}, nil
	}

	ticketIDs := make([]string, 0, len(newTicketsList))
	for _, t := range newTicketsList {
		ticketIDs = append(ticketIDs, t.Id)
	}
	slog.Info("New tickets collected", "COUNT", len(newTicketsList), "IDS", ticketIDs)

	combinedEntries := MergeAllTickets(ticketsFromSheet, newTicketsList)

	// Propagate upload failures so the process exits non-zero and systemd
	// surfaces the problem instead of reporting a false success.
	if err := uploadNewTickets(combinedEntries, sheetsManager); err != nil {
		return combinedEntries, err
	}

	return combinedEntries, nil
}

// parseCurrentTimeOverride parses the -start flag date string.
// Returns the parsed time or falls back to now().
func ParseCurrentTimeOverride(startDate *string) time.Time {
	var currentTime time.Time

	if *startDate != "01-01-0001" {
		slog.Debug("Start date provided", "DATE", *startDate)
		parsedDateOverride, err := time.Parse("02-01-2006", *startDate)
		if err != nil {
			slog.Info("Unable to parse date override, defaulting to today", "ERROR", err)
			currentTime = time.Now()
		} else {
			slog.Info("Parsed date override", "DATE", parsedDateOverride.String())
			currentTime = parsedDateOverride
		}
	} else {
		currentTime = time.Now()
	}
	return currentTime
}

// parseStoreOverride parses the -stores flag.
// Expands special keywords (OCR, DIGITAL) and validates against known stores.
func ParseStoreOverride(stores *string) []string {
	if *stores == "" {
		return constants.AllStores
	}

	storeList := make([]string, 0)
	parsedStores := strings.SplitSeq(strings.TrimSpace(*stores), ",")
	for store := range parsedStores {
		switch store {
		case "OCR":
			storeList = append(storeList, constants.OCRStores...)
		case "DIGITAL":
			storeList = append(storeList, constants.DigitalStores...)
		}
		if slices.Contains(constants.AllStores, store) {
			storeList = append(storeList, store)
		}
	}
	if len(storeList) > 0 {
		return storeList
	}
	return constants.AllStores
}

// GetSheetName builds the sheet page name from year and month.
// In test mode, returns "testpage".
func GetSheetName(currentYear int, currentMonth time.Month) string {
	var sheetPageName string
	if constants.TestMode {
		sheetPageName = "testpage"
	} else {
		yearStr := fmt.Sprintf("%02d", currentYear%100)
		sheetPageName = fmt.Sprintf("%s %s", string(constants.FromTimeMonth(currentMonth)), yearStr)
	}
	return sheetPageName
}

// uploadNewTickets uploads all entries to Google Sheets.
func uploadNewTickets(newEntryList []sh.Entry, sheetsManager sh.Manager) error {
	if err := sh.WriteAllTickets(sheetsManager, newEntryList); err != nil {
		return fmt.Errorf("failed to upload tickets to sheet: %w", err)
	}
	return nil
}

// CombineTickets flattens a map of tickets by store into a single sorted slice.
func CombineTickets(allTickets map[string][]internal.Ticket) []internal.Ticket {
	ticketList := make([]internal.Ticket, 0)

	fetchedStores := make([]string, 0, len(allTickets))
	for k := range allTickets {
		fetchedStores = append(fetchedStores, k)
	}

	for _, shop := range fetchedStores {
		ticketList = append(ticketList, allTickets[shop]...)
	}

	sort.SliceStable(ticketList, func(i, j int) bool {
		return ticketList[i].Date.Before(ticketList[j].Date)
	})

	return ticketList
}

// MergeAllTickets merges sheet entries with new tickets and computes row numbers.
func MergeAllTickets(sheetEntries []sh.Entry, newTickets []internal.Ticket) []sh.Entry {
	allEntries := make([]sh.Entry, 0)
	allEntries = append(allEntries, sheetEntries...)

	for _, ticket := range newTickets {
		allEntries = append(allEntries, ticket.ToEntry(0))
	}

	sort.SliceStable(allEntries, func(i, j int) bool {
		return allEntries[i].Date.Before(allEntries[j].Date)
	})

	var firstRow = sh.HeaderSize
	for i := range allEntries {
		allEntries[i].FirstRow = firstRow
		allEntries[i].LastRow = allEntries[i].FirstRow + len(allEntries[i].Items)
		firstRow = allEntries[i].LastRow + 1
	}

	return allEntries
}

// getTicketsForStore dispatches to the appropriate store-specific fetcher.
func getTicketsForStore(ctx context.Context, gmManager gm.Manager, ocrClient *http.Client, store string, existingEntries []sh.Entry, excluded internal.Excluded, knownItems Stores) []internal.Ticket {
	var newFoundTickets []internal.Ticket
	switch store {
	case constants.MERCADONA:
		newFoundTickets = getMercadonaTickets(ctx, gmManager, existingEntries, excluded)
	case constants.DIA:
		newFoundTickets = getDiaTickets(ctx, sh.Entries(existingEntries), excluded)
	case constants.CARREFOUR:
		newFoundTickets = getCarrefourTickets(ctx, gmManager, sh.Entries(existingEntries), excluded)
	case constants.ALCAMPO:
		if ocrClient != nil {
			newFoundTickets = getAlcampoTickets(ctx, gmManager, ocrClient, sh.Entries(existingEntries), excluded, knownItems[store])
		}
	case constants.CARNICERIA:
		if ocrClient != nil {
			newFoundTickets = getCarniceriaTickets(ctx, gmManager, ocrClient, sh.Entries(existingEntries), excluded, knownItems[store])
		}
	case constants.ALDI:
		if ocrClient != nil {
			newFoundTickets = getAldiTickets(ctx, gmManager, ocrClient, sh.Entries(existingEntries), excluded, knownItems[store])
		}
	case constants.RODAL_CASH, constants.SUPER_CARMELA:
		if ocrClient != nil {
			newFoundTickets = getOCRTickets(ctx, gmManager, sh.Entries(existingEntries), excluded)
		}

	}
	slog.Info("Found new tickets", "TICKETS", len(newFoundTickets), "STORE", store)
	return newFoundTickets
}

func getMercadonaTickets(ctx context.Context, manager gm.Manager, existingEntries []sh.Entry, excluded internal.Excluded) []internal.Ticket {
	tickets := mercadona.GetTicketList(ctx, manager, sh.Entries(existingEntries), excluded.MercadonaIds)
	return tickets
}

func getDiaTickets(ctx context.Context, existingEntries sh.Entries, excluded internal.Excluded) []internal.Ticket {
	pageRaw, cleanup, err := dia.LoginToDia(ctx, CredsFilePath, CookiesPath)
	if err != nil {
		slog.Warn("Unable to fetch tickets from DIA", "ERROR", err)
		if cleanup != nil {
			cleanup()
		}
		return []internal.Ticket{}
	}
	page := dia.WrapRodPage(pageRaw)
	newDiaTickets := dia.GetTicketList(ctx, page, existingEntries, excluded.DiaIDs)
	cleanup()
	pageRaw.Close()
	return newDiaTickets
}

func getCarrefourTickets(ctx context.Context, manager gm.Manager, existingEntries sh.Entries, excluded internal.Excluded) []internal.Ticket {
	page, cleanup, err := carrefour.LoginToCarrefour(ctx, manager, CredsFilePath)
	if err != nil {
		slog.Warn("Unable to fetch tickets from CARREFOUR", "ERROR", err)
		if cleanup != nil {
			cleanup()
		}
		return []internal.Ticket{}
	}
	newTickets := carrefour.GetTicketList(page, existingEntries, excluded.CarrefourIds)
	cleanup()
	page.Close()
	return newTickets
}

func getAlcampoTickets(ctx context.Context, manager gm.Manager, ocrClient *http.Client, existingEntries sh.Entries, excluded internal.Excluded, knownItems StoreItems) []internal.Ticket {
	tickets := alcampo.GetTicketList(ctx, manager, ocrClient, existingEntries, excluded.AlcampoIds, knownItems)
	return tickets
}

func getCarniceriaTickets(ctx context.Context, manager gm.Manager, ocrClient *http.Client, existingEntries sh.Entries, excluded internal.Excluded, knownItems StoreItems) []internal.Ticket {
	tickets := butcher.GetTicketList(ctx, manager, ocrClient, existingEntries, excluded.CarniceriaIds, knownItems)
	return tickets
}

func getAldiTickets(ctx context.Context, manager gm.Manager, ocrClient *http.Client, existingEntries sh.Entries, excluded internal.Excluded, knownItems StoreItems) []internal.Ticket {
	tickets := aldi.GetTicketList(ctx, manager, ocrClient, existingEntries, excluded.CarniceriaIds, knownItems)
	return tickets
}

func getOCRTickets(ctx context.Context, manager gm.Manager, existingEntries sh.Entries, excluded internal.Excluded) []internal.Ticket {
	// placeholder until new stores are implemented
	return nil
}

// getAllTicketsFromStores fetches tickets from all stores concurrently.
func getAllTicketsFromStores(
	ctx context.Context,
	gmManager gm.Manager,
	ocrClient *http.Client,
	sheetEntries []sh.Entry,
	firstOfMonth time.Time,
	storesToFetch []string,
	knownItems Stores,
	excluded internal.Excluded) map[string][]internal.Ticket {
	allTickets := make(map[string][]internal.Ticket)

	results := make(chan map[string][]internal.Ticket, len(storesToFetch))
	var wg sync.WaitGroup

	for _, store := range storesToFetch {
		wg.Add(1)
		go func(store string) {
			defer wg.Done()
			// A panic in one store's scraper must not take down the whole run.
			defer func() {
				if r := recover(); r != nil {
					slog.Error("Store scraper panicked, continuing without its tickets", "STORE", store, "PANIC", r)
					results <- map[string][]internal.Ticket{store: {}}
				}
			}()
			select {
			case <-ctx.Done():
				results <- map[string][]internal.Ticket{store: {}}
				return
			default:
			}
			existingEntries := sh.GetAllEntriesForStore(sheetEntries, store, firstOfMonth)
			newFoundTickets := getTicketsForStore(ctx, gmManager, ocrClient, store, existingEntries, excluded, knownItems)
			results <- map[string][]internal.Ticket{store: newFoundTickets}
		}(store)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	for res := range results {
		maps.Copy(allTickets, res)
	}

	return allTickets
}
