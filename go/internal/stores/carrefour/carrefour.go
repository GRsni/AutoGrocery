package carrefour

import (
	"autoGrocery/internal"
	"autoGrocery/internal/google/gm"
	"autoGrocery/internal/google/sh"
	"autoGrocery/pkg/constants"
	"autoGrocery/pkg/scraper"
	"autoGrocery/utils"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"context"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/devices"
	"github.com/go-rod/rod/lib/input"
	"github.com/go-rod/rod/lib/launcher"
	"google.golang.org/api/gmail/v1"
)

// Selector constants for Carrefour web scraping.
// These map to the DOM structure of carrefour.es and should be updated if the site changes.
const (
	SelectorAccountMenu       = ".account-menu"
	SelectorAccountModalLogin = ".account-modal__login"
	SelectorGigyaIframe       = "iframe[src*='/access']"
	SelectorGigyaLoginID      = "#gigya-loginID-133272631659353340"
	SelectorGigyaPassword     = "#gigya-password-66067780736329300"
	SelectorGigyaSubmit       = `input.submit-ok[type="submit"]`
	SelectorAccountMenuLogged = `div.account-menu--logged`
	SelectorAreaPrivadaLink   = `a[href*="area-privada/dashboard"]`
	SelectorTicketElem        = `div.ticket-elem`
	SelectorTicketDateField   = `p.date-field`
	SelectorTicketPriceField  = `div.price-field p`
	SelectorShowMoreLink      = "a"
	TextShowAllTickets        = "Ver todas"
	TextShowAllTicketItems    = "Mostrar todos"
	SelectorTableFooter       = "table.table-white tfoot tr"
	SelectorDiscountLabel     = "td"
	TextDiscountApplied       = "DESCUENTOS APLICADOS"
	SelectorTicketCloseSpan   = "span.link-crumbs"
	TextMisCompras            = "Mis compras"
	SelectorTableRow          = "table.table-white tbody tr"
	SelectorTableRowNotLast   = `:not(:last-child)`
	SelectorRowFirstCell      = `td:first-child`
	SelectorRowUnitsSpan      = `td.text-gray span`
	SelectorRowPriceStrong    = `td.price strong`
	Gmail2FALabelId           = "Label_9053428003199955812"
)

// CarrefourPage extends scraper.ScraperPage with Carrefour-specific methods.
// *rod.Page satisfies this interface automatically via Go's structural typing.
type CarrefourPage interface {
	scraper.ScraperPage
	HasR(selector string, text string) (bool, *rod.Element, error)
	ElementR(selector string, text string) (*rod.Element, error)
	MustElements(selector string) rod.Elements
}

// CarrefourElement extends scraper.ScraperElement with Carrefour-specific methods.
// *rod.Element satisfies this interface automatically via Go's structural typing.
type CarrefourElement interface {
	scraper.ScraperElement
	MustText() (string, error)
}

type Credentials struct {
	Carrefour struct {
		Username string `json:"username"`
		Password string `json:"password"`
	} `json:"carrefour"`
}

// LoadCredentials reads Carrefour credentials from a JSON file.
func LoadCredentials(filePath string) (*Credentials, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open credentials file: %w", err)
	}
	defer file.Close()

	var creds Credentials
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&creds); err != nil {
		return nil, fmt.Errorf("failed to decode credentials: %w", err)
	}

	return &creds, nil
}

func LoginToCarrefour(ctx context.Context, manager gm.Manager, credsPath string) (*rod.Page, func(), error) {
	// Launch browser (headless by default)
	// Use system chromium if available, otherwise let Rod download its own
	browserPath := os.Getenv("CHROME_PATH")
	if browserPath == "" {
		if found, _ := launcher.LookPath(); found != "" {
			browserPath = found
		}
	}

	l := launcher.New().
		Headless(constants.HeadlessMode)

	if browserPath != "" {
		l = l.Bin(browserPath)
	}

	l = l.Set("disable-blink-features", "AutomationControlled")
	u := l.MustLaunch()

	// Rod sets navigator.languages to [d.AcceptLanguage] for pages.
	d := devices.LaptopWithMDPIScreen.Landscape() // the default device
	d.AcceptLanguage = "es-ES"                    // set to your locale

	browser := rod.New().ControlURL(u).MustConnect().DefaultDevice(d)
	cleanup := func() {
		browser.MustClose()
		l.Cleanup()
		l.Kill()
	}

	creds, credsLoadError := LoadCredentials(credsPath)
	if credsLoadError != nil {
		slog.Error("Error while loading credentials for carrefour", "ERROR", credsLoadError)
		return nil, cleanup, credsLoadError
	}

	page := browser.MustPage("https://www.carrefour.es/").MustWaitStable()

	slog.Info("✓ Navigated to Carrefour homepage", "STORE", constants.CARREFOUR)

	found, el, err := page.Has(SelectorAccountMenu)
	if err != nil {
		slog.Warn("Cannot find element Account menu button, skipping")
		return nil, cleanup, err
	}
	if found {
		el.MustClick()
		page.MustWaitStable().MustScreenshot("images/debug/carrefour/menu.png")
		slog.Debug("✓ Account menu clicked", "STORE", constants.CARREFOUR)
	} else {
		slog.Debug("Account menu not found", "STORE", constants.CARREFOUR)
	}

	found, el, err = page.Has(SelectorAccountModalLogin)
	if err != nil {
		slog.Info("Cannot find element Account menu button, skipping")
		return nil, cleanup, err
	}
	if found {
		el.MustClick()
		page.MustWaitStable()
		//page.MustScreenshot("images/debug/carrefour/login.png")
		slog.Debug("✓ Login menu clicked", "STORE", constants.CARREFOUR)
	} else {
		slog.Debug("Login button not found", "STORE", constants.CARREFOUR)
	}
	utils.HumanDelay()

	slog.Info("✓ Login page open", "STORE", constants.CARREFOUR)

	page.Timeout(7 * time.Second)

	page.Mouse.MustMoveTo(1000, 600)
	page.Mouse.MustClick("left")

	slog.Info("✓ Cookies modal dismissed", "STORE", constants.CARREFOUR)

	// Safely find the Gigya iframe — if absent, site layout may have changed
	frameEl, err := page.Element(SelectorGigyaIframe)
	if err != nil {
		slog.Error("Gigya iframe not found — Carrefour site layout may have changed", "ERROR", err)
		return nil, cleanup, fmt.Errorf("cannot find Gigya login iframe: %w", err)
	}
	frame := frameEl.MustFrame()
	frame.MustWaitLoad()

	frame.MustElement(SelectorGigyaLoginID).MustInput(creds.Carrefour.Username)
	frame.MustElement(SelectorGigyaPassword).MustInput(creds.Carrefour.Password)
	utils.HumanDelay()
	frame.MustElement(SelectorGigyaSubmit).MustClick()
	frame.MustWaitLoad().MustWaitIdle()
	utils.HumanDelay()
	slog.Debug("Entered user details, waiting for 2FA email", "STORE", constants.CARREFOUR)

	if err := handle2FA(ctx, manager, page); err != nil {
		slog.Error("2FA handling failed, aborting login", "ERROR", err, "STORE", constants.CARREFOUR)
		return nil, cleanup, err
	}
	utils.HumanDelay()
	slog.Debug("Entered 2FA code, logging in", "STORE", constants.CARREFOUR)

	hasAccountMenuBtn, accountMenu, err := page.Has(SelectorAccountMenuLogged)
	if err != nil {
		return nil, cleanup, fmt.Errorf("unable to find account menu button: %v", err)
	}
	if hasAccountMenuBtn {
		accountMenu.MustClick()
	} else {
		slog.Debug("Manually pressed account button", "STORE", constants.CARREFOUR)
		page.Mouse.MustMoveTo(1106, 35)
		page.Mouse.MustClick("left")
	}
	page.MustWaitStable().MustWaitIdle()
	utils.HumanDelay()
	page.MustElement(SelectorAreaPrivadaLink).MustClick()
	page.MustWaitStable().MustWaitIdle()
	slog.Debug("Accessed account page", "STORE", constants.CARREFOUR)
	// Optionally click on cookies
	page.Mouse.MustMoveTo(700, 410)
	page.Mouse.MustClick("left")
	page.MustElementR(SelectorShowMoreLink, TextShowAllTickets).MustClick()
	page.MustWaitStable().MustWaitIdle()
	slog.Info("Logged into Carrefour, loading tickets now", "STORE", constants.CARREFOUR)

	return page, cleanup, nil
}

func handle2FA(ctx context.Context, manager gm.Manager, page *rod.Page) error {
	tfaVisible, err2FAElement := TFAModalVisible(page)
	if err2FAElement != nil {
		return fmt.Errorf("error while trying to find 2FA element: %w", err2FAElement)
	}
	if !tfaVisible {
		slog.Info("2FA modal not visible, skipping 2FA handling", "STORE", constants.CARREFOUR)
		return nil
	}

	code, err2FA := get2FACode(ctx, manager)
	if err2FA != nil {
		return fmt.Errorf("error while fetching 2FA code: %w", err2FA)
	}
	slog.Debug("Received 2FA message, inputing code", "STORE", constants.CARREFOUR)

	page.Mouse.MustMoveTo(850, 450).MustClick("left")
	keys := make([]input.Key, 0, len(code))
	for _, r := range code {
		keys = append(keys, input.Key(r))
	}
	page.Keyboard.MustType(keys...)
	page.Timeout(3 * time.Second).MustWaitIdle()
	time.Sleep(2 * time.Second)
	page.Mouse.MustMoveTo(900, 730).MustClick("left")
	time.Sleep(2 * time.Second)
	page.MustWaitLoad().MustWaitStable()
	return nil
}

func TFAModalVisible(page *rod.Page) (bool, error) {
	time.Sleep(3 * time.Second)
	frames, err := page.Elements("iframe")
	if err != nil {
		return false, fmt.Errorf("error while looking for iframes: %w", err)
	}
	for _, f := range frames {
		src, err := f.Attribute("src")
		if err != nil || src == nil || !strings.Contains(*src, "/access") {
			continue
		}

		visible, err := f.Visible()
		if err != nil || !visible {
			return false, err
		}

		framePage := f.MustFrame()

		exists, el, err := framePage.Has(`#code1, #gigya-tfa-form`)
		if err != nil {
			return false, err
		}
		if !exists {
			return false, nil
		}

		return el.Visible()
	}
	return false, nil
}

func get2FACode(ctx context.Context, manager gm.Manager) (string, error) {
	for {
		messages := gm.GetMessagesFromLabel(ctx, manager, Gmail2FALabelId)
		if len(messages) > 0 {
			// Messages.list ordering is not guaranteed — pick the newest message
			// instead of blindly trusting the first one.
			var latest *gmail.Message
			for _, m := range messages {
				if m != nil && (latest == nil || m.InternalDate > latest.InternalDate) {
					latest = m
				}
			}
			if latest == nil {
				return "", fmt.Errorf("2FA label returned only nil messages")
			}
			subject := gm.GetMessageSubject(*latest)
			if subject == "" {
				return "", fmt.Errorf("2FA message has no subject")
			}
			subjectParts := strings.Split(subject, " ")
			code := subjectParts[len(subjectParts)-1]

			gm.DeleteMessage(ctx, manager, latest.Id)

			return code, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(1 * time.Second):
		}
	}
}

func GetTicketList(page CarrefourPage, existingEntries sh.Entries, excludedIds []string) []internal.Ticket {

	var totalRows, errGetRowsNumber = getNumberOfTickets(page)
	if errGetRowsNumber != nil {
		slog.Error("Unable to get list of tickets", "ERROR", errGetRowsNumber, "STORE", constants.CARREFOUR)
	}
	tickets := make([]internal.Ticket, 0, totalRows)

	for i := 0; i < totalRows; i++ {
		pageRows, errTicketList := page.Elements(SelectorTicketElem)
		if errTicketList != nil {
			slog.Debug("Error finding ticket list items", "ERROR", errTicketList, "STORE", constants.CARREFOUR)
			return []internal.Ticket{}
		}
		if i >= len(pageRows) {
			slog.Warn("Ticket list is shorter than expected, stopping", "INDEX", i, "ROWS", len(pageRows), "STORE", constants.CARREFOUR)
			break
		}
		row := pageRows[i]

		dateStr := strings.TrimSpace(row.MustElement(SelectorTicketDateField).MustText())
		ticketDate, errParseDate := time.Parse(constants.TicketDateFormat, dateStr)
		if errParseDate != nil {
			slog.Warn("Unable to get ticket date", "ERROR", errParseDate, "STORE", constants.CARREFOUR)
			continue
		}

		ticketTotal := utils.ParsePrice(row.MustElement(SelectorTicketPriceField).MustText())
		ticketId := utils.GenerateFakeTicketId(ticketDate, ticketTotal)
		if slices.Contains(excludedIds, ticketId) {
			slog.Info("Found excluded ticket, discarding", "ID", ticketId, "STORE", constants.CARREFOUR)
			continue
		}

		storedEntryIndex := existingEntries.ContainsId(ticketId)
		if storedEntryIndex != -1 {
			slog.Info("Ticket is already stored in datastore, skipping", "ID", ticketId, "STORE", constants.CARREFOUR)
			continue
		}

		ticketDateComparison := 1 // default: assume existing entries are newer (stop processing)
		if len(existingEntries) > 0 {
			ticketDateComparison = existingEntries[len(existingEntries)-1].Date.Compare(ticketDate)
		}
		if ticketDateComparison > 0 {
			slog.Debug("Last ticket is older than ticket found, exiting", "STORE", constants.CARREFOUR)
			break
		}

		row.MustClick().MustWaitLoad()
		page.MustWaitIdle().MustWaitIdle()
		time.Sleep(5 * time.Second)

		ticket := getTicketDetails(page, ticketDate, ticketTotal)
		if ticket != nil {
			tickets = append(tickets, *ticket)
		}

	}

	return tickets
}

func getNumberOfTickets(page CarrefourPage) (int, error) {
	pageRows, errTicketList := page.Elements(SelectorTicketElem)
	if errTicketList != nil {
		slog.Debug("Error finding ticket list items", "ERROR", errTicketList, "STORE", constants.CARREFOUR)
		return 0, errTicketList
	}

	return len(pageRows), nil
}

func getTicketDetails(page CarrefourPage, date time.Time, total float64) *internal.Ticket {
	hasShowMore, showMoreBtn, errShowAll := page.HasR(SelectorShowMoreLink, TextShowAllTicketItems)
	if errShowAll != nil {
		slog.Error("Error while finding show more button", "ERROR", errShowAll, "STORE", constants.CARREFOUR)
		return nil
	}
	if hasShowMore {
		showMoreBtn.Hover()
		utils.HumanDelay()
		showMoreBtn.MustClick()
	}
	utils.HumanDelay()

	items := getItemList(page, hasShowMore)

	totalTicketDiscount := getTotalTicketDiscount(page)
	if math.Abs(totalTicketDiscount) > 0 && len(items) > 0 {
		slog.Info("Found general discount applied to ticket, will be split between items", "DISCOUNT", totalTicketDiscount, "STORE", constants.CARREFOUR)
		totalDiscountShare := totalTicketDiscount / float64(len(items))
		for i := range items {
			if items[i].Amount != 0 {
				items[i].Price = items[i].Price + totalDiscountShare/items[i].Amount
			}
		}
	}

	for i := range items {
		items[i].Total = items[i].Price * items[i].Amount
	}

	if !items.IsTotalValidWithPrecision(total, 0.02) {
		slog.Warn("Ticket price does not match up, discarding", "STORE", constants.CARREFOUR)
		closeTicketPage(page)
		return nil
	}
	closeTicketPage(page)
	return &internal.Ticket{Id: utils.GenerateFakeTicketId(date, total), Total: total, Items: items, Date: date, Store: constants.CARREFOUR}
}

func getTotalTicketDiscount(page CarrefourPage) float64 {
	var numRe = regexp.MustCompile(`^-?\d+(?:[.,]\d+)?`)
	hasDiscount, discountRow, errHasDiscount := page.Has(SelectorTableFooter)
	hasDiscount2, _, errHasDiscount2 := page.HasR(SelectorDiscountLabel, TextDiscountApplied)
	if errHasDiscount != nil || errHasDiscount2 != nil {
		slog.Error("Error while getting table footer", "ERROR", errHasDiscount, "STORE", constants.CARREFOUR)
	}
	if hasDiscount && hasDiscount2 {
		totalDiscountStr := discountRow.MustElement("td.price").MustText()
		if len(totalDiscountStr) > 0 {
			slog.Debug(totalDiscountStr)
			ticketDiscount := utils.ParsePrice(numRe.FindString(totalDiscountStr))
			return ticketDiscount
		}
	}
	return 0.0
}

func closeTicketPage(page CarrefourPage) {
	ticketClose, err := page.ElementR(SelectorTicketCloseSpan, TextMisCompras)
	if err != nil {
		slog.Debug("Cannot find ticket button, skipping", "STORE", constants.CARREFOUR)
		return
	}
	ticketClose.MustClick()
	page.MustWaitLoad().MustWaitStable()
	time.Sleep(5 * time.Second)
}

func getItemList(page CarrefourPage, hasShowMore bool) internal.Items {
	items := make([]internal.Item, 0, 1)
	rowsSelector := SelectorTableRow
	if hasShowMore {
		rowsSelector += SelectorTableRowNotLast
	}
	rows := page.MustElements(rowsSelector)

	for _, row := range rows {
		name := row.MustElement(SelectorRowFirstCell).MustText()
		units := utils.ParseQtyWithPrecision(row.MustElement(SelectorRowUnitsSpan).MustText(), 3)
		if units == 0 {
			slog.Warn("Item with zero units, skipping", "ITEM", name, "STORE", constants.CARREFOUR)
			continue
		}
		total := utils.ParsePrice(row.MustElement(SelectorRowPriceStrong).MustText())
		pricePerUnit := total / units

		items = append(items, internal.Item{Name: name, Amount: units, Price: pricePerUnit})
	}
	return items
}
