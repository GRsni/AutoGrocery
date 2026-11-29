package ocr

import (
	"testing"
)

// ---------------------------------------------------------------------------
// Tests for condenseText
// ---------------------------------------------------------------------------

func TestCondenseText_SingleLine(t *testing.T) {
	raw := OCRResponse{
		Text:       "ALCAMPO Ticket",
		Confidence: 0.95,
		Lines: []OCRLine{
			{Text: "ALCAMPO", Confidence: 0.95, BoundingBox: [][]int{{0, 0}, {100, 20}}},
		},
	}
	result := condenseText(raw)
	if result.Text != "ALCAMPO Ticket" {
		t.Errorf("condenseText().Text = %q, want \"ALCAMPO Ticket\"", result.Text)
	}
	if len(result.Lines) != 1 {
		t.Errorf("condenseText() returned %d lines, want 1", len(result.Lines))
	}
	// Single line is not normalized (no combining needed), text stays as-is
	if result.Lines[0].Text != "ALCAMPO" {
		t.Errorf("condenseText().Lines[0].Text = %q, want \"ALCAMPO\"", result.Lines[0].Text)
	}
}

func TestCondenseText_MultipleSameLine(t *testing.T) {
	raw := OCRResponse{
		Text:       "ALCAMPO\n1.50 Apple\n2.00 Bread",
		Confidence: 0.90,
		Lines: []OCRLine{
			// BoundingBox has 4 corners: TL, TR, BR, BL
			{Text: "1.50", Confidence: 0.95, BoundingBox: [][]int{{0, 0}, {50, 0}, {50, 20}, {0, 20}}},
			{Text: "Apple", Confidence: 0.90, BoundingBox: [][]int{{60, 0}, {120, 0}, {120, 20}, {60, 20}}}, // same Y as above
			{Text: "2.00", Confidence: 0.85, BoundingBox: [][]int{{0, 30}, {50, 30}, {50, 50}, {0, 50}}},    // different Y
			{Text: "Bread", Confidence: 0.80, BoundingBox: [][]int{{60, 30}, {120, 30}, {120, 50}, {60, 50}}}, // different Y
		},
	}
	result := condenseText(raw)
	if len(result.Lines) != 2 {
		t.Errorf("condenseText() returned %d lines, want 2", len(result.Lines))
	}
	// Normalize: uppercase + dots become spaces + collapse whitespace
	// "1.50 Apple" → "1 50 APPLE"
	if result.Lines[0].Text != "1 50 APPLE" {
		t.Errorf("condenseText().Lines[0].Text = %q, want \"1 50 APPLE\"", result.Lines[0].Text)
	}
	// "2.00 Bread" → "2 00 BREAD"
	if result.Lines[1].Text != "2 00 BREAD" {
		t.Errorf("condenseText().Lines[1].Text = %q, want \"2 00 BREAD\"", result.Lines[1].Text)
	}
}

func TestCondenseText_EmptyLines(t *testing.T) {
	raw := OCRResponse{
		Text:       "Empty",
		Confidence: 0.90,
		Lines:      []OCRLine{},
	}
	result := condenseText(raw)
	if len(result.Lines) != 0 {
		t.Errorf("condenseText(empty) returned %d lines, want 0", len(result.Lines))
	}
	if result.Text != "Empty" {
		t.Errorf("condenseText().Text = %q, want \"Empty\"", result.Text)
	}
}

func TestCondenseText_PreservesError(t *testing.T) {
	raw := OCRResponse{
		Error: "some error occurred",
		Lines: []OCRLine{},
	}
	result := condenseText(raw)
	if result.Error != "some error occurred" {
		t.Errorf("condenseText().Error = %q, want \"some error occurred\"", result.Error)
	}
}

func TestCondenseText_SingleWordLines(t *testing.T) {
	raw := OCRResponse{
		Text:       "A\nB\nC",
		Confidence: 0.85,
		Lines: []OCRLine{
			{Text: "A", Confidence: 0.90, BoundingBox: [][]int{{0, 0}, {10, 0}, {10, 20}, {0, 20}}},
			{Text: "B", Confidence: 0.85, BoundingBox: [][]int{{20, 0}, {30, 0}, {30, 20}, {20, 20}}}, // same Y as A
			{Text: "C", Confidence: 0.80, BoundingBox: [][]int{{0, 40}, {10, 40}, {10, 60}, {0, 60}}}, // different Y
		},
	}
	result := condenseText(raw)
	if len(result.Lines) != 2 {
		t.Fatalf("condenseText() returned %d lines, want 2", len(result.Lines))
	}
	// Normalize: uppercase + collapse whitespace
	// "a b" → "A B"
	if result.Lines[0].Text != "A B" {
		t.Errorf("condenseText().Lines[0].Text = %q, want \"A B\"", result.Lines[0].Text)
	}
	if result.Lines[1].Text != "C" {
		t.Errorf("condenseText().Lines[1].Text = %q, want \"C\"", result.Lines[1].Text)
	}
}
