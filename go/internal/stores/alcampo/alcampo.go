package alcampo

import (
	"autoGrocery/internal"
	"autoGrocery/internal/google/gm"
	"autoGrocery/internal/google/sh"
	"autoGrocery/internal/ocr"
	"context"
	"fmt"
	"log/slog"
)

const GmailLabelId = "Label_7263154710869285617"
const TicketHeaderRows = 7

func GetTicketList(ctx context.Context, manager gm.Manager, lastEntryToCompare sh.Entry) []internal.Ticket {
	tickets := make([]internal.Ticket, 0)

	messages := gm.GetMessagesFromLabel(ctx, manager, GmailLabelId)

	for _, message := range messages {
		slog.Debug("ticket", "MESSAGE", message.Header.Values("subject"))

		attachment := gm.GetAttachmentFromMessage(ctx, manager, message.Id, message.Payload.Parts[1].Body.AttachmentId)

		text, err := ocr.ReadText(attachment)
		if err != nil {
			slog.Debug("Unable to read attachment from email", "ERROR", err)
			continue
		}

		fmt.Println("text", text)
	}

	return tickets
}
