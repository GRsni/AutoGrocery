package ocrstore

import (
	"autoGrocery/internal"
	"autoGrocery/internal/flow/types"
	"autoGrocery/internal/google/gm"
	"autoGrocery/internal/google/sh"
	"autoGrocery/internal/ocr"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"google.golang.org/api/gmail/v1"
)

// The tests below use a fake store spec ("FAKESTORE") to exercise the shared
// envelope logic: dedup, exclusion, date guard, missing attachment, OCR
// errors, header validation, parse errors and total mismatches. Store-specific
// parsing lives in each store's own package and is tested there.

const fakeItemPrice = 1.00

// fakeSpec returns a pipeline spec whose parser produces one item per line
// (Amount 1, Price 1.00) until a "PAGAR" end marker. A line reading "ERROR"
// makes the parser fail. Validate accepts any response whose first line
// starts with FAKESTORE.
func fakeSpec(excludedIds []string) Spec {
	return Spec{
		StoreName:        "FAKESTORE",
		GmailLabelId:     "Label_FAKE",
		TicketHeaderRows: 1,
		ExcludedIDs:      func(internal.Excluded) []string { return excludedIds },
		Validate: func(text *ocr.OCRResponse) bool {
			return text != nil && len(text.Lines) > 0 && strings.HasPrefix(text.Lines[0].Text, "FAKESTORE")
		},
		ParseItems: fakeParseItems,
	}
}

func fakeParseItems(lines []ocr.OCRLine, knownItems types.StoreItems, subjectTotal float64) (internal.Items, error) {
	var items internal.Items
	for _, line := range lines[1:] { // skip the single header row
		if line.Text == "PAGAR" {
			break
		}
		if line.Text == "ERROR" {
			return nil, errors.New("fake parse failure")
		}
		items = append(items, internal.Item{Name: line.Text, Amount: 1, Price: fakeItemPrice, Total: fakeItemPrice})
	}
	return items, nil
}

// receiptMessage builds a gmail message with a Subject header and, when
// withAttachment is true, the text+PDF part pair ticket emails carry
// (GetTicketAttachmentPart requires Parts[1] with an AttachmentId).
func receiptMessage(id, subject string, withAttachment bool) *gmail.Message {
	m := &gmail.Message{
		Id: id,
		Payload: &gmail.MessagePart{
			Headers: []*gmail.MessagePartHeader{{Name: "Subject", Value: subject}},
		},
	}
	if withAttachment {
		m.Payload.Parts = []*gmail.MessagePart{
			{Body: &gmail.MessagePartBody{}},
			{Body: &gmail.MessagePartBody{AttachmentId: "att-" + id}},
		}
	}
	return m
}

// ocrFake holds canned Gmail/OCR responses and records what the pipeline
// called, so tests can assert on label wiring and skip behavior.
type ocrFake struct {
	messages   []*gmail.Message
	attachment []byte
	response   *ocr.OCRResponse
	err        error

	labelUsed string
	ocrCalls  int
}

// install swaps the pipeline's I/O seams for this fake and restores them
// after the test.
func (f *ocrFake) install(t *testing.T) {
	t.Helper()
	origMessages, origAttachment, origOCR := fetchMessagesFromLabel, fetchAttachment, readTicketText
	fetchMessagesFromLabel = func(ctx context.Context, manager gm.Manager, labelID string) []*gmail.Message {
		f.labelUsed = labelID
		return f.messages
	}
	fetchAttachment = func(ctx context.Context, manager gm.Manager, messageID, attachmentID string) []byte {
		return f.attachment
	}
	readTicketText = func(client *http.Client, data []byte) (*ocr.OCRResponse, error) {
		f.ocrCalls++
		if f.err != nil {
			return nil, f.err
		}
		return f.response, nil
	}
	t.Cleanup(func() {
		fetchMessagesFromLabel = origMessages
		fetchAttachment = origAttachment
		readTicketText = origOCR
	})
}

// validOcrResponse returns a FAKESTORE ticket with itemCount items + end marker.
func validOcrResponse(itemCount int) *ocr.OCRResponse {
	lines := []ocr.OCRLine{{Text: "FAKESTORE TICKET"}}
	for i := 0; i < itemCount; i++ {
		lines = append(lines, ocr.OCRLine{Text: "ITEM"})
	}
	lines = append(lines, ocr.OCRLine{Text: "PAGAR"})
	return &ocr.OCRResponse{Lines: lines}
}

// seedEntries returns existing entries anchored at firstOfMonth, matching
// what sh.GetAllEntriesForStore produces for a store with no tickets.
func seedEntries() sh.Entries {
	return sh.Entries{
		{Id: "FAKE", Date: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Total: 0},
	}
}

func runPipeline(t *testing.T, fake *ocrFake, spec Spec, existing sh.Entries, excluded internal.Excluded) []internal.Ticket {
	t.Helper()
	fake.install(t)
	return GetTicketList(t.Context(), gm.Manager{}, nil, existing, excluded, spec, types.StoreItems{})
}

// ---------------------------------------------------------------------------
// Happy path + spec wiring
// ---------------------------------------------------------------------------

func TestGetTicketList_HappyPath(t *testing.T) {
	// Subject parts: parts[2] = date (02/01/06), parts[3] = total.
	fake := &ocrFake{
		messages:   []*gmail.Message{receiptMessage("msg1", "COMPRA 0001 05/12/26 3.00", true)},
		response:   validOcrResponse(3),
		attachment: []byte("fake-pdf"),
	}

	tickets := runPipeline(t, fake, fakeSpec(nil), seedEntries(), internal.Excluded{})

	if len(tickets) != 1 {
		t.Fatalf("got %d tickets, want 1", len(tickets))
	}
	ticket := tickets[0]
	if ticket.Store != "FAKESTORE" {
		t.Errorf("ticket.Store = %q, want %q (must come from the spec)", ticket.Store, "FAKESTORE")
	}
	if want := "2026-12-05-3"; ticket.Id != want {
		t.Errorf("ticket.Id = %q, want %q", ticket.Id, want)
	}
	if ticket.Total != 3.00 {
		t.Errorf("ticket.Total = %v, want 3.00", ticket.Total)
	}
	if !ticket.Date.Equal(time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("ticket.Date = %v, want 2026-12-05", ticket.Date)
	}
	if len(ticket.Items) != 3 {
		t.Errorf("ticket has %d items, want 3", len(ticket.Items))
	}
	// The pipeline must fetch messages from the label declared in the spec.
	if fake.labelUsed != "Label_FAKE" {
		t.Errorf("messages fetched from label %q, want %q", fake.labelUsed, "Label_FAKE")
	}
}

func TestGetTicketList_NoMessages(t *testing.T) {
	fake := &ocrFake{messages: []*gmail.Message{}}

	tickets := runPipeline(t, fake, fakeSpec(nil), seedEntries(), internal.Excluded{})

	if len(tickets) != 0 {
		t.Errorf("got %d tickets, want 0", len(tickets))
	}
	if fake.ocrCalls != 0 {
		t.Errorf("OCR called %d times, want 0", fake.ocrCalls)
	}
}

// ---------------------------------------------------------------------------
// Envelope branches: each one must skip the message without failing
// ---------------------------------------------------------------------------

func TestGetTicketList_BadSubjectSkipped(t *testing.T) {
	fake := &ocrFake{
		messages: []*gmail.Message{receiptMessage("msg1", "SHORT", true)},
		response: validOcrResponse(1),
	}

	tickets := runPipeline(t, fake, fakeSpec(nil), seedEntries(), internal.Excluded{})

	if len(tickets) != 0 {
		t.Errorf("got %d tickets, want 0", len(tickets))
	}
	if fake.ocrCalls != 0 {
		t.Errorf("OCR called %d times for unparseable subject, want 0", fake.ocrCalls)
	}
}

func TestGetTicketList_ExcludedIdSkipped(t *testing.T) {
	fake := &ocrFake{
		messages: []*gmail.Message{receiptMessage("msg1", "COMPRA 0001 05/12/26 3.00", true)},
		response: validOcrResponse(3),
	}
	spec := fakeSpec([]string{"2026-12-05-3"}) // the id the fake ticket gets

	tickets := runPipeline(t, fake, spec, seedEntries(), internal.Excluded{})

	if len(tickets) != 0 {
		t.Errorf("got %d tickets, want 0 (ticket must be excluded via spec.ExcludedIDs)", len(tickets))
	}
	if fake.ocrCalls != 0 {
		t.Errorf("OCR called %d times for excluded ticket, want 0", fake.ocrCalls)
	}
}

func TestGetTicketList_AlreadyStoredSkipped(t *testing.T) {
	fake := &ocrFake{
		messages: []*gmail.Message{receiptMessage("msg1", "COMPRA 0001 05/12/26 3.00", true)},
		response: validOcrResponse(3),
	}
	existing := sh.Entries{
		{Id: "FAKE", Date: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Total: 0},
		{Id: "2026-12-05-3", Date: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC), Total: 3},
	}

	tickets := runPipeline(t, fake, fakeSpec(nil), existing, internal.Excluded{})

	if len(tickets) != 0 {
		t.Errorf("got %d tickets, want 0 (ticket already stored)", len(tickets))
	}
	if fake.ocrCalls != 0 {
		t.Errorf("OCR called %d times for stored ticket, want 0", fake.ocrCalls)
	}
}

func TestGetTicketList_DateGuardStopsAtOlderTicket(t *testing.T) {
	fake := &ocrFake{
		messages: []*gmail.Message{
			receiptMessage("msg1", "COMPRA 0001 05/12/26 3.00", true), // newer than anchor: processed
			receiptMessage("msg2", "COMPRA 0002 03/12/26 2.00", true), // older than anchor: break
		},
		response: validOcrResponse(3),
	}
	existing := sh.Entries{
		{Id: "FAKE", Date: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC), Total: 0},
	}

	tickets := runPipeline(t, fake, fakeSpec(nil), existing, internal.Excluded{})

	if len(tickets) != 1 {
		t.Fatalf("got %d tickets, want 1 (newer ticket processed, older one stops the loop)", len(tickets))
	}
	if fake.ocrCalls != 1 {
		t.Errorf("OCR called %d times, want 1 (loop must break at the older ticket)", fake.ocrCalls)
	}
}

func TestGetTicketList_MissingAttachmentSkipped(t *testing.T) {
	fake := &ocrFake{
		messages: []*gmail.Message{receiptMessage("msg1", "COMPRA 0001 05/12/26 3.00", false)},
		response: validOcrResponse(1),
	}

	tickets := runPipeline(t, fake, fakeSpec(nil), seedEntries(), internal.Excluded{})

	if len(tickets) != 0 {
		t.Errorf("got %d tickets, want 0 (message without PDF attachment)", len(tickets))
	}
	if fake.ocrCalls != 0 {
		t.Errorf("OCR called %d times without an attachment, want 0", fake.ocrCalls)
	}
}

func TestGetTicketList_OcrErrorSkipped(t *testing.T) {
	fake := &ocrFake{
		messages:   []*gmail.Message{receiptMessage("msg1", "COMPRA 0001 05/12/26 3.00", true)},
		err:        errors.New("ocr service down"),
		attachment: []byte("fake-pdf"),
	}

	tickets := runPipeline(t, fake, fakeSpec(nil), seedEntries(), internal.Excluded{})

	if len(tickets) != 0 {
		t.Errorf("got %d tickets, want 0 (OCR error)", len(tickets))
	}
}

func TestGetTicketList_InvalidHeaderSkipped(t *testing.T) {
	fake := &ocrFake{
		messages:   []*gmail.Message{receiptMessage("msg1", "COMPRA 0001 05/12/26 3.00", true)},
		response:   &ocr.OCRResponse{Lines: []ocr.OCRLine{{Text: "MERCADONA TICKET"}}},
		attachment: []byte("fake-pdf"),
	}

	tickets := runPipeline(t, fake, fakeSpec(nil), seedEntries(), internal.Excluded{})

	if len(tickets) != 0 {
		t.Errorf("got %d tickets, want 0 (header validation failed)", len(tickets))
	}
}

func TestGetTicketList_ParseErrorSkipped(t *testing.T) {
	response := &ocr.OCRResponse{Lines: []ocr.OCRLine{
		{Text: "FAKESTORE TICKET"},
		{Text: "ERROR"},
	}}
	fake := &ocrFake{
		messages:   []*gmail.Message{receiptMessage("msg1", "COMPRA 0001 05/12/26 3.00", true)},
		response:   response,
		attachment: []byte("fake-pdf"),
	}

	tickets := runPipeline(t, fake, fakeSpec(nil), seedEntries(), internal.Excluded{})

	if len(tickets) != 0 {
		t.Errorf("got %d tickets, want 0 (parser error)", len(tickets))
	}
}

func TestGetTicketList_TotalMismatchDiscarded(t *testing.T) {
	// Parser produces 3 items (sum 3.00) but the subject says 9.99.
	fake := &ocrFake{
		messages:   []*gmail.Message{receiptMessage("msg1", "COMPRA 0001 05/12/26 9.99", true)},
		response:   validOcrResponse(3),
		attachment: []byte("fake-pdf"),
	}

	tickets := runPipeline(t, fake, fakeSpec(nil), seedEntries(), internal.Excluded{})

	if len(tickets) != 0 {
		t.Errorf("got %d tickets, want 0 (total mismatch)", len(tickets))
	}
}

func TestGetTicketList_MultipleMessagesMixed(t *testing.T) {
	fake := &ocrFake{
		messages: []*gmail.Message{
			receiptMessage("msg1", "COMPRA 0001 05/12/26 3.00", true),  // valid
			receiptMessage("msg2", "COMPRA 0002 06/12/26 1.00", false), // no attachment: skipped
			receiptMessage("msg3", "COMPRA 0003 07/12/26 3.00", true),  // valid
		},
		response:   validOcrResponse(3),
		attachment: []byte("fake-pdf"),
	}
	existing := sh.Entries{
		{Id: "FAKE", Date: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Total: 0},
	}
	spec := fakeSpec(nil)

	tickets := runPipeline(t, fake, spec, existing, internal.Excluded{})

	if len(tickets) != 2 {
		t.Fatalf("got %d tickets, want 2", len(tickets))
	}
	if tickets[0].Id != "2026-12-05-3" || tickets[1].Id != "2026-12-07-3" {
		t.Errorf("ticket ids = [%s %s], want [2026-12-05-3 2026-12-07-3]", tickets[0].Id, tickets[1].Id)
	}
}

// ---------------------------------------------------------------------------
// buildTicket (shared post-OCR steps; replaces the per-store getTicketDetails)
// ---------------------------------------------------------------------------

func TestBuildTicket_NilOCR(t *testing.T) {
	ticket := buildTicket(nil, types.StoreItems{}, "test-id", time.Now(), 3.00, fakeSpec(nil))
	if ticket != nil {
		t.Error("buildTicket() should return nil for nil OCR response")
	}
}

func TestBuildTicket_EmptyLines(t *testing.T) {
	ocrResp := &ocr.OCRResponse{Lines: []ocr.OCRLine{}}
	ticket := buildTicket(ocrResp, types.StoreItems{}, "test-id", time.Now(), 3.00, fakeSpec(nil))
	if ticket != nil {
		t.Error("buildTicket() should return nil for empty OCR lines")
	}
}

func TestBuildTicket_ParseError(t *testing.T) {
	ocrResp := &ocr.OCRResponse{Lines: []ocr.OCRLine{
		{Text: "FAKESTORE TICKET"},
		{Text: "ERROR"},
	}}
	ticket := buildTicket(ocrResp, types.StoreItems{}, "test-id", time.Now(), 3.00, fakeSpec(nil))
	if ticket != nil {
		t.Error("buildTicket() should return nil when the parser fails")
	}
}

func TestBuildTicket_TotalMismatch(t *testing.T) {
	ocrResp := validOcrResponse(3) // sum 3.00
	ticket := buildTicket(ocrResp, types.StoreItems{}, "test-id", time.Now(), 9.99, fakeSpec(nil))
	if ticket != nil {
		t.Error("buildTicket() should return nil when the item sum doesn't match the subject total")
	}
}

func TestBuildTicket_Success(t *testing.T) {
	date := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	ocrResp := validOcrResponse(3)

	ticket := buildTicket(ocrResp, types.StoreItems{}, "2026-12-05-3", date, 3.00, fakeSpec(nil))
	if ticket == nil {
		t.Fatal("buildTicket() returned nil for valid data")
	}
	if ticket.Store != "FAKESTORE" {
		t.Errorf("ticket.Store = %q, want %q", ticket.Store, "FAKESTORE")
	}
	if ticket.Id != "2026-12-05-3" {
		t.Errorf("ticket.Id = %q, want %q", ticket.Id, "2026-12-05-3")
	}
	if ticket.Total != 3.00 {
		t.Errorf("ticket.Total = %v, want 3.00", ticket.Total)
	}
	if !ticket.Date.Equal(date) {
		t.Errorf("ticket.Date = %v, want %v", ticket.Date, date)
	}
	if len(ticket.Items) != 3 {
		t.Errorf("ticket has %d items, want 3", len(ticket.Items))
	}
}
