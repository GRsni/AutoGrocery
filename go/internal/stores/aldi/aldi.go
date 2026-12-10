package aldi

import (
	"autoGrocery/internal"
	"autoGrocery/internal/flow/types"
	"autoGrocery/internal/google/gm"
	"autoGrocery/internal/google/sh"
	"autoGrocery/internal/ocr"
	"autoGrocery/pkg/constants"
	"autoGrocery/utils"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
)

const GmailLabelId = "Label_3409742470421376815"
const TicketHeaderRows = 5

func GetTicketList(ctx context.Context, manager gm.Manager, ocrClient *http.Client, existingEntries sh.Entries, excludedIds []string, knownItems types.StoreItems) []internal.Ticket {

	messages := gm.GetMessagesFromLabel(ctx, manager, GmailLabelId)
	tickets := make([]internal.Ticket, 0, len(messages))

	for _, message := range messages {

		ticketDate, ticketTotal, err := types.GetTicketInfo(message)
		if err != nil {
			slog.Warn("Error while parsing date", "ERROR", err, "STORE", constants.ALDI)
			continue
		}

		ticketId := utils.GenerateFakeTicketId(ticketDate, ticketTotal)
		if slices.Contains(excludedIds, ticketId) {
			slog.Info("Found excluded ticket, discarding", "ID", ticketId, "STORE", constants.ALDI)
			continue
		}
		storedEntryIndex := existingEntries.ContainsId(ticketId)
		if storedEntryIndex != -1 {
			slog.Info("Ticket is already stored in datastore, skipping", "ID", ticketId, "STORE", constants.ALDI)
			continue
		}

		ticketDateComparison := 1 // default: assume existing entries are newer (stop processing)
		if len(existingEntries) > 0 {
			ticketDateComparison = existingEntries[len(existingEntries)-1].Date.Compare(ticketDate)
		}
		if ticketDateComparison > 0 {
			slog.Debug("Last ticket is older than ticket found, exiting", "STORE", constants.ALDI)
			break
		}

		attachmentPart, partErr := types.GetTicketAttachmentPart(message)
		if partErr != nil {
			slog.Warn("Skipping ticket: no PDF attachment found", "ERROR", partErr, "STORE", constants.ALDI)
			continue
		}
		attachment := gm.GetAttachmentFromMessage(ctx, manager, message.Id, attachmentPart.Body.AttachmentId)

		readText, err := ocr.ReadText(ocrClient, attachment)
		if err != nil {
			slog.Debug("Unable to read attachment from email", "ERROR", err, "STORE", constants.ALDI)
			continue
		}

		if !isValidRawTicket(readText) {
			slog.Info("Parsed ticket is not valid, skipping", "STORE", constants.ALDI)
			continue
		}

		ticket := getTicketDetails(readText, knownItems, ticketId, ticketDate, ticketTotal)
		if ticket != nil {
			tickets = append(tickets, *ticket)
		}
	}

	return tickets
}

func isValidRawTicket(text *ocr.OCRResponse) bool {
	if text == nil || len(text.Lines) == 0 {
		return false
	}
	firstLine := strings.ReplaceAll(text.Lines[0].Text, " ", "")
	_, goodMatch := types.BestMatchFromStrings("ALDI", []string{firstLine}, 0.9)

	return goodMatch
}

func getTicketDetails(ocrData *ocr.OCRResponse, knownItems types.StoreItems, ticketId string, date time.Time, subjectTotal float64) *internal.Ticket {
	if ocrData == nil || len(ocrData.Lines) == 0 {
		slog.Warn("Nil or empty OCR response, skipping ticket", "STORE", constants.ALDI)
		return nil
	}
	items, err := getTicketItems(ocrData.Lines, knownItems, subjectTotal)
	if err != nil {
		slog.Warn("Error while parsing ticket items", "ERROR", err, "STORE", constants.ALDI)
		return nil
	}

	if !items.IsTotalValidWithPrecision(subjectTotal, 0.02) {
		slog.Warn("Ticket price does not match up, discarding", "STORE", constants.ALDI)
		return nil
	}

	return &internal.Ticket{Store: constants.ALDI, Id: ticketId, Items: items, Total: subjectTotal, Date: date}
}

func getTicketItems(lines []ocr.OCRLine, knownItems types.StoreItems, subjectTotal float64) (internal.Items, error) {
	var items internal.Items

	for i := TicketHeaderRows; i < len(lines); i++ {
		line := lines[i]
		lineParts := strings.Split(line.Text, " ")

		_, hasEndString := types.BestMatchFromStrings("PAGAR", lineParts, constants.DefaultFuzzyMatchThreshold)
		if hasEndString {
			slog.Info("Reached end of ticket, searching total", "STORE", constants.ALDI)
			totalParts := lineParts[2:]
			ticketTotal := utils.ParsePrice(totalParts[0] + "." + totalParts[1])

			if utils.FloatsEqualWithDelta(ticketTotal, subjectTotal, 0.1) {
				slog.Info("Found ticket total that matches calculated one, considering it valid", "STORE", constants.ALDI)
			} else {
				return nil, fmt.Errorf("total price mismatch between calculated and input: %f vs %f", subjectTotal, ticketTotal)
			}
			break
		}

		isAmountLine, qty, price := parseAmountLine(lineParts)
		if isAmountLine {
			if i+1 >= len(lines) {
				return nil, fmt.Errorf("ticket truncated: item line has no data line: %q", line.Text)
			}
			i++
		}

		foundItemName, itemTotal, err := parseItemName(lines[i])
		if err != nil {
			return nil, fmt.Errorf("unable to find price in row: %s", line.Text)
		}
		if !isAmountLine {
			qty = 1
			price = itemTotal
		}

		match, goodMatch := types.BestMatch(foundItemName, knownItems, constants.DefaultFuzzyMatchThreshold)
		if !goodMatch {
			slog.Debug("Item not recognized, skipping row", "ITEM", line.Text, "STORE", constants.CARNICERIA)
			continue
		}
		items = append(items, internal.Item{Name: match.Name, Total: itemTotal, Amount: qty, Price: price})
	}

	return items, nil
}

func parseAmountLine(line []string) (bool, float64, float64) {
	if len(line) < 4 {
		slog.Debug("Line does not contain enough elements to be an amount line")
		return false, 0.0, 0.0
	}
	if line[1] != "X" {
		slog.Debug("Didnt find x character")
		return false, 0.0, 0.0
	}
	return true, utils.ParseQty(line[0]), utils.ParsePrice(line[2] + "." + line[3])
}

func parseItemName(line ocr.OCRLine) (string, float64, error) {
	var itemNameFound string
	strippedIVA := strings.TrimRight(line.Text, " 3")
	lineParts := strings.Split(strippedIVA, " ")
	itemTotal := utils.ParsePrice(strings.Join(lineParts[len(lineParts)-2:], ","))
	if utils.FloatsEqual(itemTotal, 0.0) {
		return "", 0.0, fmt.Errorf("could not parse item total: %s", line.Text)
	}

	itemNameFound = strings.Join(lineParts[:len(lineParts)-2], " ")
	return itemNameFound, itemTotal, nil
}

func loadItemList(foundItems map[string]int, knownItems types.StoreItems) internal.Items {
	items := make([]internal.Item, 0, 1)
	for item, amount := range foundItems {
		itemPrice := knownItems[item].Price
		itemTotal := itemPrice * float64(amount)
		items = append(items, internal.Item{Name: item, Amount: float64(amount), Price: itemPrice, Total: itemTotal})
	}
	return items
}
