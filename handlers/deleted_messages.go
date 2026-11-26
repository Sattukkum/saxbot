package handlers

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"saxbot/database"
	"strconv"
	"time"

	tele "gopkg.in/telebot.v4"
)

// Сохраняем пример до удаления; недоступность архива не блокирует модерацию.
func deleteBannedMessage(c tele.Context, handler *ChatMessageHandler, message *tele.Message) {
	text := message.Text
	if text == "" {
		text = message.Caption
	}
	if text != "" {
		record := database.DeletedMessage{
			ChatID: message.Chat.ID, MessageID: message.ID,
			Text: text, SentAt: time.Unix(message.Unixtime, 0),
			BanCommand: c.Message().Text,
		}
		if message.SenderChat != nil {
			record.SenderID = message.SenderChat.ID
			record.SenderType = "channel"
		} else if message.Sender != nil {
			record.SenderID = message.Sender.ID
			record.SenderType = "user"
			count, err := handler.Rep.GetUserMessageCount(message.Sender.ID)
			if err != nil {
				log.Printf("failed to get message count for banned user %d: %v", message.Sender.ID, err)
			} else {
				record.MessageCount = &count
			}
		}
		if err := handler.Rep.SaveDeletedMessage(&record); err != nil {
			log.Printf("failed to archive banned message %d in chat %d: %v", message.ID, message.Chat.ID, err)
		}
	}
	if err := handler.Bot.Delete(message); err != nil {
		log.Printf("failed to delete banned message %d in chat %d: %v", message.ID, message.Chat.ID, err)
	}
}

func writeDeletedMessagesCSV(dst io.Writer, records []database.DeletedMessage) error {
	writer := csv.NewWriter(dst)
	if err := writer.Write([]string{"id", "chat_id", "message_id", "sender_id", "sender_type", "text", "message_count", "sent_at", "ban_command", "archived_at"}); err != nil {
		return err
	}
	for _, record := range records {
		count := ""
		if record.MessageCount != nil {
			count = strconv.Itoa(*record.MessageCount)
		}
		if err := writer.Write([]string{
			strconv.FormatUint(record.ID, 10), strconv.FormatInt(record.ChatID, 10),
			strconv.Itoa(record.MessageID), strconv.FormatInt(record.SenderID, 10),
			record.SenderType, record.Text, count, record.SentAt.UTC().Format(time.RFC3339),
			record.BanCommand, record.CreatedAt.UTC().Format(time.RFC3339),
		}); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func handleExportDeletedMessages(c tele.Context, handler *ChatMessageHandler) error {
	// Дополнительная проверка: выгрузка доступна только админам в личке.
	if c.Chat().Type != tele.ChatPrivate || !handler.Rep.IsAdmin(c.Sender().ID) {
		return nil
	}
	count := 0
	err := handler.Rep.ExportDeletedMessages(func(records []database.DeletedMessage) error {
		count = len(records)
		if count == 0 {
			return nil
		}
		var buffer bytes.Buffer
		if err := writeDeletedMessagesCSV(&buffer, records); err != nil {
			return fmt.Errorf("failed to generate CSV: %w", err)
		}
		document := &tele.Document{
			File:     tele.FromReader(&buffer),
			FileName: "deleted_messages_" + time.Now().UTC().Format("20060102_150405") + ".csv",
			MIME:     "text/csv",
		}
		_, err := c.Bot().Send(c.Chat(), document)
		return err
	})
	if err != nil {
		log.Printf("failed to export deleted messages: %v", err)
		return c.Send("Не удалось завершить выгрузку или очистку. Данные сохранены в базе, попробуй ещё раз.")
	}
	if count == 0 {
		return c.Send("Нет сохранённых сообщений для выгрузки.")
	}
	return c.Send(fmt.Sprintf("Выгружено сообщений: %d. Эти записи удалены из базы.", count))
}
