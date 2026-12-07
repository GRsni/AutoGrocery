package gm

import (
	"autoGrocery/internal/token"
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"

	"golang.org/x/oauth2"
	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

const User = "me"

type Manager struct {
	Service *gmail.Service
}

func GetGmailManager(ctx context.Context, config *oauth2.Config, tokFile string) (Manager, error) {
	service, err := GetGmailService(ctx, config, tokFile)
	if err != nil {
		return Manager{}, fmt.Errorf("unable to retrieve Gmail client: %w", err)
	}
	return Manager{Service: service}, nil
}

func GetGmailService(ctx context.Context, config *oauth2.Config, tokFile string) (*gmail.Service, error) {
	client, errGetClient := token.GetClient(config, tokFile)
	if errGetClient != nil {
		return nil, errGetClient
	}
	return gmail.NewService(ctx, option.WithHTTPClient(client))
}

func GetMessagesFromLabel(ctx context.Context, manager Manager, labelId string) []*gmail.Message {
	messages := make([]*gmail.Message, 0)
	mr, err := manager.Service.Users.Messages.List(User).LabelIds(labelId).Context(ctx).Do()
	if err != nil {
		slog.Error("Unable to fetch messages from gmail", "ERROR", err)
		return messages
	}
	if len(mr.Messages) == 0 {
		slog.Debug("No messages found.")
		return messages
	}
	for _, l := range mr.Messages {
		m, err := manager.Service.Users.Messages.Get(User, l.Id).Context(ctx).Do()
		if err != nil {
			slog.Warn("Unable to fetch message, skipping", "ID", l.Id, "ERROR", err)
			continue
		}
		if m == nil {
			continue
		}
		messages = append(messages, m)
	}
	return messages
}

func GetMessageSubject(message gmail.Message) string {
	if message.Payload == nil {
		return ""
	}
	for _, header := range message.Payload.Headers {
		if header.Name == "Subject" {
			return header.Value
		}
	}

	return ""
}

func GetAttachmentFromMessage(ctx context.Context, manager Manager, messageId string, attachmentId string) []byte {
	attachment, err := manager.Service.Users.Messages.Attachments.Get(User, messageId, attachmentId).Context(ctx).Do()
	if err != nil {
		slog.Error("Unable to retrieve attachment from message", "ERROR", err)
		return nil
	}
	decodedFile, err := base64.URLEncoding.DecodeString(attachment.Data)
	if err != nil {
		slog.Error("Unable to decode attachment from email", "ERROR", err)
		return nil
	}
	return decodedFile
}

func DeleteMessage(ctx context.Context, manager Manager, messageId string) {
	err := manager.Service.Users.Messages.Delete(User, messageId).Context(ctx).Do()
	if err != nil {
		slog.Error("Unable to delete email", "MESSAGE_ID", messageId, "ERROR", err)
	}
}
