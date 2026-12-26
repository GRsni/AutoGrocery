package alcampo

import (
	"autoGrocery/internal"
	"autoGrocery/internal/flow/types"
	"autoGrocery/internal/ocr"
	"autoGrocery/internal/ocrstore"
	"autoGrocery/pkg/constants"
	"autoGrocery/utils"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
)

const GmailLabelId = "Label_7263154710869285617"
const TicketHeaderRows = 2

// Spec wires ALCAMPO's specifics into the shared OCR pipeline
// (ocrstore.GetTicketList); the envelope logic lives in the pipeline, only
// parsing stays here.
func Spec() ocrstore.Spec {
	return ocrstore.Spec{
		StoreName:        constants.ALCAMPO,
		GmailLabelId:     GmailLabelId,
		TicketHeaderRows: TicketHeaderRows,
		ExcludedIDs:      func(excluded internal.Excluded) []string { return excluded.AlcampoIds },
		Validate:         isValidRawTicket,
		ParseItems:       getTicketItems,
	}
}

func isValidRawTicket(text *ocr.OCRResponse) bool {
	if text == nil || len(text.Lines) == 0 {
		return false
	}
	firstLineParts := strings.Split(text.Lines[0].Text, " ")
	_, goodMatch := types.BestMatchFromStrings("ALCAMPO", firstLineParts, 0.9)

	return goodMatch
}

func getTicketItems(lines []ocr.OCRLine, knownItems types.StoreItems, subjectTotal float64) (internal.Items, error) {
	foundItems := make(map[string]int)

	var runningTotal float64

	for i := TicketHeaderRows; i < len(lines); i++ {
		line := lines[i]
		if strings.Contains(line.Text, "TOT ") && i+1 < len(lines) && strings.Contains(lines[i+1].Text, "TARJETA ") {
			slog.Info("Reached end of ticket, searching total", "STORE", constants.ALCAMPO)
			_, totTotalStringAFter, _ := strings.Cut(line.Text, "TOT ")
			totTotal := utils.ParsePrice(strings.Replace(totTotalStringAFter, " ", ".", 1))
			_, tarjetaTotalString, _ := strings.Cut(lines[i+1].Text, "TARJETA ")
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
