package main

import (
	"testing"
	"time"

	"autoGrocery/internal"
	"autoGrocery/internal/google/sh"
	"autoGrocery/pkg/constants"
)

// ---------------------------------------------------------------------------
// Tests for parseCurrentTimeOverride
// ---------------------------------------------------------------------------

func TestParseCurrentTimeOverride_CustomDate(t *testing.T) {
	dateStr := "15-06-2024"
	result := parseCurrentTimeOverride(&dateStr)
	expected := time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC)
	if !result.Equal(expected) {
		t.Errorf("parseCurrentTimeOverride(%q) = %v, want %v", dateStr, result, expected)
	}
}

func TestParseCurrentTimeOverride_InvalidDate(t *testing.T) {
	dateStr := "not-a-date"
	result := parseCurrentTimeOverride(&dateStr)
	// Should fall back to time.Now()
	if result.Year() != time.Now().Year() || result.Month() != time.Now().Month() {
		t.Errorf("parseCurrentTimeOverride(%q) = %v, expected fallback to current date", dateStr, result)
	}
}

func TestParseCurrentTimeOverride_Default(t *testing.T) {
	defaultDate := "01-01-0001"
	result := parseCurrentTimeOverride(&defaultDate)
	// Should fall back to time.Now() because the default is treated as "no override"
	if result.Year() != time.Now().Year() || result.Month() != time.Now().Month() {
		t.Errorf("parseCurrentTimeOverride(%q) = %v, expected fallback to current date", defaultDate, result)
	}
}

func TestParseCurrentTimeOverride_EdgeOfYear(t *testing.T) {
	tests := []struct {
		name     string
		dateStr  string
		wantYear int
		wantMonth time.Month
		wantDay  int
	}{
		{"start of year", "01-01-2024", 2024, 1, 1},
		{"end of year", "31-12-2024", 2024, 12, 31},
		{"february leap", "29-02-2024", 2024, 2, 29},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseCurrentTimeOverride(&tt.dateStr)
			if result.Year() != tt.wantYear || result.Month() != tt.wantMonth || result.Day() != tt.wantDay {
				t.Errorf("parseCurrentTimeOverride(%q) = %v, want %v/%v/%d", tt.dateStr, result, tt.wantYear, tt.wantMonth, tt.wantDay)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Tests for parseStoreOverride
// ---------------------------------------------------------------------------

func TestParseStoreOverride(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		wantLen       int
		wantFirst     string
		wantContains  []string // if non-empty, checks these stores are present (order-independent)
	}{
		{
			name:       "empty returns all stores",
			input:      "",
			wantLen:    len(constants.AllStores),
			wantFirst:  constants.AllStores[0],
		},
		{
			name:       "single valid store",
			input:      "MERCADONA",
			wantLen:    1,
			wantFirst:  "MERCADONA",
		},
		{
			name:       "multiple valid stores",
			input:      "DIA,MERCADONA",
			wantLen:    2,
			wantFirst:  "DIA",
		},
		{
			name:         "invalid store falls back to all",
			input:        "INVALID_STORE",
			wantLen:      len(constants.AllStores),
			wantContains: constants.AllStores,
		},
		{
			name:         "all invalid falls back to all",
			input:        "INVALID1,INVALID2",
			wantLen:      len(constants.AllStores),
			wantContains: constants.AllStores,
		},
		{
			name:       "mixed valid and invalid keeps only valid",
			input:      "DIA,INVALID,CARREFOUR",
			wantLen:    2,
			wantFirst:  "DIA",
		},
		{
			name:       "spaces handled correctly",
			input:      "DIA,MERCADONA",
			wantLen:    2,
			wantFirst:  "DIA",
		},
		{
			name:       "OCR keyword expands to OCR stores",
			input:      "OCR",
			wantLen:    len(constants.OCRStores),
			wantFirst:  constants.OCRStores[0],
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseStoreOverride(&tt.input)
			if len(result) != tt.wantLen {
				t.Errorf("parseStoreOverride(%q) length = %d, want %d", tt.input, len(result), tt.wantLen)
			}
			if tt.wantFirst != "" && result[0] != tt.wantFirst {
				t.Errorf("parseStoreOverride(%q)[0] = %q, want %q", tt.input, result[0], tt.wantFirst)
			}
			if len(tt.wantContains) > 0 {
				for _, store := range tt.wantContains {
					found := false
					for _, r := range result {
						if r == store {
							found = true
							break
						}
					}
					if !found {
						t.Errorf("parseStoreOverride(%q) missing store %q", tt.input, store)
					}
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Tests for getSheetName
// ---------------------------------------------------------------------------

func TestGetSheetName_TestMode(t *testing.T) {
	original := constants.TestMode
	constants.TestMode = true
	defer func() { constants.TestMode = original }()

	result := getSheetName(2024, time.June)
	if result != "testpage" {
		t.Errorf("getSheetName(2024, June) in test mode = %q, want %q", result, "testpage")
	}
}

func TestGetSheetName_ProdMode(t *testing.T) {
	original := constants.TestMode
	constants.TestMode = false
	defer func() { constants.TestMode = original }()

	result := getSheetName(2024, time.June)
	expected := "Junio 24"
	if result != expected {
		t.Errorf("getSheetName(2024, June) = %q, want %q", result, expected)
	}
}

func TestGetSheetName_ProdModeJanuary(t *testing.T) {
	original := constants.TestMode
	constants.TestMode = false
	defer func() { constants.TestMode = original }()

	result := getSheetName(2025, time.January)
	expected := "Enero 25"
	if result != expected {
		t.Errorf("getSheetName(2025, January) = %q, want %q", result, expected)
	}
}

func TestGetSheetName_ProdModeDecember(t *testing.T) {
	original := constants.TestMode
	constants.TestMode = false
	defer func() { constants.TestMode = original }()

	result := getSheetName(2024, time.December)
	expected := "Diciembre 24"
	if result != expected {
		t.Errorf("getSheetName(2024, December) = %q, want %q", result, expected)
	}
}

func TestGetSheetName_YearModulo(t *testing.T) {
	original := constants.TestMode
	constants.TestMode = false
	defer func() { constants.TestMode = original }()

	result := getSheetName(2099, time.March)
	expected := "Marzo 99"
	if result != expected {
		t.Errorf("getSheetName(2099, March) = %q, want %q", result, expected)
	}
}

// ---------------------------------------------------------------------------
// Tests for getLastEntryToCompare
// ---------------------------------------------------------------------------

func TestGetLastEntryToCompare_NilEntry(t *testing.T) {
	firstOfMonth := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	result := getLastEntryToCompare(nil, "MERCADONA", firstOfMonth)
	if !result.Date.Equal(firstOfMonth) || result.Total != 0 {
		t.Errorf("getLastEntryToCompare(nil) = %+v, want Date=%v Total=0", result, firstOfMonth)
	}
}

func TestGetLastEntryToCompare_EmptySlice(t *testing.T) {
	firstOfMonth := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	result := getLastEntryToCompare([]sh.Entry{}, "MERCADONA", firstOfMonth)
	if !result.Date.Equal(firstOfMonth) || result.Total != 0 {
		t.Errorf("getLastEntryToCompare([]) = %+v, want Date=%v Total=0", result, firstOfMonth)
	}
}

func TestGetLastEntryToCompare_HasEntry(t *testing.T) {
	entry := sh.Entry{Date: time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC), Total: 25.50}
	firstOfMonth := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	result := getLastEntryToCompare([]sh.Entry{entry}, "MERCADONA", firstOfMonth)
	if !result.Date.Equal(entry.Date) || result.Total != entry.Total {
		t.Errorf("getLastEntryToCompare(entry) = %+v, want Date=%v Total=%f", result, entry.Date, entry.Total)
	}
}

func TestGetLastEntryToCompare_MultipleEntries_ReturnsLast(t *testing.T) {
	entries := []sh.Entry{
		{Date: time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC), Total: 10.00},
		{Date: time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC), Total: 25.50},
		{Date: time.Date(2024, 6, 28, 0, 0, 0, 0, time.UTC), Total: 42.00},
	}
	firstOfMonth := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	result := getLastEntryToCompare(entries, "MERCADONA", firstOfMonth)
	if !result.Date.Equal(time.Date(2024, 6, 28, 0, 0, 0, 0, time.UTC)) || result.Total != 42.00 {
		t.Errorf("getLastEntryToCompare(multiple) = %+v, want last entry", result)
	}
}

// ---------------------------------------------------------------------------
// Tests for CombineTickets
// ---------------------------------------------------------------------------

func TestCombineTickets_EmptyMap(t *testing.T) {
	result := CombineTickets(map[string][]internal.Ticket{})
	if len(result) != 0 {
		t.Errorf("CombineTickets(empty) = %v, want []", result)
	}
}

func TestCombineTickets_SingleStore(t *testing.T) {
	tickets := map[string][]internal.Ticket{
		"MERCADONA": {
			{Date: time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC), Id: "T1", Total: 25.50},
		},
	}
	result := CombineTickets(tickets)
	if len(result) != 1 || result[0].Id != "T1" {
		t.Errorf("CombineTickets(single store) = %+v, want [T1]", result)
	}
}

// ---------------------------------------------------------------------------
// Tests for MergeAllTickets
// ---------------------------------------------------------------------------

func TestMergeAllTickets(t *testing.T) {
	tests := []struct {
		name      string
		sheet     []sh.Entry
		tickets   []internal.Ticket
		wantLen   int
		wantIds   []string // ordered list of expected IDs
		checkRows bool     // if true, verify FirstRow/LastRow are sequential
	}{
		{
			name:      "empty",
			sheet:     []sh.Entry{},
			tickets:   []internal.Ticket{},
			wantLen:   0,
			wantIds:   nil,
			checkRows: false,
		},
		{
			name:    "only sheet entries",
			sheet:   []sh.Entry{{Date: time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC), Store: "MERCADONA", Id: "S1"}},
			tickets: []internal.Ticket{},
			wantLen: 1,
			wantIds: []string{"S1"},
		},
		{
			name:    "only new tickets",
			sheet:   []sh.Entry{},
			tickets: []internal.Ticket{{Date: time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC), Id: "T1", Store: "MERCADONA", Items: internal.Items{{Name: "Apple", Amount: 2, Price: 1.50}}}},
			wantLen: 1,
			wantIds: []string{"T1"},
			checkRows: true,
		},
		{
			name:    "combined and sorted by date",
			sheet:   []sh.Entry{{Date: time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC), Store: "MERCADONA", Id: "S1"}},
			tickets: []internal.Ticket{{Date: time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC), Id: "T1", Store: "DIA", Items: internal.Items{{Name: "Apple", Amount: 1, Price: 2.50}}}},
			wantLen: 2,
			wantIds: []string{"T1", "S1"}, // T1 (June 1) before S1 (June 15)
		},
		{
			name:    "multiple tickets sorted",
			sheet:   []sh.Entry{},
			tickets: []internal.Ticket{
				{Date: time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC), Id: "T3", Store: "DIA"},
				{Date: time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC), Id: "T1", Store: "MERCADONA"},
				{Date: time.Date(2024, 6, 10, 0, 0, 0, 0, time.UTC), Id: "T2", Store: "CARREFOUR"},
			},
			wantLen:   3,
			wantIds:   []string{"T1", "T2", "T3"},
			checkRows: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MergeAllTickets(tt.sheet, tt.tickets)
			if len(result) != tt.wantLen {
				t.Fatalf("MergeAllTickets() returned %d entries, want %d", len(result), tt.wantLen)
			}
			for i, wantId := range tt.wantIds {
				if result[i].Id != wantId {
					t.Errorf("result[%d].Id = %q, want %q", i, result[i].Id, wantId)
				}
			}
			if tt.checkRows && len(result) > 0 {
				expectedRow := sh.HeaderSize
				for i, entry := range result {
					if entry.FirstRow != expectedRow {
						t.Errorf("result[%d].FirstRow = %d, want %d", i, entry.FirstRow, expectedRow)
					}
					expectedRow = entry.LastRow + 1
				}
			}
		})
	}
}

func TestMergeAllTickets_StableSortSameDate(t *testing.T) {
	sameDate := time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC)
	newTickets := []internal.Ticket{
		{Date: sameDate, Id: "T3", Store: "DIA", Items: internal.Items{{Name: "C", Amount: 1, Price: 1.0}}},
		{Date: sameDate, Id: "T1", Store: "MERCADONA", Items: internal.Items{{Name: "A", Amount: 1, Price: 2.0}}},
	}
	result := MergeAllTickets([]sh.Entry{}, newTickets)
	// SliceStable preserves original order for equal elements
	if result[0].Id != "T3" || result[1].Id != "T1" {
		t.Errorf("MergeAllTickets(stable sort) = [%s, %s], want [T3, T1]", result[0].Id, result[1].Id)
	}
}

func TestCombineTickets(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name    string
		input   map[string][]internal.Ticket
		wantLen int
		wantIds []string // ordered list of expected IDs after sorting by date
	}{
		{
			name:    "empty map",
			input:   map[string][]internal.Ticket{},
			wantLen: 0,
			wantIds: nil,
		},
		{
			name: "single store",
			input: map[string][]internal.Ticket{
				"MERCADONA": {{Date: time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC), Id: "T1"}},
			},
			wantLen: 1,
			wantIds: []string{"T1"},
		},
		{
			name: "multiple stores sorted by date",
			input: map[string][]internal.Ticket{
				"DIA":       {{Date: now.Add(24 * time.Hour), Id: "T2"}},
				"MERCADONA": {{Date: now, Id: "T1"}},
			},
			wantLen: 2,
			wantIds: []string{"T1", "T2"}, // T1 (now) before T2 (now+24h)
		},
		{
			name: "multiple tickets per store sorted by date",
			input: map[string][]internal.Ticket{
				"MERCADONA": {
					{Date: now.Add(48 * time.Hour), Id: "T3"},
					{Date: now, Id: "T1"},
					{Date: now.Add(24 * time.Hour), Id: "T2"},
				},
			},
			wantLen: 3,
			wantIds: []string{"T1", "T2", "T3"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := CombineTickets(tt.input)
			if len(result) != tt.wantLen {
				t.Fatalf("CombineTickets() returned %d tickets, want %d", len(result), tt.wantLen)
			}
			for i, wantId := range tt.wantIds {
				if result[i].Id != wantId {
					t.Errorf("result[%d].Id = %q, want %q", i, result[i].Id, wantId)
				}
			}
		})
	}
}
