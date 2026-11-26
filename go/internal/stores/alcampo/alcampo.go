package alcampo

import (
	"autoGrocery/internal"
	"autoGrocery/internal/google/gm"
	"autoGrocery/internal/google/sh"
	"autoGrocery/internal/ocr"
	"autoGrocery/pkg/constants"
	"context"
	"log/slog"
	"strings"

	"github.com/sahilm/fuzzy"
)

type KnownItem struct {
	Name  string
	Price float64
}

const GmailLabelId = "Label_7263154710869285617"
const TicketHeaderRows = 7

func GetTicketList(ctx context.Context, manager gm.Manager, lastEntryToCompare sh.Entry) []internal.Ticket {
	tickets := make([]internal.Ticket, 0)

	messages := gm.GetMessagesFromLabel(ctx, manager, GmailLabelId)

	for _, message := range messages {
		attachment := gm.GetAttachmentFromMessage(ctx, manager, message.Id, message.Payload.Parts[1].Body.AttachmentId)

		text, err := ocr.ReadText(attachment)
		if err != nil {
			slog.Debug("Unable to read attachment from email", "ERROR", err, "STORE", constants.ALCAMPO)
			continue
		}

		if !isValidRawTicket(text) {
			slog.Info("Parsed ticket is not valid, skipping", "STORE", constants.ALCAMPO)
			continue
		}

		_ = getTicketDetails(text)
	}

	return tickets
}

func isValidRawTicket(text *ocr.OCRResponse) bool {
	matches := fuzzy.Find("ALCAMPO", strings.Split(text.Lines[0].Text, " "))

	return len(matches) == 1
}

func getTicketDetails(text *ocr.OCRResponse) internal.Ticket {

	return internal.Ticket{}
}
