package butcher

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

const GmailLabelId = "Label_7244902954314833739"
const TicketHeaderRows = 13

func GetTicketList(ctx context.Context, manager gm.Manager, ocrClient *http.Client, existingEntries sh.Entries, excludedIds []string, knownItems types.StoreItems) []internal.Ticket {

	messages := gm.GetMessagesFromLabel(ctx, manager, GmailLabelId)
	tickets := make([]internal.Ticket, 0, len(messages))

	for _, message := range messages {

		ticketDate, ticketTotal, err := types.GetTicketInfo(message)
		if err != nil {
			slog.Warn("Error while parsing date", "ERROR", err, "STORE", constants.CARNICERIA)
			continue
		}

		ticketId := utils.GenerateFakeTicketId(ticketDate, ticketTotal)
		if slices.Contains(excludedIds, ticketId) {
			slog.Info("Found excluded ticket, discarding", "ID", ticketId, "STORE", constants.CARNICERIA)
			continue
		}
		storedEntryIndex := existingEntries.ContainsId(ticketId)
		if storedEntryIndex != -1 {
			slog.Info("Ticket is already stored in datastore, skipping", "ID", ticketId, "STORE", constants.CARNICERIA)
			continue
		}

		ticketDateComparison := 1 // default: assume existing entries are newer (stop processing)
		if len(existingEntries) > 0 {
			ticketDateComparison = existingEntries[len(existingEntries)-1].Date.Compare(ticketDate)
		}
		if ticketDateComparison > 0 {
			slog.Debug("Last ticket is older than ticket found, exiting", "STORE", constants.CARNICERIA)
			break
		}

		attachmentPart, partErr := types.GetTicketAttachmentPart(message)
		if partErr != nil {
			slog.Warn("Skipping ticket: no PDF attachment found", "ERROR", partErr, "STORE", constants.CARNICERIA)
			continue
		}
		attachment := gm.GetAttachmentFromMessage(ctx, manager, message.Id, attachmentPart.Body.AttachmentId)

		readText, err := ocr.ReadText(ocrClient, attachment)
		if err != nil {
			slog.Debug("Unable to read attachment from email", "ERROR", err, "STORE", constants.CARNICERIA)
			continue
		}

		if !isValidRawTicket(readText) {
			slog.Info("Parsed ticket is not valid, skipping", "STORE", constants.CARNICERIA)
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
	if text == nil || len(text.Lines) < 2 {
		return false
	}
	firstLineParts := strings.Split(text.Lines[0].Text, " ")
	_, firstLineMatch := types.BestMatchFromStrings("CARNICERIA", firstLineParts, 0.9)

	secondLineParts := strings.Split(text.Lines[1].Text, " ")
	if len(secondLineParts) < 2 {
		return false
	}
	_, firstNamePartMatch := types.BestMatchFromStrings("JOSE", secondLineParts, 0.9)
	_, secondNamePartMatch := types.BestMatchFromStrings("MARI", secondLineParts, 0.9)

	return firstLineMatch && firstNamePartMatch && secondNamePartMatch
}

func getTicketDetails(ocrData *ocr.OCRResponse, knownItems types.StoreItems, ticketId string, date time.Time, subjectTotal float64) *internal.Ticket {
	if ocrData == nil || len(ocrData.Lines) == 0 {
		slog.Warn("Nil or empty OCR response, skipping ticket", "STORE", constants.CARNICERIA)
		return nil
	}
	items, err := getTicketItems(ocrData.Lines, knownItems, subjectTotal)
	if err != nil {
		slog.Warn("Error while parsing ticket items:", "ERROR", err, "STORE", constants.CARNICERIA)
		return nil
	}

	if !items.IsTotalValidWithPrecision(subjectTotal, 0.02) {
		slog.Warn("Ticket price does not match up, discarding", "STORE", constants.CARNICERIA)
		return nil
	}

	return &internal.Ticket{Store: constants.CARNICERIA, Id: ticketId, Items: items, Total: subjectTotal, Date: date}
}

func getTicketItems(lines []ocr.OCRLine, knownItems types.StoreItems, subjectTotal float64) (internal.Items, error) {
	var items internal.Items

	for i := TicketHeaderRows; i < len(lines); i += 2 {
		line := lines[i]

		lineParts := strings.Split(line.Text, " ")

		_, hasTotalString := types.BestMatchFromStrings("TOTAL", lineParts, constants.DefaultFuzzyMatchThreshold)
		if hasTotalString {
			slog.Info("Found end of ticket, returning item list", "STORE", constants.CARNICERIA)
			if len(lineParts) < 4 {
				return nil, fmt.Errorf("malformed total line: %q", line.Text)
			}
			numItems, err := strconv.Atoi(lineParts[1])
			if err != nil {
				return nil, fmt.Errorf("error while parsing total number of items: %s", line.Text)
			}
			if numItems != len(items) {
				return nil, fmt.Errorf("item count from total does not match actual list: %d vs %d", numItems, len(items))
			}
			ticketTotal := utils.ParseQty(strings.Join(lineParts[2:4], "."))
			if !utils.FloatsEqualWithDelta(ticketTotal, subjectTotal, 0.1) {
				return nil, fmt.Errorf("total price mismatch betwene calculated and input: %f vs %f", subjectTotal, ticketTotal)
			}
			break

		}

		matchedName, goodMatch := types.BestMatch(line.Text, knownItems, constants.DefaultFuzzyMatchThreshold)
		if !goodMatch {
			slog.Debug("Item not recognized, skipping row", "ITEM", line.Text, "STORE", constants.CARNICERIA)
			continue
		}

		if i+1 >= len(lines) {
			return nil, fmt.Errorf("ticket truncated: item line has no data line: %q", line.Text)
		}
		qty, price, itemTotal, err := getItemData(lines[i+1].Text)
		if err != nil {
			return nil, err
		}

		items = append(items, internal.Item{Name: matchedName.Name, Total: itemTotal, Amount: qty, Price: price})
	}

	return items, nil
}

func getItemData(line string) (float64, float64, float64, error) {
	priceLineParts := strings.Split(line, " ")
	priceLineParts = priceLineParts[1:]
	if len(priceLineParts) != 6 {
		return 0, 0, 0, fmt.Errorf("unable to parse item qty and price: %v", priceLineParts)
	}
	qty := utils.ParseQtyWithPrecision(strings.Join(priceLineParts[:2], "."), 3)
	price := utils.ParsePrice(strings.Join(priceLineParts[2:4], "."))
	itemTotal := utils.ParsePrice(strings.Join(priceLineParts[4:6], "."))

	if !utils.FloatsEqualWithDelta(qty*price, itemTotal, 0.05) {
		return 0, 0, 0, fmt.Errorf("calculated item total does not match: %f vs %f", qty*price, itemTotal)
	} else if !utils.FloatsEqualWithDelta(qty*price, itemTotal, 0.02) {
		slog.Warn("Item total delta is greater than calculated, continuing and assuming total read is correct. VERIFY IF TOTAL DRIFTS", "TOTAL", itemTotal, "CALCULATED TOTAL", qty*price, "STORE", constants.CARNICERIA)
	}
	return qty, price, itemTotal, nil
}
