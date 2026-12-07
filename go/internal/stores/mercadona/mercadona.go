package mercadona

import (
	"autoGrocery/internal"
	"autoGrocery/internal/flow/types"
	"autoGrocery/internal/google/gm"
	"autoGrocery/internal/google/sh"
	"autoGrocery/pkg/constants"
	"autoGrocery/utils"
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
	"google.golang.org/api/gmail/v1"
)

const GmailLabelId = "Label_2031551581397134603"
const TicketHeaderRows = 7

func GetTicketList(ctx context.Context, manager gm.Manager, existingEntries sh.Entries, excludedIds []string) []internal.Ticket {
	tickets := make([]internal.Ticket, 0)

	messages := gm.GetMessagesFromLabel(ctx, manager, GmailLabelId)

	for _, message := range messages {
		ticketId := getTicketId(message)
		if slices.Contains(excludedIds, ticketId) {
			slog.Info("Found excluded ticket, discarding", "ID", ticketId, "STORE", constants.MERCADONA)
			continue
		}
		storedEntryIndex := existingEntries.ContainsId(ticketId)
		if storedEntryIndex != -1 {
			slog.Info("Ticket is already stored in datastore, skipping", "ID", ticketId, "STORE", constants.MERCADONA)
			continue
		}

		ticketDate, err := getDateFromTicket(message)
		if err != nil {
			slog.Warn("Unable to get date from ticket filename, skipping", "ERROR", err)
			continue
		}

		ticketDateComparison := 1 // default: assume existing entries are newer (stop processing)
		if len(existingEntries) > 0 {
			ticketDateComparison = existingEntries[len(existingEntries)-1].Date.Compare(ticketDate)
		}
		if ticketDateComparison > 0 {
			slog.Debug("Last ticket is older than ticket found, exiting", "STORE", constants.MERCADONA)
			break
		}

		ticketTotal := getTicketTotal(message)
		ticket := getTicketDetails(ctx, manager, message, ticketDate, ticketId, ticketTotal)
		if ticket != nil {
			tickets = append(tickets, *ticket)
		}

	}
	return tickets
}

func getTicketTotal(m *gmail.Message) float64 {
	attachmentPart, err := types.GetTicketAttachmentPart(m)
	if err != nil {
		slog.Warn("Invalid ticket message: no PDF attachment", "ERROR", err, "STORE", constants.MERCADONA)
		return 0
	}
	filename := strings.TrimSuffix(attachmentPart.Filename, ".pdf")
	filenameParts := strings.Split(filename, " ")
	if len(filenameParts) < 3 {
		slog.Warn("Invalid filename format for ticket total", "FILENAME", filename)
		return 0
	}
	return utils.StringToFloat(filenameParts[2], 2)
}
func getDateFromTicket(message *gmail.Message) (time.Time, error) {
	attachmentPart, err := types.GetTicketAttachmentPart(message)
	if err != nil {
		return time.Time{}, err
	}
	filenameParts := strings.Split(attachmentPart.Filename, " ")
	date, err := time.Parse("20060102", filenameParts[0])
	if err != nil {
		return time.Now(), fmt.Errorf("unable to parse date from filename: %v", err)
	}
	return date, nil
}

func getTicketDetails(ctx context.Context, manager gm.Manager, message *gmail.Message, ticketDate time.Time, id string, ticketTotal float64) *internal.Ticket {
	items := getTicketItems(ctx, manager, message)

	if !items.IsTotalValid(ticketTotal) {
		slog.Warn("Ticket price does not match up, discarding", "STORE", constants.MERCADONA)
		return nil
	}
	return &internal.Ticket{
		Items: items,
		Id:    id,
		Total: ticketTotal,
		Store: constants.MERCADONA,
		Date:  ticketDate,
	}
}

func getTicketId(message *gmail.Message) string {
	snippetParts := strings.Split(message.Snippet, " ")
	return snippetParts[len(snippetParts)-1]
}

func getTicketItems(ctx context.Context, manager gm.Manager, m *gmail.Message) internal.Items {
	items := make([]internal.Item, 0, 1)
	attachmentPart, err := types.GetTicketAttachmentPart(m)
	if err != nil {
		slog.Warn("Invalid ticket message: no PDF attachment", "ERROR", err, "STORE", constants.MERCADONA)
		return items
	}
	fileBytes := gm.GetAttachmentFromMessage(ctx, manager, m.Id, attachmentPart.Body.AttachmentId)
	r, err := pdf.NewReader(bytes.NewReader(fileBytes), int64(len(fileBytes)))
	if err != nil {
		slog.Error("Unable to parse data as PDF file", "ERROR", err, "STORE", constants.MERCADONA)
		return items
	}

	for i := 1; i <= r.NumPage(); i++ {
		page := r.Page(i)
		if page.V.IsNull() {
			continue
		}
		rows, err := page.GetTextByRow()
		if err != nil {
			continue
		}
		for rowIndex := TicketHeaderRows; rowIndex < len(rows); rowIndex++ {
			row := rows[rowIndex]
			if len(row.Content) < 2 {
				slog.Warn("Error while reading item line", "STORE", constants.MERCADONA)
				continue
			}
			if row.Content[1].S == "PARKING" {
				slog.Debug("Parking item found, skipping", "STORE", constants.MERCADONA)
				rowIndex++
				continue
			}
			if row.Content[0].S == "TOTAL (€)" {
				slog.Debug("End of ticket reached, breaking out", "STORE", constants.MERCADONA)
				break
			}

			itemName := row.Content[1].S
			qty, price, total, newIndex, ok := readItemData(rows, rowIndex)
			if !ok {
				continue
			}
			rowIndex = newIndex
			totalCorrect := isTotalCorrect(qty, price, total)
			if !totalCorrect {
				slog.Debug("Item total not correct, discarding item", "ITEM", itemName, "STORE", constants.MERCADONA)
				continue
			}
			items = append(items, internal.Item{Name: itemName, Amount: qty, Price: price, Total: total})
		}
	}
	return items
}

// readItemData reads qty/price/total for an item row. Handles both the
// single-row format and the two-row format (name row + data row).
// Returns ok=false when the row is malformed; the caller must skip it.
func readItemData(rows pdf.Rows, rowIndex int) (qty, price, total float64, newIndex int, ok bool) {
	row := rows[rowIndex]
	newIndex = rowIndex

	if len(row.Content) == 2 {
		// Two-row format: next row carries qty, price and total
		if rowIndex+1 >= len(rows) {
			slog.Warn("Item row at end of page has no data row", "STORE", constants.MERCADONA)
			return 0, 0, 0, newIndex, false
		}
		newIndex = rowIndex + 1
		nextRow := rows[newIndex]
		if len(nextRow.Content) < 3 {
			slog.Warn("Malformed item data row", "STORE", constants.MERCADONA)
			return 0, 0, 0, newIndex, false
		}
		qty = utils.ParseQtyWithPrecision(nextRow.Content[0].S, 3)
		price = utils.ParsePrice(nextRow.Content[1].S)
		total = utils.StringToFloat(nextRow.Content[2].S, 2)
		return qty, price, total, newIndex, true
	}

	if len(row.Content) < 3 {
		slog.Warn("Unsupported item row shape", "LEN", len(row.Content), "STORE", constants.MERCADONA)
		return 0, 0, 0, newIndex, false
	}
	qty = utils.ParseQty(row.Content[0].S)
	price = utils.ParsePrice(row.Content[2].S)
	if qty > 1 {
		if len(row.Content) < 4 {
			slog.Warn("Item row missing total cell", "STORE", constants.MERCADONA)
			return 0, 0, 0, newIndex, false
		}
		total = utils.StringToFloat(row.Content[3].S, 3)
	} else {
		total = price
	}
	return qty, price, total, newIndex, true
}

func isTotalCorrect(qty float64, pricePer float64, totalFound float64) bool {
	return math.Abs(qty*pricePer-totalFound) <= 0.005+1e-9
}
