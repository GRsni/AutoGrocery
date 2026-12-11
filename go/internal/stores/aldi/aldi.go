package aldi

import (
	"autoGrocery/internal"
	"autoGrocery/internal/flow/types"
	"autoGrocery/internal/ocr"
	"autoGrocery/internal/ocrstore"
	"autoGrocery/pkg/constants"
	"autoGrocery/utils"
	"fmt"
	"log/slog"
	"strings"
)

const GmailLabelId = "Label_3409742470421376815"
const TicketHeaderRows = 5

// Spec wires ALDI's specifics into the shared OCR pipeline
// (ocrstore.GetTicketList); the envelope logic lives in the pipeline, only
// parsing stays here.
func Spec() ocrstore.Spec {
	return ocrstore.Spec{
		StoreName:        constants.ALDI,
		GmailLabelId:     GmailLabelId,
		TicketHeaderRows: TicketHeaderRows,
		ExcludedIDs:      func(excluded internal.Excluded) []string { return excluded.AldiIds },
		Validate:         isValidRawTicket,
		ParseItems:       getTicketItems,
	}
}

func isValidRawTicket(text *ocr.OCRResponse) bool {
	if text == nil || len(text.Lines) == 0 {
		return false
	}
	firstLine := strings.ReplaceAll(text.Lines[0].Text, " ", "")
	_, goodMatch := types.BestMatchFromStrings("ALDI", []string{firstLine}, 0.9)

	return goodMatch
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
			slog.Debug("Item not recognized, skipping row", "ITEM", line.Text, "STORE", constants.ALDI)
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
