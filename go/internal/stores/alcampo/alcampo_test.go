package alcampo

import (
	"testing"

	"autoGrocery/internal"
	"autoGrocery/internal/flow"
	"autoGrocery/internal/ocr"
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
	knownItems := flow.StoreItems{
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
	knownItems := flow.StoreItems{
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
	knownItems := flow.StoreItems{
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
	knownItems := flow.StoreItems{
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
// Tests for getTicketId
// ---------------------------------------------------------------------------

func TestGetTicketId_SingleItem(t *testing.T) {
	items := internal.Items{
		{Name: "Apple", Amount: 2, Price: 1.50, Total: 3.00},
	}
	id := getTicketId(items)
	if len(id) != 8 {
		t.Errorf("getTicketId() returned id of length %d, want 8", len(id))
	}
}

func TestGetTicketId_MultipleItems(t *testing.T) {
	items := internal.Items{
		{Name: "Apple", Amount: 1, Price: 1.50, Total: 1.50},
		{Name: "Bread", Amount: 2, Price: 2.00, Total: 4.00},
	}
	id := getTicketId(items)
	if len(id) != 8 {
		t.Errorf("getTicketId() returned id of length %d, want 8", len(id))
	}
}

func TestGetTicketId_Empty(t *testing.T) {
	items := internal.Items{}
	id := getTicketId(items)
	if len(id) != 8 {
		t.Errorf("getTicketId(empty) returned id of length %d, want 8", len(id))
	}
}
