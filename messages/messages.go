package messages

import (
	"log"
	"time"

	tele "gopkg.in/telebot.v4"
)

// SendTemporaryMessage отправляет сообщение и удаляет его через указанный интервал.
func SendTemporaryMessage(bot tele.API, chat tele.Recipient, text string, deleteAfter time.Duration, opts ...interface{}) error {
	message, err := bot.Send(chat, text, opts...)
	if err != nil {
		return err
	}
	time.AfterFunc(deleteAfter, func() {
		if err := bot.Delete(message); err != nil {
			log.Printf("failed to delete temporary message %d in chat %d: %v", message.ID, message.Chat.ID, err)
		}
	})
	return nil
}

// ReplyTemporaryMessage отвечает на команду с учетом треда и удаляет ответ по таймеру.
func ReplyTemporaryMessage(c tele.Context, text string, threadID int, deleteAfter time.Duration) error {
	bot, chat := c.Bot(), c.Chat()
	if threadID != 0 {
		err := SendTemporaryMessage(bot, chat, text, deleteAfter, &tele.SendOptions{
			ThreadID: threadID,
			ReplyTo:  c.Message(),
		})
		if err == nil {
			return nil
		}
	}
	if err := SendTemporaryMessage(bot, chat, text, deleteAfter, &tele.SendOptions{ReplyTo: c.Message()}); err == nil {
		return nil
	}
	return SendTemporaryMessage(bot, chat, text, deleteAfter)
}

// Отправить сообщение в тред (если есть)
func SendMessage(c tele.Context, text string, threadID int) error {
	if threadID != 0 {
		opts := &tele.SendOptions{
			ThreadID: threadID,
		}
		_, err := c.Bot().Send(c.Chat(), text, opts)
		if err != nil {
			return c.Send(text)
		}
	}
	return nil
}

// Ответить на исходное сообщение (на которое отвечал админ)
func ReplyToOriginalMessage(c tele.Context, text string, threadID int) error {
	if !c.Message().IsReply() {
		return SendMessage(c, text, threadID)
	}

	originalMessage := c.Message().ReplyTo
	if threadID != 0 {
		opts := &tele.SendOptions{
			ThreadID: threadID,
			ReplyTo:  originalMessage,
		}
		_, err := c.Bot().Send(c.Chat(), text, opts)
		if err != nil {
			replyOpts := &tele.SendOptions{
				ReplyTo: originalMessage,
			}
			_, err2 := c.Bot().Send(c.Chat(), text, replyOpts)
			if err2 == nil {
				return nil
			}
			return SendMessage(c, text, threadID)
		}
		return err
	}
	replyOpts := &tele.SendOptions{
		ReplyTo: originalMessage,
	}
	_, err := c.Bot().Send(c.Chat(), text, replyOpts)
	return err
}

// Ответить на сообщение в тред (если есть)
func ReplyMessage(c tele.Context, text string, threadID int) error {
	if threadID != 0 {
		opts := &tele.SendOptions{
			ThreadID: threadID,
			ReplyTo:  c.Message(),
		}
		_, err := c.Bot().Send(c.Chat(), text, opts)
		if err != nil {
			replyOpts := &tele.SendOptions{
				ReplyTo: c.Message(),
			}
			_, err2 := c.Bot().Send(c.Chat(), text, replyOpts)
			if err2 == nil {
				return nil
			}
			return c.Reply(text)
		}
		return err
	}
	return c.Reply(text)
}

func ReplyFormattedHTML(c tele.Context, text string, threadID int) error {
	if threadID != 0 {
		opts := &tele.SendOptions{
			ThreadID:  threadID,
			ReplyTo:   c.Message(),
			ParseMode: tele.ModeHTML,
		}
		_, err := c.Bot().Send(c.Chat(), text, opts)
		if err != nil {
			replyOpts := &tele.SendOptions{
				ReplyTo:   c.Message(),
				ParseMode: tele.ModeHTML,
			}
			_, err2 := c.Bot().Send(c.Chat(), text, replyOpts)
			if err2 == nil {
				return nil
			}
			return c.Reply(text, &tele.SendOptions{ParseMode: tele.ModeHTML})
		}
		return err
	}
	return c.Reply(text, &tele.SendOptions{ParseMode: tele.ModeHTML})
}
