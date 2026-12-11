package aldi

import (
	"autoGrocery/internal/flow/types"
	"autoGrocery/internal/ocr"
	"autoGrocery/pkg/constants"
	"testing"
	"time"
)

// Aldi tickets are read from OCR. Lines are normalized (uppercase) and item
// lines carry an IVA-type suffix (a trailing "3" after the price parts),
// which parseItemName trims before reading the total.
//
// Ticket layout used by the fixtures below (TicketHeaderRows = 5):
//
//	index 0-4: header lines (skipped by the parser)
//	index 5:   "LECHE ENTERA 1 15 3"      → plain item line, total 1.15
//	index 6:   "2 X 0 99"                 → amount line: qty 2, unit price 0.99
//	index 7:   "YOGURES NATURALES 1 98 3" → name/total line of the amount line
//	index 8:   "PAN BOLLERIA 0 35 3"      → plain item line, total 0.35
//	index 9:   "PAGAR TOTAL 3 48"         → end marker, ticket total 3.48
//
// Sum of items: 1.15 + 2*0.99 + 0.35 = 3.48

const (
	lecheTotal  = 1.15
	yogurQty    = 2.0
	yogurPrice  = 0.99
	yogurTotal  = 1.98
	panTotal    = 0.35
	ticketTotal = 3.48
)

var testKnownItems = types.StoreItems{
	"LECHE ENTERA":      {Price: lecheTotal},
	"YOGURES NATURALES": {Price: yogurPrice},
	"PAN BOLLERIA":      {Price: panTotal},
}

// headerLines returns the 5 lines skipped before item parsing starts.
func headerLines() []ocr.OCRLine {
	return []ocr.OCRLine{
		{Text: "ALDI"},
		{Text: "ALDI SUPERMERCADOS SL"},
		{Text: "AV DE LA ALDEA 12"},
		{Text: "TIENDA 0451"},
		{Text: "TICKET 000123"},
	}
}

// fullTicketLines returns a complete, valid OCR ticket (5 header rows +
// 2 plain items + 1 amount-line item + end marker).
func fullTicketLines() []ocr.OCRLine {
	return append(headerLines(),
		ocr.OCRLine{Text: "LECHE ENTERA 1 15 3"},
		ocr.OCRLine{Text: "2 X 0 99"},
		ocr.OCRLine{Text: "YOGURES NATURALES 1 98 3"},
		ocr.OCRLine{Text: "PAN BOLLERIA 0 35 3"},
		ocr.OCRLine{Text: "PAGAR TOTAL 3 48"},
	)
}

// ---------------------------------------------------------------------------
// Tests for isValidRawTicket
// ---------------------------------------------------------------------------

func TestIsValidRawTicket_ValidAldi(t *testing.T) {
	response := &ocr.OCRResponse{
		Lines: []ocr.OCRLine{
			{Text: "ALDI"},
		},
	}
	if !isValidRawTicket(response) {
		t.Error("isValidRawTicket() should return true for a valid ALDI ticket")
	}
}

func TestIsValidRawTicket_NilResponse(t *testing.T) {
	if isValidRawTicket(nil) {
		t.Error("isValidRawTicket(nil) should return false")
	}
}

func TestIsValidRawTicket_EmptyLines(t *testing.T) {
	response := &ocr.OCRResponse{
		Lines: []ocr.OCRLine{},
	}
	if isValidRawTicket(response) {
		t.Error("isValidRawTicket() with empty lines should return false")
	}
}

func TestIsValidRawTicket_WrongStore(t *testing.T) {
	response := &ocr.OCRResponse{
		Lines: []ocr.OCRLine{
			{Text: "MERCADONA"},
		},
	}
	if isValidRawTicket(response) {
		t.Error("isValidRawTicket() should return false for a different store's ticket")
	}
}

// ---------------------------------------------------------------------------
// Tests for parseAmountLine
// Format: "<qty> X <priceInt> <priceDec>", e.g. "2 X 0 99" → qty 2, price 0.99
// ---------------------------------------------------------------------------

func TestParseAmountLine_Valid(t *testing.T) {
	isAmount, qty, price := parseAmountLine([]string{"2", "X", "0", "99"})
	if !isAmount {
		t.Error("parseAmountLine() should recognize '2 X 0 99' as an amount line")
	}
	if qty != 2.0 {
		t.Errorf("parseAmountLine() qty = %.2f, want 2.00", qty)
	}
	if price != 0.99 {
		t.Errorf("parseAmountLine() price = %.2f, want 0.99", price)
	}
}

func TestParseAmountLine_TooFewParts(t *testing.T) {
	isAmount, _, _ := parseAmountLine([]string{"2", "X", "0"})
	if isAmount {
		t.Error("parseAmountLine() should not treat a line with fewer than 4 parts as an amount line")
	}
}

func TestParseAmountLine_NoXMarker(t *testing.T) {
	// Regular item line: second part is not "X"
	isAmount, _, _ := parseAmountLine([]string{"LECHE", "ENTERA", "1", "15"})
	if isAmount {
		t.Error("parseAmountLine() should not treat a regular item line as an amount line")
	}
}

// ---------------------------------------------------------------------------
// Tests for parseItemName
// Returns (name, total, error). The IVA-type suffix (trailing "3") is trimmed
// before the last two space-separated parts are read as the item total.
// ---------------------------------------------------------------------------

func TestParseItemName_ValidWithIVASuffix(t *testing.T) {
	line := ocr.OCRLine{Text: "LECHE ENTERA 1 15 3"}
	name, total, err := parseItemName(line)
	if err != nil {
		t.Fatalf("parseItemName() returned error: %v", err)
	}
	if name != "LECHE ENTERA" {
		t.Errorf("parseItemName() name = %q, want %q", name, "LECHE ENTERA")
	}
	if total != 1.15 {
		t.Errorf("parseItemName() total = %.2f, want 1.15", total)
	}
}

func TestParseItemName_ValidWithoutIVASuffix(t *testing.T) {
	line := ocr.OCRLine{Text: "LECHE ENTERA 1 15"}
	name, total, err := parseItemName(line)
	if err != nil {
		t.Fatalf("parseItemName() returned error: %v", err)
	}
	if name != "LECHE ENTERA" {
		t.Errorf("parseItemName() name = %q, want %q", name, "LECHE ENTERA")
	}
	if total != 1.15 {
		t.Errorf("parseItemName() total = %.2f, want 1.15", total)
	}
}

func TestParseItemName_UnparseableTotal(t *testing.T) {
	// No numeric price parts at the end → total parses to 0 → error
	line := ocr.OCRLine{Text: "JUST TEXT"}
	_, _, err := parseItemName(line)
	if err == nil {
		t.Error("parseItemName() should return error when the line has no parsable price")
	}
}

// ---------------------------------------------------------------------------
// Tests for getTicketItems
// ---------------------------------------------------------------------------

func TestGetTicketItems_ValidTicket(t *testing.T) {
	items, err := getTicketItems(fullTicketLines(), testKnownItems, ticketTotal)
	if err != nil {
		t.Fatalf("getTicketItems() returned error: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("getTicketItems() returned %d items, want 3", len(items))
	}

	// Plain item: qty 1, price taken from the line total
	if items[0].Name != "LECHE ENTERA" || items[0].Amount != 1 || items[0].Price != 1.15 || items[0].Total != 1.15 {
		t.Errorf("items[0] = %+v, want LECHE ENTERA x1 @ 1.15 total 1.15", items[0])
	}

	// Amount-line item: qty and unit price come from the "2 X 0 99" line,
	// the name/total from the following line
	if items[1].Name != "YOGURES NATURALES" || items[1].Amount != yogurQty || items[1].Price != yogurPrice || items[1].Total != yogurTotal {
		t.Errorf("items[1] = %+v, want YOGURES NATURALES x2 @ 0.99 total 1.98", items[1])
	}

	if items[2].Name != "PAN BOLLERIA" || items[2].Amount != 1 || items[2].Total != 0.35 {
		t.Errorf("items[2] = %+v, want PAN BOLLERIA x1 total 0.35", items[2])
	}
}

func TestGetTicketItems_TotalMismatch(t *testing.T) {
	lines := fullTicketLines()
	lines[len(lines)-1] = ocr.OCRLine{Text: "PAGAR TOTAL 9 99"} // end line says 9.99, input total is 3.48

	_, err := getTicketItems(lines, testKnownItems, ticketTotal)
	if err == nil {
		t.Error("getTicketItems() should return error when the ticket total doesn't match the input total")
	}
}

func TestGetTicketItems_UnrecognizedItemsSkipped(t *testing.T) {
	// DETERGENTE is not a known item: the row must be skipped, not fail
	knownItems := types.StoreItems{
		"LECHE ENTERA": {Price: lecheTotal},
	}
	lines := append(headerLines(),
		ocr.OCRLine{Text: "LECHE ENTERA 1 15 3"},
		ocr.OCRLine{Text: "DETERGENTE 2 50 3"},
		ocr.OCRLine{Text: "PAGAR TOTAL 1 15"},
	)

	items, err := getTicketItems(lines, knownItems, lecheTotal)
	if err != nil {
		t.Fatalf("getTicketItems() returned error for unrecognized item: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("getTicketItems() returned %d items, want 1 (unrecognized row skipped)", len(items))
	}
	if items[0].Name != "LECHE ENTERA" {
		t.Errorf("items[0].Name = %q, want %q", items[0].Name, "LECHE ENTERA")
	}
}

func TestGetTicketItems_NoEndLine(t *testing.T) {
	// Without a PAGAR end marker the loop runs to the end; parsed items
	// are still returned (best effort)
	lines := append(headerLines(),
		ocr.OCRLine{Text: "LECHE ENTERA 1 15 3"},
	)

	items, err := getTicketItems(lines, testKnownItems, lecheTotal)
	if err != nil {
		t.Fatalf("getTicketItems() returned error: %v", err)
	}
	if len(items) != 1 {
		t.Errorf("getTicketItems() returned %d items, want 1", len(items))
	}
}

func TestGetTicketItems_TruncatedAmountLine(t *testing.T) {
	// Amount line with no following name/total line → truncated ticket
	lines := append(headerLines(),
		ocr.OCRLine{Text: "2 X 0 99"},
	)

	_, err := getTicketItems(lines, testKnownItems, yogurPrice)
	if err == nil {
		t.Error("getTicketItems() should return error when an amount line has no data line")
	}
}

func TestGetTicketItems_EmptyLines(t *testing.T) {
	items, err := getTicketItems([]ocr.OCRLine{}, testKnownItems, ticketTotal)
	if err != nil {
		t.Fatalf("getTicketItems() returned error for empty lines: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("getTicketItems() returned %d items for empty lines, want 0", len(items))
	}
}

// ---------------------------------------------------------------------------
// Tests for getTicketDetails
// ---------------------------------------------------------------------------

func TestGetTicketDetails_Success(t *testing.T) {
	ticketDate := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	ticketId := "2026-12-05-3.48"

	ticket := getTicketDetails(&ocr.OCRResponse{Lines: fullTicketLines()}, testKnownItems, ticketId, ticketDate, ticketTotal)
	if ticket == nil {
		t.Fatal("getTicketDetails() returned nil for valid data")
	}
	if ticket.Store != constants.ALDI {
		t.Errorf("ticket.Store = %q, want %q", ticket.Store, constants.ALDI)
	}
	if ticket.Id != ticketId {
		t.Errorf("ticket.Id = %q, want %q", ticket.Id, ticketId)
	}
	if ticket.Total != ticketTotal {
		t.Errorf("ticket.Total = %.2f, want %.2f", ticket.Total, ticketTotal)
	}
	if !ticket.Date.Equal(ticketDate) {
		t.Errorf("ticket.Date = %v, want %v", ticket.Date, ticketDate)
	}
	if len(ticket.Items) != 3 {
		t.Errorf("ticket has %d items, want 3", len(ticket.Items))
	}
}

func TestGetTicketDetails_TotalMismatch(t *testing.T) {
	lines := fullTicketLines()
	lines[len(lines)-1] = ocr.OCRLine{Text: "PAGAR TOTAL 9 99"}

	ticket := getTicketDetails(&ocr.OCRResponse{Lines: lines}, testKnownItems, "test-id", time.Now(), ticketTotal)
	if ticket != nil {
		t.Error("getTicketDetails() should return nil when totals don't match")
	}
}

func TestGetTicketDetails_NilOCR(t *testing.T) {
	ticket := getTicketDetails(nil, testKnownItems, "test-id", time.Now(), ticketTotal)
	if ticket != nil {
		t.Error("getTicketDetails() should return nil for nil OCR response")
	}
}

func TestGetTicketDetails_EmptyLines(t *testing.T) {
	ticket := getTicketDetails(&ocr.OCRResponse{Lines: []ocr.OCRLine{}}, testKnownItems, "test-id", time.Now(), ticketTotal)
	if ticket != nil {
		t.Error("getTicketDetails() should return nil for empty OCR lines")
	}
}

func TestGetTicketDetails_UsesTicketId(t *testing.T) {
	customId := "CUSTOM-ID-FROM-EMAIL"

	ticket := getTicketDetails(&ocr.OCRResponse{Lines: fullTicketLines()}, testKnownItems, customId, time.Now(), ticketTotal)
	if ticket == nil {
		t.Fatal("getTicketDetails() returned nil")
	}
	if ticket.Id != customId {
		t.Errorf("ticket.Id = %q, want %q", ticket.Id, customId)
	}
}