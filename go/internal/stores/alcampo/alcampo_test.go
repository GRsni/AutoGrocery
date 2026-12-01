package alcampo

import (
	"autoGrocery/internal/flow/types"
	"autoGrocery/internal/ocr"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Tests for parseItemName
// ---------------------------------------------------------------------------

func TestParseItemName_ValidLine(t *testing.T) {
	line := ocr.OCRLine{Text: "Apple 2"}
	name, err := parseItemName(line)
	if err != nil {
		t.Errorf("parseItemName(\"Apple 2\") returned error: %v", err)
	}
	if name != "Apple" {
		t.Errorf("parseItemName(\"Apple 2\") = %q, want \"Apple\"", name)
	}
}

func TestParseItemName_NoPrice(t *testing.T) {
	line := ocr.OCRLine{Text: "Just text without price"}
	name, err := parseItemName(line)
	// TrimRight doesn't remove trailing 'e', so CutLast finds space and Atoi("price") fails
	// In that case it returns the strippedIVA as-is
	if err != nil {
		t.Errorf("parseItemName(\"Just text without price\") returned error: %v", err)
	}
	if name != "Just text without price" {
		t.Errorf("parseItemName(\"Just text without price\") = %q, want \"Just text without price\"", name)
	}
}

func TestParseItemName_SuffixNotNumber(t *testing.T) {
	line := ocr.OCRLine{Text: "Bread ABC"}
	_, err := parseItemName(line)
	if err == nil {
		t.Error("parseItemName(\"Bread ABC\") should return error (TrimRight removes 'ABC', leaving 'Bread' with no space)")
	}
}

func TestParseItemName_TrimmedTrailingChars(t *testing.T) {
	line := ocr.OCRLine{Text: "Milk 123 ABC"}
	name, err := parseItemName(line)
	if err != nil {
		t.Errorf("parseItemName(\"Milk 123 ABC\") returned error: %v", err)
	}
	if name != "Milk" {
		t.Errorf("parseItemName(\"Milk 123 ABC\") = %q, want \"Milk\"", name)
	}
}

// ---------------------------------------------------------------------------
// Tests for loadItemList
// ---------------------------------------------------------------------------

func TestLoadItemList_SingleItem(t *testing.T) {
	foundItems := map[string]int{
		"Apple": 2,
	}
	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}
	items := loadItemList(foundItems, knownItems)
	if len(items) != 1 {
		t.Fatalf("loadItemList returned %d items, want 1", len(items))
	}
	if items[0].Name != "Apple" {
		t.Errorf("items[0].Name = %q, want \"Apple\"", items[0].Name)
	}
	if items[0].Amount != 2.0 {
		t.Errorf("items[0].Amount = %.1f, want 2.0", items[0].Amount)
	}
	if items[0].Price != 1.50 {
		t.Errorf("items[0].Price = %.2f, want 1.50", items[0].Price)
	}
	if items[0].Total != 3.00 {
		t.Errorf("items[0].Total = %.2f, want 3.00", items[0].Total)
	}
}

func TestLoadItemList_MultipleItems(t *testing.T) {
	foundItems := map[string]int{
		"Apple": 1,
		"Bread": 2,
	}
	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
		"Bread": {Price: 2.00},
	}
	items := loadItemList(foundItems, knownItems)
	if len(items) != 2 {
		t.Fatalf("loadItemList returned %d items, want 2", len(items))
	}
	// Check both items are present (order may vary)
	foundApple := false
	foundBread := false
	for _, item := range items {
		if item.Name == "Apple" && item.Amount == 1.0 && item.Total == 1.50 {
			foundApple = true
		}
		if item.Name == "Bread" && item.Amount == 2.0 && item.Total == 4.00 {
			foundBread = true
		}
	}
	if !foundApple {
		t.Error("loadItemList missing Apple item")
	}
	if !foundBread {
		t.Error("loadItemList missing Bread item")
	}
}

func TestLoadItemList_Empty(t *testing.T) {
	foundItems := map[string]int{}
	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}
	items := loadItemList(foundItems, knownItems)
	if len(items) != 0 {
		t.Errorf("loadItemList(empty) returned %d items, want 0", len(items))
	}
}

func TestLoadItemList_KnownItemMissing(t *testing.T) {
	foundItems := map[string]int{
		"UnknownItem": 1,
	}
	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}
	items := loadItemList(foundItems, knownItems)
	// Should still return the item even if price is 0 (unknown item in knownItems)
	if len(items) != 1 {
		t.Fatalf("loadItemList returned %d items, want 1", len(items))
	}
	if items[0].Name != "UnknownItem" {
		t.Errorf("items[0].Name = %q, want \"UnknownItem\"", items[0].Name)
	}
}

// ---------------------------------------------------------------------------
// Tests for isValidRawTicket (alcampo)
// ---------------------------------------------------------------------------

func TestAlcampoIsValidRawTicket_Valid(t *testing.T) {
	response := &ocr.OCRResponse{
		Lines: []ocr.OCRLine{
			{Text: "ALCAMPO SUPERMERCADO"},
		},
	}
	if !isValidRawTicket(response) {
		t.Error("isValidRawTicket() should return true for valid Alcampo ticket")
	}
}

func TestAlcampoIsValidRawTicket_NilResponse(t *testing.T) {
	if isValidRawTicket(nil) {
		t.Error("isValidRawTicket(nil) should return false")
	}
}

func TestAlcampoIsValidRawTicket_EmptyLines(t *testing.T) {
	response := &ocr.OCRResponse{
		Lines: []ocr.OCRLine{},
	}
	if isValidRawTicket(response) {
		t.Error("isValidRawTicket() with empty lines should return false")
	}
}

func TestAlcampoIsValidRawTicket_WrongStore(t *testing.T) {
	response := &ocr.OCRResponse{
		Lines: []ocr.OCRLine{
			{Text: "MERCADONA"},
		},
	}
	if isValidRawTicket(response) {
		t.Error("isValidRawTicket() should return false for wrong store name")
	}
}

// ---------------------------------------------------------------------------
// Tests for getTicketItems (alcampo) - refactored to return error
// Key insight: runningTotal is calculated from knownItems prices, not OCR values.
// So subjectTotal must match the sum of known item prices.
// ---------------------------------------------------------------------------

func TestAlcampoGetTicketItems_ValidSingleItem(t *testing.T) {
	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}

	lines := []ocr.OCRLine{
		{Text: "ALCAMPO"},
		{Text: "Supermercado"},
		{Text: "Apple 1"},
		// End of ticket - subjectTotal must match runningTotal (1.50)
		{Text: "TOT 1.50"},
		{Text: "TARJETA 1.50"},
	}

	items, err := getTicketItems(lines, knownItems, 1.50)
	if err != nil {
		t.Fatalf("getTicketItems() returned error: %v", err)
	}
	if len(items) == 0 {
		t.Error("getTicketItems() returned no items")
	}
}

func TestAlcampoGetTicketItems_ValidMultipleItems(t *testing.T) {
	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
		"Bread": {Price: 2.00},
	}

	lines := []ocr.OCRLine{
		{Text: "ALCAMPO"},
		{Text: "Supermercado"},
		{Text: "Apple 1"},
		{Text: "Bread 1"},
		// runningTotal = 1.50 + 2.00 = 3.50, subjectTotal must match
		{Text: "TOT 3.50"},
		{Text: "TARJETA 3.50"},
	}

	items, err := getTicketItems(lines, knownItems, 3.50)
	if err != nil {
		t.Fatalf("getTicketItems() returned error: %v", err)
	}
	if len(items) != 2 {
		t.Errorf("getTicketItems() returned %d items, want 2", len(items))
	}
}

func TestAlcampoGetTicketItems_TotalMismatch(t *testing.T) {
	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}

	lines := []ocr.OCRLine{
		{Text: "ALCAMPO"},
		{Text: "Supermercado"},
		{Text: "Apple 1"},
		// TOT says 9.99 but runningTotal is 1.50 => mismatch
		{Text: "TOT 9.99"},
		{Text: "TARJETA 9.99"},
	}

	_, err := getTicketItems(lines, knownItems, 1.50)
	if err == nil {
		t.Error("getTicketItems() should return error when running total doesn't match subject total")
	}
}

func TestAlcampoGetTicketItems_UnrecognizedItem(t *testing.T) {
	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}

	lines := []ocr.OCRLine{
		{Text: "ALCAMPO"},
		{Text: "Supermercado"},
		// Item not in knownItems - should cause error now (refactored behavior)
		{Text: "Unknown Product 123"},
	}

	_, err := getTicketItems(lines, knownItems, 5.00)
	if err == nil {
		t.Error("getTicketItems() should return error for unrecognized item (new refactored behavior)")
	}
}

func TestAlcampoGetTicketItems_PriceParseError(t *testing.T) {
	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}

	lines := []ocr.OCRLine{
		{Text: "ALCAMPO"},
		{Text: "Supermercado"},
		// Line that can't be parsed by parseItemName (TrimRight removes trailing chars, no space left)
		{Text: "XYZABC"},
	}

	_, err := getTicketItems(lines, knownItems, 5.00)
	if err == nil {
		t.Error("getTicketItems() should return error when parseItemName fails")
	}
}

func TestAlcampoGetTicketItems_NoTOTLine(t *testing.T) {
	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}

	lines := []ocr.OCRLine{
		{Text: "ALCAMPO"},
		{Text: "Supermercado"},
		{Text: "Apple 1"},
		// No TOT/TARJETA end line - loop continues but never breaks, items still collected
	}

	items, err := getTicketItems(lines, knownItems, 1.50)
	if err != nil {
		t.Fatalf("getTicketItems() returned error: %v", err)
	}
	// Without TOT/TARJETA line, no total verification happens - items are still returned
	if len(items) == 0 {
		t.Error("getTicketItems() should return collected items even without TOT/TARJETA end marker")
	}
}

func TestAlcampoGetTicketItems_TOTWithoutTARJETA(t *testing.T) {
	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}

	lines := []ocr.OCRLine{
		{Text: "ALCAMPO"},
		{Text: "Supermercado"},
		{Text: "Apple 1"},
		// TOT line but next line doesn't contain TARJETA - should not match, continue processing
		{Text: "TOT 5.00"},
		{Text: "Some other text"},
	}

	_, err := getTicketItems(lines, knownItems, 1.50)
	// Without a valid TOT/TARJETA pair to stop the loop, it tries to parse "TOT 5.00" as an item
	// which fails because "TOT" is not in knownItems => error
	if err == nil {
		t.Error("getTicketItems() should error when TOT line has no matching TARJETA and remaining items aren't recognized")
	}
}

func TestAlcampoGetTicketItems_TotalMatchAllChecks(t *testing.T) {
	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
		"Bread": {Price: 2.00},
	}

	lines := []ocr.OCRLine{
		{Text: "ALCAMPO"},
		{Text: "Supermercado"},
		{Text: "Apple 1"},
		{Text: "Bread 1"},
		// TOT and TARJETA both match runningTotal of 3.50 and subjectTotal of 3.50
		{Text: "TOT 3.50"},
		{Text: "TARJETA 3.50"},
	}

	items, err := getTicketItems(lines, knownItems, 3.50)
	if err != nil {
		t.Fatalf("getTicketItems() returned error: %v", err)
	}
	if len(items) != 2 {
		t.Errorf("getTicketItems() returned %d items, want 2", len(items))
	}
}

// ---------------------------------------------------------------------------
// Tests for getTicketDetails (alcampo) - refactored to accept ticketId
// ---------------------------------------------------------------------------

func TestAlcampoGetTicketDetails_Success(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	ticketDate := now.AddDate(0, 0, -7)

	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}

	lines := []ocr.OCRLine{
		{Text: "ALCAMPO"},
		{Text: "Supermercado"},
		{Text: "Apple 1"},
		{Text: "TOT 1.50"},
		{Text: "TARJETA 1.50"},
	}

	ticketId := "2026-11-23-1.50"
	ocrResp := &ocr.OCRResponse{Lines: lines}

	ticket := getTicketDetails(ocrResp, knownItems, ticketId, ticketDate, 1.50)
	if ticket == nil {
		t.Fatal("getTicketDetails() returned nil for valid data")
	}
	if ticket.Id != ticketId {
		t.Errorf("ticket.Id = %q, want %q", ticket.Id, ticketId)
	}
	if ticket.Total != 1.50 {
		t.Errorf("ticket.Total = %.2f, want 1.50", ticket.Total)
	}
	if len(ticket.Items) != 1 {
		t.Errorf("ticket has %d items, want 1", len(ticket.Items))
	}
}

func TestAlcampoGetTicketDetails_TotalMismatch(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	ticketDate := now.AddDate(0, 0, -7)

	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}

	lines := []ocr.OCRLine{
		{Text: "ALCAMPO"},
		{Text: "Supermercado"},
		{Text: "Apple 1"},
		{Text: "TOT 9.99"},
		{Text: "TARJETA 9.99"},
	}

	ticketId := "2026-11-23-1.50"
	ocrResp := &ocr.OCRResponse{Lines: lines}

	// Pass subjectTotal of 1.50 but running total will be 1.50, TOT=9.99 => mismatch
	ticket := getTicketDetails(ocrResp, knownItems, ticketId, ticketDate, 1.50)
	if ticket != nil {
		t.Error("getTicketDetails() should return nil when totals don't match")
	}
}

func TestAlcampoGetTicketDetails_NilOCR(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	ticketDate := now.AddDate(0, 0, -7)

	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}

	ticket := getTicketDetails(nil, knownItems, "test-id", ticketDate, 1.50)
	if ticket != nil {
		t.Error("getTicketDetails() should return nil for nil OCR response")
	}
}

func TestAlcampoGetTicketDetails_EmptyLines(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	ticketDate := now.AddDate(0, 0, -7)

	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}

	lines := []ocr.OCRLine{}
	ocrResp := &ocr.OCRResponse{Lines: lines}

	ticket := getTicketDetails(ocrResp, knownItems, "test-id", ticketDate, 1.50)
	if ticket != nil {
		t.Error("getTicketDetails() should return nil for empty OCR lines")
	}
}

func TestAlcampoGetTicketDetails_UsesTicketId(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	ticketDate := now.AddDate(0, 0, -7)

	knownItems := types.StoreItems{
		"Apple": {Price: 1.50},
	}

	lines := []ocr.OCRLine{
		{Text: "ALCAMPO"},
		{Text: "Supermercado"},
		{Text: "Apple 1"},
		{Text: "TOT 1.50"},
		{Text: "TARJETA 1.50"},
	}

	customId := "CUSTOM-ID-FORM-EXTERNAL"
	ocrResp := &ocr.OCRResponse{Lines: lines}

	ticket := getTicketDetails(ocrResp, knownItems, customId, ticketDate, 1.50)
	if ticket == nil {
		t.Fatal("getTicketDetails() returned nil")
	}
	if ticket.Id != customId {
		t.Errorf("ticket.Id = %q, want %q", ticket.Id, customId)
	}
}
