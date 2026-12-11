// Package ocrstore implements the ticket pipeline shared by OCR-based stores.
//
// Every OCR store (ALDI, ALCAMPO, CARNICERIA, ...) follows the same envelope:
//
//	Gmail label -> date/total from subject -> exclusion + dedup + date guard
//	-> PDF attachment -> OCR text -> store-specific validation and parsing
//	-> internal.Ticket
//
// This package implements that envelope once. Store packages keep their
// parsing code private and expose a Spec() that wires it in; the orchestrator
// looks the spec up per store and calls GetTicketList.
//
// Import rules (keep the dependency graph acyclic):
//   - this package must NOT import any store package;
//   - store packages import ocrstore only for the Spec type;
//   - only internal/flow (orchestrator) imports both.
package ocrstore

import (
	"autoGrocery/internal"
	"autoGrocery/internal/flow/types"
	"autoGrocery/internal/google/gm"
	"autoGrocery/internal/google/sh"
	"autoGrocery/internal/ocr"
	"autoGrocery/utils"
	"context"
	"log/slog"
	"net/http"
	"slices"
	"time"
)

// totalValidationPrecision is how close the parsed item sum must be to the
// email subject total before a ticket is discarded.
const totalValidationPrecision = 0.02

// Spec is the per-store "recipe" for the shared pipeline. Every field is
// required. A store wires its own package constants and private parsers in
// through Spec() so that excluded IDs, store name, label and layout can never
// be mis-wired by the orchestrator (the BUG-23 copy-paste class).
type Spec struct {
	// StoreName is the canonical store name (constants.X). It is used for
	// Ticket.Store and for every log field the pipeline emits.
	StoreName string
	// GmailLabelId is the Gmail label this store's receipt emails land in.
	GmailLabelId string
	// TicketHeaderRows is the number of leading OCR lines that are store
	// header rather than items. The store's ParseItems consumes it
	// internally; it is declared here so each store's layout stays visible
	// in one place.
	TicketHeaderRows int
	// ExcludedIDs extracts this store's excluded ticket IDs from the loaded
	// config (internal.Excluded).
	ExcludedIDs func(excluded internal.Excluded) []string
	// Validate reports whether an OCR response is a genuine ticket for this
	// store (its header check).
	Validate func(text *ocr.OCRResponse) bool
	// ParseItems parses items from the OCR lines and validates the ticket
	// total against subjectTotal.
	ParseItems func(lines []ocr.OCRLine, knownItems types.StoreItems, subjectTotal float64) (internal.Items, error)
}

// I/O seams: the pipeline itself is pure orchestration. Everything that
// touches Gmail or the OCR service goes through these function variables so
// tests can swap in fakes; production code never reassigns them.
var (
	fetchMessagesFromLabel = gm.GetMessagesFromLabel
	fetchAttachment        = gm.GetAttachmentFromMessage
	readTicketText         = ocr.ReadText
)

// GetTicketList runs the shared OCR pipeline for one store.
//
// existingEntries must be the store's entries as returned by
// sh.GetAllEntriesForStore: that function seeds a fake first-of-month entry
// when the store has no tickets yet, and the date guard below relies on it.
func GetTicketList(ctx context.Context, manager gm.Manager, ocrClient *http.Client, existingEntries sh.Entries, excluded internal.Excluded, spec Spec, knownItems types.StoreItems) []internal.Ticket {
	messages := fetchMessagesFromLabel(ctx, manager, spec.GmailLabelId)
	excludedIds := spec.ExcludedIDs(excluded)
	tickets := make([]internal.Ticket, 0, len(messages))

	for _, message := range messages {

		ticketDate, ticketTotal, err := types.GetTicketInfo(message)
		if err != nil {
			slog.Warn("Error while parsing date", "ERROR", err, "STORE", spec.StoreName)
			continue
		}

		ticketId := utils.GenerateFakeTicketId(ticketDate, ticketTotal)
		if slices.Contains(excludedIds, ticketId) {
			slog.Info("Found excluded ticket, discarding", "ID", ticketId, "STORE", spec.StoreName)
			continue
		}
		if existingEntries.ContainsId(ticketId) != -1 {
			slog.Info("Ticket is already stored in datastore, skipping", "ID", ticketId, "STORE", spec.StoreName)
			continue
		}

		// The seed entry from sh.GetAllEntriesForStore (fake first-of-month
		// date when the store has no tickets) guarantees this slice is never
		// empty in production, so the last entry is always a valid "most
		// recent stored ticket" anchor for the comparison below.
		ticketDateComparison := 1 // default: assume existing entries are newer (stop processing)
		if len(existingEntries) > 0 {
			ticketDateComparison = existingEntries[len(existingEntries)-1].Date.Compare(ticketDate)
		}
		if ticketDateComparison > 0 {
			slog.Debug("Last ticket is older than ticket found, exiting", "STORE", spec.StoreName)
			break
		}

		attachmentPart, partErr := types.GetTicketAttachmentPart(message)
		if partErr != nil {
			slog.Warn("Skipping ticket: no PDF attachment found", "ERROR", partErr, "STORE", spec.StoreName)
			continue
		}
		attachment := fetchAttachment(ctx, manager, message.Id, attachmentPart.Body.AttachmentId)

		readText, err := readTicketText(ocrClient, attachment)
		if err != nil {
			slog.Debug("Unable to read attachment from email", "ERROR", err, "STORE", spec.StoreName)
			continue
		}

		if !spec.Validate(readText) {
			slog.Info("Parsed ticket is not valid, skipping", "STORE", spec.StoreName)
			continue
		}

		ticket := buildTicket(readText, knownItems, ticketId, ticketDate, ticketTotal, spec)
		if ticket != nil {
			tickets = append(tickets, *ticket)
		}
	}

	return tickets
}

// buildTicket runs the shared post-OCR steps: parse items through the spec,
// validate the item sum against the subject total and assemble the ticket.
// Returns nil when the ticket must be discarded.
func buildTicket(ocrData *ocr.OCRResponse, knownItems types.StoreItems, ticketId string, date time.Time, subjectTotal float64, spec Spec) *internal.Ticket {
	if ocrData == nil || len(ocrData.Lines) == 0 {
		slog.Warn("Nil or empty OCR response, skipping ticket", "STORE", spec.StoreName)
		return nil
	}
	items, err := spec.ParseItems(ocrData.Lines, knownItems, subjectTotal)
	if err != nil {
		slog.Warn("Error while parsing ticket items", "ERROR", err, "STORE", spec.StoreName)
		return nil
	}

	if !items.IsTotalValidWithPrecision(subjectTotal, totalValidationPrecision) {
		slog.Warn("Ticket price does not match up, discarding", "STORE", spec.StoreName)
		return nil
	}

	return &internal.Ticket{Store: spec.StoreName, Id: ticketId, Items: items, Total: subjectTotal, Date: date}
}
