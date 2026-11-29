package alcampo

import (
	"autoGrocery/internal"
	"autoGrocery/internal/flow"
	"autoGrocery/internal/google/gm"
	"autoGrocery/internal/google/sh"
	"autoGrocery/internal/ocr"
	"autoGrocery/pkg/constants"
	"autoGrocery/utils"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"google.golang.org/api/gmail/v1"
)

const GmailLabelId = "Label_7263154710869285617"
const TicketHeaderRows = 2

func GetTicketList(ctx context.Context, manager gm.Manager, existingEntries sh.Entries, excludedIds []string, knownItems flow.StoreItems) []internal.Ticket {

	messages := gm.GetMessagesFromLabel(ctx, manager, GmailLabelId)
	tickets := make([]internal.Ticket, 0, len(messages))

	for _, message := range messages {

		ticketDate, ticketTotal, err := getTicketInfo(message)
		if err != nil {
			slog.Warn("Error while parsing date", "ERROR", err, "STORE", constants.ALCAMPO)
			continue
		}

		ticketId := utils.GenerateFakeTicketId(ticketDate, ticketTotal)
		if slices.Contains(excludedIds, ticketId) {
			slog.Info("Found excluded ticket, discarding", "ID", ticketId, "STORE", constants.MERCADONA)
			continue
		}
		storedEntryIndex := existingEntries.ContainsId(ticketId)
		if storedEntryIndex != -1 {
			slog.Info("Ticket is already stored in datastore, skipping", "ID", ticketId, "STORE", constants.MERCADONA)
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

		attachment := gm.GetAttachmentFromMessage(ctx, manager, message.Id, message.Payload.Parts[1].Body.AttachmentId)

		readText, err := ocr.ReadText(attachment)
		if err != nil {
			slog.Debug("Unable to read attachment from email", "ERROR", err, "STORE", constants.ALCAMPO)
			continue
		}

		if !isValidRawTicket(readText) {
			slog.Info("Parsed ticket is not valid, skipping", "STORE", constants.ALCAMPO)
			continue
		}

		ticket := getTicketDetails(readText, knownItems, ticketDate, ticketTotal)
		if ticket != nil {
			tickets = append(tickets, *ticket)
		}
	}

	return tickets
}

func getTicketInfo(m *gmail.Message) (time.Time, float64, error) {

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

func isValidRawTicket(text *ocr.OCRResponse) bool {
	if text == nil || len(text.Lines) == 0 {
		return false
	}
	firstLineParts := strings.Split(text.Lines[0].Text, " ")
	_, goodMatch := flow.BestMatchFromStrings("ALCAMPO", firstLineParts, 0.9)

	return goodMatch
}

func getTicketDetails(ocrData *ocr.OCRResponse, knownItems flow.StoreItems, date time.Time, subjectTotal float64) *internal.Ticket {
	items, ticketTotal := getTicketItems(ocrData.Lines, knownItems, subjectTotal)

	if !items.IsTotalValidWithPrecision(ticketTotal, 0.02) {
		slog.Warn("Ticket price does not match up, discarding", "STORE", constants.ALCAMPO)
		return nil
	}

	return &internal.Ticket{Store: constants.ALCAMPO, Id: utils.GenerateFakeTicketId(date, ticketTotal), Items: items, Total: ticketTotal, Date: date}
}

func getTicketItems(lines []ocr.OCRLine, knownItems flow.StoreItems, subjectTotal float64) (internal.Items, float64) {
	foundItems := make(map[string]int)

	var verifiedTotal float64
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
				verifiedTotal = runningTotal
			}
			break
		}

		itemNameFound, err := parseItemName(line)
		if err != nil {
			slog.Debug("Unable to find price in row, skipping", "ROW", line.Text, "STORE", constants.ALCAMPO)
			continue
		}

		match, goodMatch := flow.BestMatch(itemNameFound, knownItems, constants.DefaultFuzzyMatchThreshold)
		if !goodMatch {
			slog.Debug("Item not recognized, skipping row", "ITEM", itemNameFound, "STORE", constants.ALCAMPO)
			continue
		}
		foundItems[match.Name] += 1
		runningTotal += knownItems[match.Name].Price
	}

	items := loadItemList(foundItems, knownItems)

	return items, verifiedTotal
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

func loadItemList(foundItems map[string]int, knownItems flow.StoreItems) internal.Items {
	items := make([]internal.Item, 0, 1)
	for item, amount := range foundItems {
		itemPrice := knownItems[item].Price
		itemTotal := itemPrice * float64(amount)
		items = append(items, internal.Item{Name: item, Amount: float64(amount), Price: itemPrice, Total: itemTotal})
	}
	return items
}

func getTicketId(items internal.Items) string {
	var allNames strings.Builder

	for _, item := range items {
		allNames.WriteString(item.Name)
	}
	return utils.HashString(allNames.String(), 8)
}
