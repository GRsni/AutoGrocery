package alcampo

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
	"strconv"
	"strings"
	"time"
)

const GmailLabelId = "Label_7263154710869285617"
const TicketHeaderRows = 2

func GetTicketList(ctx context.Context, manager gm.Manager, ocrClient *http.Client, existingEntries sh.Entries, excludedIds []string, knownItems types.StoreItems) []internal.Ticket {

	messages := gm.GetMessagesFromLabel(ctx, manager, GmailLabelId)
	tickets := make([]internal.Ticket, 0, len(messages))

	for _, message := range messages {

		ticketDate, ticketTotal, err := types.GetTicketInfo(message)
		if err != nil {
			slog.Warn("Error while parsing date", "ERROR", err, "STORE", constants.ALCAMPO)
			continue
		}

		ticketId := utils.GenerateFakeTicketId(ticketDate, ticketTotal)
		if slices.Contains(excludedIds, ticketId) {
			slog.Info("Found excluded ticket, discarding", "ID", ticketId, "STORE", constants.ALCAMPO)
			continue
		}
		storedEntryIndex := existingEntries.ContainsId(ticketId)
		if storedEntryIndex != -1 {
			slog.Info("Ticket is already stored in datastore, skipping", "ID", ticketId, "STORE", constants.ALCAMPO)
			continue
		}

		ticketDateComparison := 1 // default: assume existing entries are newer (stop processing)
		if len(existingEntries) > 0 {
			ticketDateComparison = existingEntries[len(existingEntries)-1].Date.Compare(ticketDate)
		}
		if ticketDateComparison > 0 {
			slog.Debug("Last ticket is older than ticket found, exiting", "STORE", constants.ALCAMPO)
			break
		}

		attachmentPart, partErr := types.GetTicketAttachmentPart(message)
		if partErr != nil {
			slog.Warn("Skipping ticket: no PDF attachment found", "ERROR", partErr, "STORE", constants.ALCAMPO)
			continue
		}
		attachment := gm.GetAttachmentFromMessage(ctx, manager, message.Id, attachmentPart.Body.AttachmentId)

		readText, err := ocr.ReadText(ocrClient, attachment)
		if err != nil {
			slog.Debug("Unable to read attachment from email", "ERROR", err, "STORE", constants.ALCAMPO)
			continue
		}

		if !isValidRawTicket(readText) {
			slog.Info("Parsed ticket is not valid, skipping", "STORE", constants.ALCAMPO)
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
	firstLineParts := strings.Split(text.Lines[0].Text, " ")
	_, goodMatch := types.BestMatchFromStrings("ALCAMPO", firstLineParts, 0.9)

	return goodMatch
}

func getTicketDetails(ocrData *ocr.OCRResponse, knownItems types.StoreItems, ticketId string, date time.Time, subjectTotal float64) *internal.Ticket {
	if ocrData == nil || len(ocrData.Lines) == 0 {
		slog.Warn("Nil or empty OCR response, skipping ticket", "STORE", constants.ALCAMPO)
		return nil
	}
	items, err := getTicketItems(ocrData.Lines, knownItems, subjectTotal)
	if err != nil {
		slog.Warn("Error while parsing ticket items", "ERROR", err, "STORE", constants.ALCAMPO)
		return nil
	}

	if !items.IsTotalValidWithPrecision(subjectTotal, 0.02) {
		slog.Warn("Ticket price does not match up, discarding", "STORE", constants.ALCAMPO)
		return nil
	}

	return &internal.Ticket{Store: constants.ALCAMPO, Id: ticketId, Items: items, Total: subjectTotal, Date: date}
}

func getTicketItems(lines []ocr.OCRLine, knownItems types.StoreItems, subjectTotal float64) (internal.Items, error) {
	foundItems := make(map[string]int)

	var runningTotal float64

	for i := TicketHeaderRows; i < len(lines); i++ {
		line := lines[i]
		if strings.Contains(line.Text, "TOT ") && i+1 < len(lines) && strings.Contains(lines[i+1].Text, "TARJETA ") {
			slog.Info("Reached end of ticket, searching total", "STORE", constants.ALCAMPO)
			totTotalString, _ := strings.CutPrefix(line.Text, "TOT ")
			totTotal := utils.ParsePrice(strings.Replace(totTotalString, " ", ".", 1))
			tarjetaTotalString, _ := strings.CutPrefix(lines[i+1].Text, "TARJETA ")
			tarjetaTotal := utils.ParsePrice(strings.Replace(tarjetaTotalString, " ", ".", 1))

			if utils.FloatsEqualWithDelta(totTotal, tarjetaTotal, 0.1) &&
				utils.FloatsEqualWithDelta(totTotal, runningTotal, 0.1) &&
				utils.FloatsEqualWithDelta(runningTotal, subjectTotal, 0.1) &&
				utils.FloatsEqualWithDelta(tarjetaTotal, runningTotal, 0.1) {
				slog.Info("Found ticket total that matches calculated one, considering it valid", "STORE", constants.ALCAMPO)
			} else {
				return nil, fmt.Errorf("total price mismatch between calculated and input: %f vs %f", subjectTotal, runningTotal)
			}
			break
		}

		itemNameFound, err := parseItemName(line)
		if err != nil {
			return nil, fmt.Errorf("unable to find price in row: %s", line.Text)
		}

		match, goodMatch := types.BestMatch(itemNameFound, knownItems, constants.DefaultFuzzyMatchThreshold)
		if !goodMatch {
			return nil, fmt.Errorf("item not recognized: %s", itemNameFound)
		}
		foundItems[match.Name] += 1
		runningTotal += knownItems[match.Name].Price
	}

	items := loadItemList(foundItems, knownItems)

	return items, nil
}

func parseItemName(line ocr.OCRLine) (string, error) {
	strippedIVA := strings.TrimRight(line.Text, " ABC")
	itemNameFound, priceFound, foundPrice := strings.CutLast(strippedIVA, " ")
	if !foundPrice {
		return "", fmt.Errorf("unable to find price numbers in line, line is wrong")
	}
	_, err := strconv.Atoi(priceFound)
	if err != nil {
		slog.Debug("Suffix was not a number, rejoining strings", "ITEM", strippedIVA, "STORE", constants.ALCAMPO)
		itemNameFound = strippedIVA
	}
	return itemNameFound, nil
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
