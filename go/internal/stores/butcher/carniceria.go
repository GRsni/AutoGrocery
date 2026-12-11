package butcher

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

const GmailLabelId = "Label_7244902954314833739"
const TicketHeaderRows = 13

// Spec wires the butcher's specifics into the shared OCR pipeline
// (ocrstore.GetTicketList); the envelope logic lives in the pipeline, only
// parsing stays here.
func Spec() ocrstore.Spec {
	return ocrstore.Spec{
		StoreName:        constants.CARNICERIA,
		GmailLabelId:     GmailLabelId,
		TicketHeaderRows: TicketHeaderRows,
		ExcludedIDs:      func(excluded internal.Excluded) []string { return excluded.CarniceriaIds },
		Validate:         isValidRawTicket,
		ParseItems:       getTicketItems,
	}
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
