// Package types provides shared types and functions used by both the
// orchestrator (flow) and individual store implementations (alcampo, butcher, etc.).
//
// This package exists to break an import cycle: flow imports store packages
// for their GetTicketList() functions, but store packages import flow for
// these shared types. By placing them in a separate "types" sub-package,
// neither direction creates a cycle.
package types

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/adrg/strutil"
	"github.com/adrg/strutil/metrics"
	"google.golang.org/api/gmail/v1"

	"autoGrocery/pkg/constants"
	"autoGrocery/utils"
)

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

type StoreItem struct {
	Price float64 `json:"price"`
}

type Listable interface {
	ToNameList() []string
	ToPriceList() []float64
}

type StoreItems map[string]StoreItem

func (items StoreItems) ToNameList() []string {
	names := make([]string, 0)
	for name := range items {
		names = append(names, name)
	}
	return names
}

func (items StoreItems) ToPriceList() []float64 {
	prices := make([]float64, 0)
	for _, item := range items {
		prices = append(prices, item.Price)
	}
	return prices
}

type Stores map[string]StoreItems

type Match struct {
	Name  string
	Score float64
}

// ---------------------------------------------------------------------------
// Functions (used by both orchestrator and store packages)
// ---------------------------------------------------------------------------

func LoadKnownStoreItems(filePath string) (Stores, error) {
	b, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("unable to read known items file: %w", err)
	}
	var items Stores
	if err := json.Unmarshal(b, &items); err != nil {
		slog.Info("Failed to unmarshal known items", "ERROR", err)
		return nil, err
	}
	return items, nil
}

func GetTicketInfo(m *gmail.Message) (time.Time, float64, error) {
	if m == nil || m.Payload == nil {
		return time.Time{}, 0.0, fmt.Errorf("nil message or payload")
	}

	if len(m.Payload.Headers) < 4 {
		return time.Time{}, 0.0, fmt.Errorf("ticket subject has fewer than 4 headers: %d", len(m.Payload.Headers))
	}
	subject := strings.ToUpper(m.Payload.Headers[3].Value)
	parts := strings.Split(subject, " ")
	if len(parts) < 4 {
		return time.Time{}, 0.0, fmt.Errorf("ticket subject does not have all required parts %s", subject)
	}
	ticketDate, err := time.Parse(constants.GmailTicketDateFormat, parts[2])
	if err != nil {
		return time.Time{}, 0.0, fmt.Errorf("unable to parse date from subject: %v", err)
	}
	ticketTotal := utils.ParsePrice(parts[3])
	return ticketDate, ticketTotal, nil
}

// GetTicketAttachmentPart returns the PDF attachment part of a receipt message.
// Ticket emails use Parts[0] for the text alternative and Parts[1] for the PDF.
// Returns an error instead of panicking when the message has no such part.
func GetTicketAttachmentPart(m *gmail.Message) (*gmail.MessagePart, error) {
	if m == nil || m.Payload == nil {
		return nil, fmt.Errorf("nil message or payload")
	}
	if len(m.Payload.Parts) < 2 {
		return nil, fmt.Errorf("message has %d parts, expected at least 2 (text + PDF attachment)", len(m.Payload.Parts))
	}
	part := m.Payload.Parts[1]
	if part == nil || part.Body == nil || part.Body.AttachmentId == "" {
		return nil, fmt.Errorf("Parts[1] has no attachment body")
	}
	return part, nil
}

func BestMatch(input string, knownItems StoreItems, threshold float64) (Match, bool) {
	return BestMatchFromStrings(input, knownItems.ToNameList(), threshold)
}

func BestMatchFromStrings(input string, names []string, threshold float64) (Match, bool) {
	lev := metrics.NewLevenshtein()
	in := utils.Normalize(input)

	best := Match{}
	for _, n := range names {
		score := strutil.Similarity(in, utils.Normalize(n), lev) // 0..1
		if score > best.Score {
			best = Match{Name: n, Score: score}
		}
	}
	return best, best.Score >= threshold
}
