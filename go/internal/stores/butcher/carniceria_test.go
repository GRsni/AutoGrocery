package butcher

import (
	"autoGrocery/internal/flow/types"
	"autoGrocery/internal/ocr"
	"autoGrocery/pkg/constants"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Tests for isValidRawTicket
// ---------------------------------------------------------------------------

func TestIsValidRawTicket_ValidButcher(t *testing.T) {
	response := &ocr.OCRResponse{
		Lines: []ocr.OCRLine{
			{Text: "CARNICERIA JOSE MARI"},
			{Text: "JOSE MARI CARNICERO"},
		},
	}
	if !isValidRawTicket(response) {
		t.Error("isValidRawTicket() should return true for a valid butcher ticket")
	}
}

func TestIsValidRawTicket_NilResponse(t *testing.T) {
	if isValidRawTicket(nil) {
		t.Error("isValidRawTicket(nil) should return false")
	}
}

func TestIsValidRawTicket_TooFewLines(t *testing.T) {
	response := &ocr.OCRResponse{
		Lines: []ocr.OCRLine{
			{Text: "CARNICERIA JOSE MARI"},
		},
	}
	if isValidRawTicket(response) {
		t.Error("isValidRawTicket() with 1 line should return false")
	}
}

func TestIsValidRawTicket_WrongFirstLine(t *testing.T) {
	response := &ocr.OCRResponse{
		Lines: []ocr.OCRLine{
			{Text: "ALCAMPO SUPERMERCADO"},
			{Text: "JOSE MARI CARNICERO"},
		},
	}
	if isValidRawTicket(response) {
		t.Error("isValidRawTicket() should return false when first line doesn't match 'CARNICERIA'")
	}
}

func TestIsValidRawTicket_WrongSecondLine(t *testing.T) {
	response := &ocr.OCRResponse{
		Lines: []ocr.OCRLine{
			{Text: "CARNICERIA JOSE MARI"},
			{Text: "FRUTERIA DEL VALLE"},
		},
	}
	if isValidRawTicket(response) {
		t.Error("isValidRawTicket() should return false when second line doesn't contain 'JOSE' and 'MARI'")
	}
}

func TestIsValidRawTicket_SecondLineTooShort(t *testing.T) {
	response := &ocr.OCRResponse{
		Lines: []ocr.OCRLine{
			{Text: "CARNICERIA JOSE MARI"},
			{Text: "JOSE"},
		},
	}
	if isValidRawTicket(response) {
		t.Error("isValidRawTicket() should return false when second line has fewer than 2 parts")
	}
}

// ---------------------------------------------------------------------------
// Tests for getItemData
// Format: " <qty_digit><unit> <price_digit> <total_digit>"
// e.g. " 1 500kg 3 750 5 625" → qty=1.500, price=3.750, total=5.625
// Split by space: ["", "1", "500kg", "3", "750", "5", "625"] = 7 parts
// After [1:]: ["1", "500kg", "3", "750", "5", "625"] = 6 ✓
// qty: Join(["1","500kg"], ".") = "1.500kg" → ParseQty strips "kg"
// price: Join(["3","750"], ".") = "3.750" → ParsePrice
// total: Join(["5","625"], ".") = "5.625" → ParsePrice
// ---------------------------------------------------------------------------

func TestGetItemData_ValidLine(t *testing.T) {
	line := " 1 500kg 3 750 5 625"
	qty, price, itemTotal, err := getItemData(line)
	if err != nil {
		t.Fatalf("getItemData() returned unexpected error: %v", err)
	}
	if qty != 1.5 {
		t.Errorf("getItemData() qty = %.3f, want 1.500", qty)
	}
	if price != 3.75 {
		t.Errorf("getItemData() price = %.2f, want 3.750", price)
	}
	if itemTotal != 5.63 {
		t.Errorf("getItemData() itemTotal = %.2f, want 5.63", itemTotal)
	}
}

func TestGetItemData_WrongNumberOfParts(t *testing.T) {
	line := "1.500 kg 3.750" // only gives few parts after split
	_, _, _, err := getItemData(line)
	if err == nil {
		t.Error("getItemData() should return error for line with wrong number of parts")
	}
}

func TestGetItemData_QtyPriceMismatch(t *testing.T) {
	line := " 1 500kg 3 750 9 999" // qty=1.5, price=3.75 => expected total=5.625, but we provide 9.999→9.99
	_, _, _, err := getItemData(line)
	if err == nil {
		t.Error("getItemData() should return error when qty*price != itemTotal")
	}
}

func TestGetItemData_SmallDeltaWarning(t *testing.T) {
	line := " 1 500kg 3 750 5 640" // total within 0.02 but not 0.05 of expected 5.625
	qty, price, itemTotal, err := getItemData(line)
	if err != nil {
		t.Fatalf("getItemData() should succeed with small delta: %v", err)
	}
	// Should still return values despite warning log
	if qty == 0 || price == 0 || itemTotal == 0 {
		t.Error("getItemData() should still return parsed values on small delta")
	}
}

// ---------------------------------------------------------------------------
// Tests for getTicketItems
// ---------------------------------------------------------------------------

func TestGetTicketItems_ValidButcherTicket(t *testing.T) {
	knownItems := types.StoreItems{
		"Chuleta de cerdo": {Price: 5.50},
		"Lomo de ternera":  {Price: 12.00},
	}

	lines := []ocr.OCRLine{
		{Text: "CARNICERIA JOSE MARI"},
		{Text: "JOSE MARI CARNICERO"},
		{Text: "Dirección del local"},
		{Text: "Teléfono"},
		{Text: "Fecha del ticket"},
		{Text: "Nº de ticket"},
		{Text: "Código del local"},
		{Text: "Vendedor"},
		{Text: "Artículo"},
		{Text: "Precio unitario"},
		{Text: "Descuento"},
		{Text: "Total"},
		{Text: "Importe total"},
		// Item 1: Chuleta de cerdo (qty=1.0, price=5.50, total=5.50)
		{Text: "Chuleta de cerdo"},
		{Text: " 1 000kg 5 500 5 500"},
		// Item 2: Lomo de ternera (qty=0.5, price=12.00, total=6.00)
		{Text: "Lomo de ternera"},
		{Text: " 0 500kg 12 000 6 000"},
		// End of ticket (2 items, total=11.50)
		{Text: "TOTAL 2 11 500"},
	}

	items, err := getTicketItems(lines, knownItems, 11.50)
	if err != nil {
		t.Fatalf("getTicketItems() returned error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("getTicketItems() returned %d items, want 2", len(items))
	}

	// Check both items are present
	foundChuleta := false
	foundLomo := false
	for _, item := range items {
		if item.Name == "Chuleta de cerdo" {
			foundChuleta = true
			if item.Amount != 1.0 || item.Price != 5.50 || item.Total != 5.50 {
				t.Errorf("Chuleta: Amount=%.2f, Price=%.2f, Total=%.2f", item.Amount, item.Price, item.Total)
			}
		}
		if item.Name == "Lomo de ternera" {
			foundLomo = true
			if item.Amount != 0.5 || item.Price != 12.00 || item.Total != 6.00 {
				t.Errorf("Lomo: Amount=%.2f, Price=%.2f, Total=%.2f", item.Amount, item.Price, item.Total)
			}
		}
	}
	if !foundChuleta {
		t.Error("getTicketItems() missing 'Chuleta de cerdo'")
	}
	if !foundLomo {
		t.Error("getTicketItems() missing 'Lomo de ternera'")
	}
}

func TestGetTicketItems_ItemCountMismatch(t *testing.T) {
	knownItems := types.StoreItems{
		"Chuleta": {Price: 5.50},
	}

	lines := []ocr.OCRLine{
		{Text: "CARNICERIA JOSE MARI"},
		{Text: "JOSE MARI CARNICERO"},
		{Text: "Dirección del local"},
		{Text: "Teléfono"},
		{Text: "Fecha del ticket"},
		{Text: "Nº de ticket"},
		{Text: "Código del local"},
		{Text: "Vendedor"},
		{Text: "Artículo"},
		{Text: "Precio unitario"},
		{Text: "Descuento"},
		{Text: "Total"},
		{Text: "Importe total"},
		{Text: "Chuleta"},
		{Text: " 1 000kg 5 500 5 500"},
		// Says 3 items but only 1 listed
		{Text: "TOTAL 3 5 500"},
	}

	_, err := getTicketItems(lines, knownItems, 5.50)
	if err == nil {
		t.Error("getTicketItems() should error when item count doesn't match")
	}
}

func TestGetTicketItems_TotalPriceMismatch(t *testing.T) {
	knownItems := types.StoreItems{
		"Chuleta": {Price: 5.50},
	}

	lines := []ocr.OCRLine{
		{Text: "CARNICERIA JOSE MARI"},
		{Text: "JOSE MARI CARNICERO"},
		{Text: "Dirección del local"},
		{Text: "Teléfono"},
		{Text: "Fecha del ticket"},
		{Text: "Nº de ticket"},
		{Text: "Código del local"},
		{Text: "Vendedor"},
		{Text: "Artículo"},
		{Text: "Precio unitario"},
		{Text: "Descuento"},
		{Text: "Total"},
		{Text: "Importe total"},
		{Text: "Chuleta"},
		{Text: " 1 000kg 5 500 5 500"},
		{Text: "TOTAL 1 9 999"}, // total doesn't match subjectTotal of 5.50
	}

	_, err := getTicketItems(lines, knownItems, 5.50)
	if err == nil {
		t.Error("getTicketItems() should error when ticket total doesn't match input total")
	}
}

func TestGetTicketItems_NoRecognizedItems(t *testing.T) {
	knownItems := types.StoreItems{
		"Chuleta": {Price: 5.50},
	}

	lines := []ocr.OCRLine{
		{Text: "CARNICERIA JOSE MARI"},
		{Text: "JOSE MARI CARNICERO"},
		{Text: "Dirección del local"},
		{Text: "Teléfono"},
		{Text: "Fecha del ticket"},
		{Text: "Nº de ticket"},
		{Text: "Código del local"},
		{Text: "Vendedor"},
		{Text: "Artículo"},
		{Text: "Precio unitario"},
		{Text: "Descuento"},
		{Text: "Total"},
		{Text: "Importe total"},
		// Item not in knownItems - should be skipped (continue)
		{Text: "Producto desconocido"},
		{Text: " 1 000kg 5 500 5 500"},
	}

	items, err := getTicketItems(lines, knownItems, 5.50)
	if err != nil {
		t.Fatalf("getTicketItems() returned error for unrecognized item: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("getTicketItems() returned %d items, want 0 (unrecognized item skipped)", len(items))
	}
}

func TestGetTicketItems_EmptyLines(t *testing.T) {
	knownItems := types.StoreItems{
		"Chuleta": {Price: 5.50},
	}

	lines := []ocr.OCRLine{}
	items, err := getTicketItems(lines, knownItems, 5.50)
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
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	ticketDate := now.AddDate(0, 0, -7)

	knownItems := types.StoreItems{
		"Chuleta": {Price: 5.50},
	}

	lines := []ocr.OCRLine{
		{Text: "CARNICERIA JOSE MARI"},
		{Text: "JOSE MARI CARNICERO"},
		{Text: "Dirección del local"},
		{Text: "Teléfono"},
		{Text: "Fecha del ticket"},
		{Text: "Nº de ticket"},
		{Text: "Código del local"},
		{Text: "Vendedor"},
		{Text: "Artículo"},
		{Text: "Precio unitario"},
		{Text: "Descuento"},
		{Text: "Total"},
		{Text: "Importe total"},
		{Text: "Chuleta"},
		{Text: " 1 000kg 5 500 5 500"},
		{Text: "TOTAL 1 5 500"},
	}

	ocrResp := &ocr.OCRResponse{Lines: lines}
	ticketId := "2026-11-23-5.50"

	ticket := getTicketDetails(ocrResp, knownItems, ticketId, ticketDate, 5.50)
	if ticket == nil {
		t.Fatal("getTicketDetails() returned nil for valid data")
	}
	if ticket.Store != constants.CARNICERIA {
		t.Errorf("ticket.Store = %q, want %q", ticket.Store, constants.CARNICERIA)
	}
	if ticket.Id != ticketId {
		t.Errorf("ticket.Id = %q, want %q", ticket.Id, ticketId)
	}
	if ticket.Total != 5.50 {
		t.Errorf("ticket.Total = %.2f, want 5.50", ticket.Total)
	}
	if !ticket.Date.Equal(ticketDate) {
		t.Errorf("ticket.Date = %v, want %v", ticket.Date, ticketDate)
	}
	if len(ticket.Items) != 1 {
		t.Errorf("ticket has %d items, want 1", len(ticket.Items))
	}
}

func TestGetTicketDetails_ItemCountMismatch(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	ticketDate := now.AddDate(0, 0, -7)

	knownItems := types.StoreItems{
		"Chuleta": {Price: 5.50},
	}

	lines := []ocr.OCRLine{
		{Text: "CARNICERIA JOSE MARI"},
		{Text: "JOSE MARI CARNICERO"},
		{Text: "Dirección del local"},
		{Text: "Teléfono"},
		{Text: "Fecha del ticket"},
		{Text: "Nº de ticket"},
		{Text: "Código del local"},
		{Text: "Vendedor"},
		{Text: "Artículo"},
		{Text: "Precio unitario"},
		{Text: "Descuento"},
		{Text: "Total"},
		{Text: "Importe total"},
		{Text: "Chuleta"},
		{Text: " 1 000kg 5 500 5 500"},
		{Text: "TOTAL 3 5 500"}, // mismatch
	}

	ocrResp := &ocr.OCRResponse{Lines: lines}
	ticketId := "2026-11-23-5.50"

	ticket := getTicketDetails(ocrResp, knownItems, ticketId, ticketDate, 5.50)
	if ticket != nil {
		t.Error("getTicketDetails() should return nil when item count doesn't match")
	}
}

func TestGetTicketDetails_TotalMismatch(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	ticketDate := now.AddDate(0, 0, -7)

	knownItems := types.StoreItems{
		"Chuleta": {Price: 5.50},
	}

	lines := []ocr.OCRLine{
		{Text: "CARNICERIA JOSE MARI"},
		{Text: "JOSE MARI CARNICERO"},
		{Text: "Dirección del local"},
		{Text: "Teléfono"},
		{Text: "Fecha del ticket"},
		{Text: "Nº de ticket"},
		{Text: "Código del local"},
		{Text: "Vendedor"},
		{Text: "Artículo"},
		{Text: "Precio unitario"},
		{Text: "Descuento"},
		{Text: "Total"},
		{Text: "Importe total"},
		{Text: "Chuleta"},
		{Text: " 1 000kg 5 500 5 500"},
		{Text: "TOTAL 1 5 500"},
	}

	ocrResp := &ocr.OCRResponse{Lines: lines}
	ticketId := "2026-11-23-5.50"

	// Pass a totally different subjectTotal that won't match item total
	ticket := getTicketDetails(ocrResp, knownItems, ticketId, ticketDate, 99.99)
	if ticket != nil {
		t.Error("getTicketDetails() should return nil when items.IsTotalValidWithPrecision fails")
	}
}

func TestGetTicketDetails_NilOCRResponse(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	ticketDate := now.AddDate(0, 0, -7)

	knownItems := types.StoreItems{
		"Chuleta": {Price: 5.50},
	}

	ticket := getTicketDetails(nil, knownItems, "test-id", ticketDate, 5.50)
	if ticket != nil {
		t.Error("getTicketDetails() should return nil for nil OCR response")
	}
}
