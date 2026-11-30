package main

import (
	"autoGrocery/internal"
	"autoGrocery/internal/flow"
	"autoGrocery/internal/google/gm"
	"autoGrocery/internal/google/sh"
	"autoGrocery/internal/stores/alcampo"
	"autoGrocery/internal/stores/butcher"
	"autoGrocery/internal/stores/carrefour"
	"autoGrocery/internal/stores/dia"
	"autoGrocery/internal/stores/mercadona"
	"autoGrocery/internal/token"
	"autoGrocery/pkg/constants"
	"context"
	"flag"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/sheets/v4"
)

// Version and BuildDate are set via ldflags at build time
var (
	Version   = "dev"
	BuildDate = "unknown"
)

const CredsFilePath = "config/credentials/secrets.json"
const TokenFilePath = "config/credentials/token.json"
const CookiesPath = "config/credentials/cookies-www-dia-es.txt"
const SheetReadRange = "A2:F300"
const knownItemsPath = "config/known-items.json"

func setupLogger() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))
	slog.SetDefault(logger)
}

func main() {
	setupLogger()

	startDate := flag.String("start", "01-01-0001", "Override the default start date of 1st day of current month. Format is DD-MM-YYYY")
	showVersion := flag.Bool("version", false, "Show version and build date")
	stores := flag.String("stores", "", "Override the default list of stores to fetch. Send a command separeted list (DIA,MERCADONA,...)")
	flag.Parse()

	if *showVersion {
		slog.Info("Version: %s\nBuild Date: %s\n", Version, BuildDate)
		os.Exit(0)
	}

	currentTime := parseCurrentTimeOverride(startDate)

	storesToFetch := parseStoreOverride(stores)

	items, err := flow.LoadKnownStoreItems(knownItemsPath)
	if err != nil {
		slog.Warn("Unable to load known store items", "ERROR", err)
	}

	currentYear, currentMonth, currentDay := currentTime.Date()
	slog.Info(fmt.Sprintf("Current date: %d %s %d", currentYear, constants.FromTimeMonth(currentMonth), currentDay))

	sheetPageName := getSheetName(currentYear, currentMonth)

	firstOfMonth := time.Date(currentYear, currentMonth, 1, 0, 0, 0, 0, time.Now().Location())

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	oAuthConfig := token.GetOauthConfig(CredsFilePath, sheets.SpreadsheetsScope, gmail.MailGoogleComScope)

	gmailManager := gm.GetGmailManager(ctx, oAuthConfig, TokenFilePath)

	sheetsManager := sh.GetSheetManager(ctx, oAuthConfig, TokenFilePath, CredsFilePath, sheetPageName)

	slog.Debug("Fetching date column data from " + SheetReadRange)

	ticketsFromSheet, err := sh.GetSheetTicketList(sheetsManager, SheetReadRange)
	if err != nil {
		slog.Warn("Could not load tickets from sheet (will scrape without dedup)", "ERROR", err)
		ticketsFromSheet = []sh.Entry{}
	} else {
		slog.Info(fmt.Sprintf("Fetched %d tickets for %v %v %v", len(ticketsFromSheet), currentYear, constants.FromTimeMonth(currentMonth), currentDay))
	}

	newTicketsMap := getAllTicketsFromStores(ctx, gmailManager, ticketsFromSheet, firstOfMonth, storesToFetch, items)

	newTicketsList := CombineTickets(newTicketsMap)

	if len(newTicketsList) == 0 {
		slog.Info("No new tickets were loaded from stores, exiting early")
		return
	}

	slog.Info("New tickets collected", "TICKETS", newTicketsList)

	combinedEntries := MergeAllTickets(ticketsFromSheet, newTicketsList)

	uploadNewTickets(combinedEntries, sheetsManager)

}

func parseCurrentTimeOverride(startDate *string) time.Time {
	var currentTime time.Time

	if *startDate != "01-01-0001" {
		slog.Debug("Start date provided", "DATE", *startDate)
		parsedDateOverride, err := time.Parse("02-01-2006", *startDate)
		slog.Info(parsedDateOverride.String())
		if err != nil {
			slog.Info("Unable to parse date override, defaulting to today")
			currentTime = time.Now()
		} else {
			currentTime = parsedDateOverride
		}
	} else {
		currentTime = time.Now()
	}
	return currentTime
}

func parseStoreOverride(stores *string) []string {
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

func getSheetName(currentYear int, currentMonth time.Month) string {
	var sheetPageName string
	if constants.TestMode {
		sheetPageName = "testpage"
	} else {
		yearStr := fmt.Sprintf("%02d", currentYear%100)
		sheetPageName = fmt.Sprintf("%s %s", string(constants.FromTimeMonth(currentMonth)), yearStr)
	}
	return sheetPageName
}

func uploadNewTickets(newEntryList []sh.Entry, sheetsManager sh.Manager) {
	if err := sh.WriteAllTickets(sheetsManager, newEntryList); err != nil {
		slog.Warn("Failed to upload tickets to sheet (tickets were scraped successfully)", "ERROR", err)
	}
}

func getAllTicketsFromStores(ctx context.Context, gmManager gm.Manager, sheetEntries []sh.Entry, firstOfMonth time.Time, storesToFetch []string, knownItems flow.Stores) map[string][]internal.Ticket {
	allTickets := make(map[string][]internal.Ticket)

	excluded, errLoadExcluded := internal.LoadExcluded("config/excluded.json")
	if errLoadExcluded != nil {
		slog.Warn("Unable to load excluded Ids", "ERROR", errLoadExcluded)
		return allTickets
	}

	results := make(chan map[string][]internal.Ticket, len(storesToFetch))
	var wg sync.WaitGroup

	for _, store := range storesToFetch {
		wg.Add(1)
		go func(store string) {
			defer wg.Done()
			select {
			case <-ctx.Done():
				results <- map[string][]internal.Ticket{store: {}}
				return
			default:
			}
			lastEntryFromSheets := sh.GetAllStoreEntries(sheetEntries, store)
			existingEntries := getexistingEntries(lastEntryFromSheets, store, firstOfMonth)

			newFoundTickets := getTicketsForStore(ctx, gmManager, store, existingEntries, excluded, knownItems)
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

func getexistingEntries(allEntries []sh.Entry, store string, firstOfMonth time.Time) []sh.Entry {
	if len(allEntries) == 0 {
		slog.Info("No last ticket found for store, using first of month date", "STORE", store, "DATE", firstOfMonth)
		fakeEntry := sh.Entry{Id: "FAKE", Date: firstOfMonth, Total: 0}
		return []sh.Entry{fakeEntry}
	}

	slog.Info("Last ticket found for store, using all entries", "STORE", store)
	return allEntries
}

func getTicketsForStore(ctx context.Context, gmManager gm.Manager, store string, existingEntries []sh.Entry, excluded internal.Excluded, knownItems flow.Stores) []internal.Ticket {
	var newFoundTickets []internal.Ticket
	switch store {
	case constants.MERCADONA:
		newFoundTickets = getMercadonaTickets(ctx, gmManager, existingEntries, excluded)
	case constants.DIA:
		newFoundTickets = getDiaTickets(ctx, existingEntries, excluded)
	case constants.CARREFOUR:
		newFoundTickets = getCarrefourTickets(ctx, gmManager, existingEntries, excluded)
	case constants.ALCAMPO:
		newFoundTickets = getAlcampoTickets(ctx, gmManager, existingEntries, excluded, knownItems[store])
	case constants.CARNICERIA:
		newFoundTickets = getCarniceriaTickets(ctx, gmManager, existingEntries, excluded, knownItems[store])
	case constants.RODAL_CASH, constants.SUPER_CARMELA:
		newFoundTickets = getOCRTickets(ctx, gmManager, existingEntries, excluded)
	}
	slog.Info("Found new tickets", "TICKETS", len(newFoundTickets), "STORE", store)
	return newFoundTickets
}

func getMercadonaTickets(ctx context.Context, manager gm.Manager, existingEntries []sh.Entry, excluded internal.Excluded) []internal.Ticket {
	tickets := mercadona.GetTicketList(ctx, manager, existingEntries, excluded.MercadonaIds)
	return tickets
}

func getDiaTickets(ctx context.Context, existingEntries sh.Entries, excluded internal.Excluded) []internal.Ticket {
	page, cleanup, err := dia.LoginToDia(ctx, CredsFilePath, CookiesPath)
	if err != nil {
		slog.Warn("Unable to fetch tickets from DIA", "ERROR", err)
		if cleanup != nil {
			cleanup()
		}
		return []internal.Ticket{}
	}
	newDiaTickets := dia.GetTicketList(ctx, page, existingEntries, excluded.DiaIDs)
	cleanup()
	page.Close()
	return newDiaTickets
}

func getCarrefourTickets(ctx context.Context, manager gm.Manager, existingEntries sh.Entries, excluded internal.Excluded) []internal.Ticket {
	page, cleanup, err := carrefour.LoginToCarrefour(ctx, manager, CredsFilePath)
	if err != nil {
		cleanup()
		return []internal.Ticket{}
	}
	newTickets := carrefour.GetTicketList(page, existingEntries, excluded.CarrefourIds)
	cleanup()
	page.Close()
	return newTickets
}

func getAlcampoTickets(ctx context.Context, manager gm.Manager, existingEntries sh.Entries, excluded internal.Excluded, knownItems flow.StoreItems) []internal.Ticket {
	tickets := alcampo.GetTicketList(ctx, manager, existingEntries, excluded.AlcampoIds, knownItems)
	return tickets
}

func getCarniceriaTickets(ctx context.Context, manager gm.Manager, existingEntries sh.Entries, excluded internal.Excluded, knownItems flow.StoreItems) []internal.Ticket {
	tickets := butcher.GetTicketList(ctx, manager, existingEntries, excluded.AlcampoIds, knownItems)
	return tickets
}

func getRodalTickets(ctx context.Context, manager gm.Manager, existingEntries sh.Entries, excluded internal.Excluded) []internal.Ticket {

	return nil
}

func getCarmelaTickets(ctx context.Context, manager gm.Manager, existingEntries sh.Entries, excluded internal.Excluded) []internal.Ticket {

	return nil
}

func getOCRTickets(ctx context.Context, manager gm.Manager, existingEntries sh.Entries, excluded internal.Excluded) []internal.Ticket {

	return nil
}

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
