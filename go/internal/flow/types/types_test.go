package types

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/api/gmail/v1"
)

// ---------------------------------------------------------------------------
// Tests for StoreItems.ToNameList
// ---------------------------------------------------------------------------

func TestToNameList_Empty(t *testing.T) {
	items := StoreItems{}
	names := items.ToNameList()
	if names == nil {
		t.Fatal("ToNameList(empty) returned nil, want empty slice")
	}
	if len(names) != 0 {
		t.Errorf("ToNameList(empty) length = %d, want 0", len(names))
	}
}

func TestToNameList_SingleItem(t *testing.T) {
	items := StoreItems{
		"Apple": {Price: 1.50},
	}
	names := items.ToNameList()
	if len(names) != 1 || names[0] != "Apple" {
		t.Errorf("ToNameList(single) = %v, want [\"Apple\"]", names)
	}
}

func TestToNameList_MultipleItems(t *testing.T) {
	items := StoreItems{
		"Apple":  {Price: 1.50},
		"Bread":  {Price: 2.00},
		"Milk":   {Price: 0.99},
	}
	names := items.ToNameList()
	if len(names) != 3 {
		t.Fatalf("ToNameList(multiple) length = %d, want 3", len(names))
	}
	for _, name := range []string{"Apple", "Bread", "Milk"} {
		found := false
		for _, n := range names {
			if n == name {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("ToNameList(multiple) missing %q", name)
		}
	}
}

// ---------------------------------------------------------------------------
// Tests for StoreItems.ToPriceList
// ---------------------------------------------------------------------------

func TestToPriceList_Empty(t *testing.T) {
	items := StoreItems{}
	prices := items.ToPriceList()
	if prices == nil {
		t.Fatal("ToPriceList(empty) returned nil, want empty slice")
	}
	if len(prices) != 0 {
		t.Errorf("ToPriceList(empty) length = %d, want 0", len(prices))
	}
}

func TestToPriceList_SingleItem(t *testing.T) {
	items := StoreItems{
		"Apple": {Price: 1.50},
	}
	prices := items.ToPriceList()
	if len(prices) != 1 || prices[0] != 1.50 {
		t.Errorf("ToPriceList(single) = %v, want [1.50]", prices)
	}
}

func TestToPriceList_MultipleItems(t *testing.T) {
	items := StoreItems{
		"Apple": {Price: 1.50},
		"Bread": {Price: 2.00},
		"Milk":  {Price: 0.99},
	}
	prices := items.ToPriceList()
	if len(prices) != 3 {
		t.Fatalf("ToPriceList(multiple) length = %d, want 3", len(prices))
	}
	expectedPrices := map[float64]bool{1.50: true, 2.00: true, 0.99: true}
	for _, p := range prices {
		if !expectedPrices[p] {
			t.Errorf("ToPriceList(multiple) unexpected price %.2f", p)
		}
	}
}

// ---------------------------------------------------------------------------
// Tests for LoadKnownStoreItems
// ---------------------------------------------------------------------------

func TestLoadKnownStoreItems_ValidFile(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "known-items.json")
	data := []byte(`{
		"MERCADONA": {
			"Apple": {"price": 1.50},
			"Bread": {"price": 2.00}
		}
	}`)
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	items, err := LoadKnownStoreItems(filePath)
	if err != nil {
		t.Fatalf("LoadKnownStoreItems() returned error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("LoadKnownStoreItems() length = %d, want 1 (one store)", len(items))
	}
	storeItems := items["MERCADONA"]
	if len(storeItems) != 2 {
		t.Fatalf("store items count = %d, want 2", len(storeItems))
	}
	if storeItems["Apple"].Price != 1.50 {
		t.Errorf("items[\"MERCADONA\"][\"Apple\"].Price = %.2f, want 1.50", storeItems["Apple"].Price)
	}
	if storeItems["Bread"].Price != 2.00 {
		t.Errorf("items[\"MERCADONA\"][\"Bread\"].Price = %.2f, want 2.00", storeItems["Bread"].Price)
	}
}

func TestLoadKnownStoreItems_NonExistentFile(t *testing.T) {
	_, err := LoadKnownStoreItems("/nonexistent/path/known-items.json")
	if err == nil {
		t.Fatal("LoadKnownStoreItems(nonexistent) should return error")
	}
}

func TestLoadKnownStoreItems_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "known-items.json")
	data := []byte(`{invalid json}`)
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	_, err := LoadKnownStoreItems(filePath)
	if err == nil {
		t.Fatal("LoadKnownStoreItems(invalid JSON) should return error")
	}
}

func TestLoadKnownStoreItems_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "known-items.json")
	data := []byte(`{}`)
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	items, err := LoadKnownStoreItems(filePath)
	if err != nil {
		t.Fatalf("LoadKnownStoreItems(empty JSON object) returned error: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("LoadKnownStoreItems(empty) length = %d, want 0", len(items))
	}
}

func TestLoadKnownStoreItems_WrongJSONFormat(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "known-items.json")
	data := []byte(`["Apple", "Bread"]`) // array instead of object
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	_, err := LoadKnownStoreItems(filePath)
	if err == nil {
		t.Fatal("LoadKnownStoreItems(wrong JSON format) should return error")
	}
}

// ---------------------------------------------------------------------------
// Tests for GetTicketInfo
// ---------------------------------------------------------------------------

func TestGetTicketInfo_NilMessage(t *testing.T) {
	_, _, err := GetTicketInfo(nil)
	if err == nil {
		t.Fatal("GetTicketInfo(nil) should return error")
	}
}

func TestGetTicketInfo_NilPayload(t *testing.T) {
	msg := &gmail.Message{Payload: nil}
	_, _, err := GetTicketInfo(msg)
	if err == nil {
		t.Fatal("GetTicketInfo(nil payload) should return error")
	}
}

func TestGetTicketInfo_TooFewHeaders(t *testing.T) {
	msg := &gmail.Message{
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{},
		},
	}
	_, _, err := GetTicketInfo(msg)
	if err == nil {
		t.Fatal("GetTicketInfo(two few headers) should return error")
	}
}

func TestGetTicketInfo_SubjectTooShort(t *testing.T) {
	msg := &gmail.Message{
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "sender@example.com"},
				{Name: "To", Value: "recipient@example.com"},
				{Name: "Subject", Value: "MERCADONA 15-06-2024 25.50"},
			},
		},
	}
	_, _, err := GetTicketInfo(msg)
	if err == nil {
		t.Fatal("GetTicketInfo(short subject) should return error")
	}
}

func TestGetTicketInfo_ValidSubject(t *testing.T) {
	msg := &gmail.Message{
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "sender@example.com"},
				{Name: "To", Value: "recipient@example.com"},
				{Name: "Date", Value: "Mon, 15 Jun 2024 10:00:00 +0000"},
				{Name: "Subject", Value: "TIENDA MERCADONA 15/06/24 25.50"},
			},
		},
	}

	date, total, err := GetTicketInfo(msg)
	if err != nil {
		t.Fatalf("GetTicketInfo() returned error: %v", err)
	}
	expectedDate, _ := time.Parse("02/01/06", "15/06/24")
	if !date.Equal(expectedDate) {
		t.Errorf("GetTicketInfo().Date = %v, want %v", date, expectedDate)
	}
	if total != 25.50 {
		t.Errorf("GetTicketInfo().Total = %.2f, want 25.50", total)
	}
}

func TestGetTicketInfo_CaseInsensitiveSubject(t *testing.T) {
	msg := &gmail.Message{
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "sender@example.com"},
				{Name: "To", Value: "recipient@example.com"},
				{Name: "Date", Value: "Mon, 15 Jun 2024 10:00:00 +0000"},
				{Name: "Subject", Value: "tienda mercadona 15/06/24 25.50"}, // lowercase
			},
		},
	}

	date, total, err := GetTicketInfo(msg)
	if err != nil {
		t.Fatalf("GetTicketInfo() returned error: %v", err)
	}
	expectedDate, _ := time.Parse("02/01/06", "15/06/24")
	if !date.Equal(expectedDate) {
		t.Errorf("GetTicketInfo().Date = %v, want %v", date, expectedDate)
	}
	if total != 25.50 {
		t.Errorf("GetTicketInfo().Total = %.2f, want 25.50", total)
	}
}

func TestGetTicketInfo_InvalidDateFormat(t *testing.T) {
	msg := &gmail.Message{
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{
				{Name: "From", Value: "sender@example.com"},
				{Name: "To", Value: "recipient@example.com"},
				{Name: "Date", Value: "Mon, 15 Jun 2024 10:00:00 +0000"},
				{Name: "Subject", Value: "TIENDA MERCADONA INVALID_DATE 25.50"}, // wrong date format
			},
		},
	}

	_, _, err := GetTicketInfo(msg)
	if err == nil {
		t.Fatal("GetTicketInfo(invalid date format) should return error")
	}
}

// ---------------------------------------------------------------------------
// Tests for BestMatch
// ---------------------------------------------------------------------------

func TestBestMatch_ExactMatch(t *testing.T) {
	items := StoreItems{
		"Apple":  {Price: 1.50},
		"Bread":  {Price: 2.00},
		"Milk":   {Price: 0.99},
	}

	match, found := BestMatch("Apple", items, 0.9)
	if !found {
		t.Fatal("BestMatch(exact) should find a match")
	}
	if match.Name != "Apple" {
		t.Errorf("BestMatch(exact).Name = %q, want \"Apple\"", match.Name)
	}
	if match.Score < 0.9 {
		t.Errorf("BestMatch(exact).Score = %.4f, want >= 0.9", match.Score)
	}
}

func TestBestMatch_FuzzyMatch(t *testing.T) {
	items := StoreItems{
		"Apple": {Price: 1.50},
	}

	match, found := BestMatch("Appl", items, 0.6)
	if !found {
		t.Fatal("BestMatch(fuzzy) should find a match")
	}
	if match.Name != "Apple" {
		t.Errorf("BestMatch(fuzzy).Name = %q, want \"Apple\"", match.Name)
	}
}

func TestBestMatch_NoMatchBelowThreshold(t *testing.T) {
	items := StoreItems{
		"Apple": {Price: 1.50},
	}

	_, found := BestMatch("xyzrandom", items, 0.99)
	if found {
		t.Error("BestMatch(no match) should not find a match with high threshold")
	}
}

func TestBestMatch_EmptyStoreItems(t *testing.T) {
	items := StoreItems{}

	match, found := BestMatch("Apple", items, 0.9)
	if found {
		t.Error("BestMatch(empty store) should not find a match")
	}
	if match.Name != "" {
		t.Errorf("BestMatch(empty store).Name = %q, want \"\"", match.Name)
	}
}

func TestBestMatch_BestOfMultiple(t *testing.T) {
	items := StoreItems{
		"Apple":  {Price: 1.50},
		"Banana": {Price: 0.80},
	}

	match, found := BestMatch("Appl", items, 0.6)
	if !found {
		t.Fatal("BestMatch(best of multiple) should find a match")
	}
	if match.Name != "Apple" {
		t.Errorf("BestMatch(best of multiple).Name = %q, want \"Apple\"", match.Name)
	}
}

// ---------------------------------------------------------------------------
// Tests for BestMatchFromStrings
// ---------------------------------------------------------------------------

func TestBestMatchFromStrings_ExactMatch(t *testing.T) {
	names := []string{"Apple", "Bread", "Milk"}

	match, found := BestMatchFromStrings("Apple", names, 0.9)
	if !found {
		t.Fatal("BestMatchFromStrings(exact) should find a match")
	}
	if match.Name != "Apple" {
		t.Errorf("BestMatchFromStrings(exact).Name = %q, want \"Apple\"", match.Name)
	}
}

func TestBestMatchFromStrings_FuzzyMatch(t *testing.T) {
	names := []string{"Apple", "Bread", "Milk"}

	match, found := BestMatchFromStrings("Appl", names, 0.6)
	if !found {
		t.Fatal("BestMatchFromStrings(fuzzy) should find a match")
	}
	if match.Name != "Apple" {
		t.Errorf("BestMatchFromStrings(fuzzy).Name = %q, want \"Apple\"", match.Name)
	}
}

func TestBestMatchFromStrings_NoMatchBelowThreshold(t *testing.T) {
	names := []string{"Apple", "Bread", "Milk"}

	_, found := BestMatchFromStrings("xyzrandom", names, 0.99)
	if found {
		t.Error("BestMatchFromStrings(no match) should not find a match with high threshold")
	}
}

func TestBestMatchFromStrings_EmptyNames(t *testing.T) {
	names := []string{}

	match, found := BestMatchFromStrings("Apple", names, 0.9)
	if found {
		t.Error("BestMatchFromStrings(empty names) should not find a match")
	}
	if match.Name != "" {
		t.Errorf("BestMatchFromStrings(empty names).Name = %q, want \"\"", match.Name)
	}
}

func TestBestMatchFromStrings_BestOfMultiple(t *testing.T) {
	names := []string{"Apple", "Banana", "Cherry"}

	match, found := BestMatchFromStrings("Appl", names, 0.6)
	if !found {
		t.Fatal("BestMatchFromStrings(best of multiple) should find a match")
	}
	if match.Name != "Apple" {
		t.Errorf("BestMatchFromStrings(best of multiple).Name = %q, want \"Apple\"", match.Name)
	}
}

func TestBestMatchFromStrings_SingleName(t *testing.T) {
	names := []string{"Apple"}

	match, found := BestMatchFromStrings("Appl", names, 0.6)
	if !found {
		t.Fatal("BestMatchFromStrings(single name) should find a match")
	}
	if match.Name != "Apple" {
		t.Errorf("BestMatchFromStrings(single name).Name = %q, want \"Apple\"", match.Name)
	}
}

func TestBestMatchFromStrings_DuplicateNames(t *testing.T) {
	names := []string{"Apple", "Apple", "Bread"}

	match, found := BestMatchFromStrings("Apple", names, 0.9)
	if !found {
		t.Fatal("BestMatchFromStrings(duplicates) should find a match")
	}
	if match.Name != "Apple" {
		t.Errorf("BestMatchFromStrings(duplicates).Name = %q, want \"Apple\"", match.Name)
	}
}
