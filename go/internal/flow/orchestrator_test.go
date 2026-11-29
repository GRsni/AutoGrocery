package flow

import (
	"testing"
)

// ---------------------------------------------------------------------------
// Tests for StoreItems.ToNameList and ToPriceList
// ---------------------------------------------------------------------------

func TestStoreItems_ToNameList(t *testing.T) {
	items := StoreItems{
		"Apple":  {Price: 1.50},
		"Bread":  {Price: 2.00},
		"Milk":   {Price: 1.20},
	}
	names := items.ToNameList()
	if len(names) != 3 {
		t.Errorf("ToNameList() returned %d names, want 3", len(names))
	}
	// Check that all expected names are present (order may vary)
	expected := map[string]bool{"Apple": false, "Bread": false, "Milk": false}
	for _, name := range names {
		if _, ok := expected[name]; ok {
			expected[name] = true
		}
	}
	for name, found := range expected {
		if !found {
			t.Errorf("ToNameList() missing %q", name)
		}
	}
}

func TestStoreItems_ToPriceList(t *testing.T) {
	items := StoreItems{
		"Apple": {Price: 1.50},
		"Bread": {Price: 2.00},
	}
	prices := items.ToPriceList()
	if len(prices) != 2 {
		t.Errorf("ToPriceList() returned %d prices, want 2", len(prices))
	}
	// Check that both expected prices are present (order may vary)
	found150 := false
	found200 := false
	for _, p := range prices {
		if p == 1.50 {
			found150 = true
		}
		if p == 2.00 {
			found200 = true
		}
	}
	if !found150 {
		t.Error("ToPriceList() missing price 1.50")
	}
	if !found200 {
		t.Error("ToPriceList() missing price 2.00")
	}
}

func TestStoreItems_ToNameList_Empty(t *testing.T) {
	items := StoreItems{}
	names := items.ToNameList()
	if len(names) != 0 {
		t.Errorf("ToNameList(empty) returned %d names, want 0", len(names))
	}
}

// ---------------------------------------------------------------------------
// Tests for BestMatch
// ---------------------------------------------------------------------------

func TestBestMatch_ExactMatch(t *testing.T) {
	items := StoreItems{
		"Apple":    {Price: 1.50},
		"Bread":    {Price: 2.00},
		"Milk":     {Price: 1.20},
	}
	match, found := BestMatch("Apple", items, 0.9)
	if !found {
		t.Error("BestMatch(\"Apple\") did not find a match")
	}
	if match.Name != "Apple" {
		t.Errorf("BestMatch(\"Apple\") = %q, want \"Apple\"", match.Name)
	}
	if match.Score < 0.9 {
		t.Errorf("BestMatch(\"Apple\") score = %.2f, want >= 0.9", match.Score)
	}
}

func TestBestMatch_Typo(t *testing.T) {
	items := StoreItems{
		"Apple":   {Price: 1.50},
		"Bread":   {Price: 2.00},
		"Milk":    {Price: 1.20},
	}
	match, found := BestMatch("Appl", items, 0.7)
	if !found {
		t.Error("BestMatch(\"Appl\") did not find a match for typo at threshold 0.7")
	}
	if match.Name != "Apple" {
		t.Errorf("BestMatch(\"Appl\") = %q, want \"Apple\"", match.Name)
	}
}

func TestBestMatch_NoMatchBelowThreshold(t *testing.T) {
	items := StoreItems{
		"Apple": {Price: 1.50},
	}
	_, found := BestMatch("CompletelyUnrelatedItemXYZ", items, 0.9)
	if found {
		t.Error("BestMatch(\"CompletelyUnrelatedItemXYZ\") should not find a match below threshold")
	}
}

func TestBestMatch_HighestScoreWins(t *testing.T) {
	items := StoreItems{
		"Apple":   {Price: 1.50},
		"Apricot": {Price: 3.00},
	}
	match, found := BestMatch("Appl", items, 0.5)
	if !found {
		t.Error("BestMatch(\"Appl\") did not find a match")
	}
	if match.Name != "Apple" {
		t.Errorf("BestMatch(\"Appl\") = %q, want \"Apple\" (closer match)", match.Name)
	}
}

// ---------------------------------------------------------------------------
// Tests for BestMatchFromStrings
// ---------------------------------------------------------------------------

func TestBestMatchFromStrings_ExactMatch(t *testing.T) {
	names := []string{"ALCAMPO", "MERCADONA", "DIA"}
	match, found := BestMatchFromStrings("ALCAMPO", names, 0.9)
	if !found {
		t.Error("BestMatchFromStrings(\"ALCAMPO\") did not find a match")
	}
	if match.Name != "ALCAMPO" {
		t.Errorf("BestMatchFromStrings(\"ALCAMPO\") = %q, want \"ALCAMPO\"", match.Name)
	}
}

func TestBestMatchFromStrings_Typo(t *testing.T) {
	names := []string{"ALCAMPO", "MERCADONA", "DIA"}
	match, found := BestMatchFromStrings("ALCAMPOO", names, 0.7)
	if !found {
		t.Error("BestMatchFromStrings(\"ALCAMPOO\") did not find a match for typo at threshold 0.7")
	}
	if match.Name != "ALCAMPO" {
		t.Errorf("BestMatchFromStrings(\"ALCAMPOO\") = %q, want \"ALCAMPO\"", match.Name)
	}
}

func TestBestMatchFromStrings_NoMatch(t *testing.T) {
	names := []string{"ALCAMPO", "MERCADONA", "DIA"}
	_, found := BestMatchFromStrings("XyZNonExistentStore", names, 0.9)
	if found {
		t.Error("BestMatchFromStrings(\"XyZNonExistentStore\") should not find a match")
	}
}

func TestBestMatchFromStrings_EmptyNames(t *testing.T) {
	names := []string{}
	_, found := BestMatchFromStrings("ALCAMPO", names, 0.9)
	if found {
		t.Error("BestMatchFromStrings with empty names should not find a match")
	}
}
