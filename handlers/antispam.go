package handlers

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"slices"
	"strings"
	"time"

	"saxbot/antispam"
	"saxbot/database"
	"saxbot/messages"
	textcases "saxbot/text_cases"

	tele "gopkg.in/telebot.v4"
	"gorm.io/gorm"
)

const (
	spamAlertCooldown = time.Minute
	spamBotButton     = "spam_review_bot"
	spamHumanButton   = "spam_review_human"
	spamAutoBan       = "antispam:auto"
)

type Antispam struct {
	rep          *database.PostgresRepository
	allowedChats []int64
	admins       []int64
	adminNames   []string
	trustedUsers []int64
	mainAdmin    int64
	enforce      bool
}

func NewAntispam(rep *database.PostgresRepository, chats, admins, trusted []int64, adminNames []string, mainAdmin int64, enforce bool) *Antispam {
	return &Antispam{
		rep: rep, allowedChats: chats, admins: admins, adminNames: adminNames,
		trustedUsers: trusted, mainAdmin: mainAdmin, enforce: enforce,
	}
}

// Filter counts messages on the ordered update stream before Telebot dispatches
// handlers concurrently, so the count includes the message being checked.
func (a *Antispam) Filter(bot *tele.Bot, update *tele.Update) bool {
	msg := update.Message
	if msg == nil || msg.Chat == nil || (msg.Chat.Type != tele.ChatGroup && msg.Chat.Type != tele.ChatSuperGroup) ||
		!slices.Contains(a.allowedChats, msg.Chat.ID) {
		return true
	}

	if msg.ID <= 0 || msg.SenderChat != nil || msg.Sender == nil || msg.Sender.ID == 0 || msg.IsService() ||
		msg.PinnedMessage != nil || msg.TopicCreated != nil || msg.TopicClosed != nil ||
		msg.TopicEdited != nil || msg.TopicReopened != nil || msg.GeneralTopicHidden != nil ||
		msg.GeneralTopicUnhidden != nil || msg.VideoChatStarted != nil || msg.VideoChatEnded != nil ||
		msg.VideoChatScheduled != nil || msg.VideoChatParticipants != nil {
		return true
	}
	chatID := msg.Chat.ID
	userID := msg.Sender.ID
	count, recorded, err := a.rep.RecordChatMessage(chatID, userID, msg.ID)
	if err != nil {
		log.Printf("antispam chat=%d message=%d sender=%d action=skip_count_error error=%q", chatID, msg.ID, userID, err)
		return true
	}
	if !recorded {
		return false
	}
	original := spamMessageText(msg)
	if count > 1 || strings.TrimSpace(original) == "" || a.isTrusted(userID) {
		return true
	}

	admin, _, err := a.adminPermissions(bot, msg.Chat, msg.Sender)
	if err != nil {
		log.Printf("antispam chat=%d message=%d action=skip_admin_lookup_error error=%q", chatID, msg.ID, err)
		return true
	}
	if admin {
		return true
	}

	result := antispam.Classify(original, quotedMessage(msg, original))
	action := "none"
	banned := false
	switch {
	case !a.enforce:
		action = "observe"
	case result.Classification == antispam.Suspicious:
		action, err = a.sendAlert(bot, msg, original)
	case result.Classification == antispam.Spam:
		action, banned, err = a.ban(bot, msg, original, spamAutoBan)
	}
	details, _ := json.Marshal(result)
	log.Printf("antispam chat=%d message=%d sender=%d message_count=%d action=%s result=%s text=%q error=%q",
		chatID, msg.ID, userID, count, action, details, original, errorText(err))
	return !banned
}

func (a *Antispam) isTrusted(userID int64) bool {
	return userID == a.mainAdmin || slices.Contains(a.trustedUsers, userID)
}

func (a *Antispam) adminPermissions(bot tele.API, chat *tele.Chat, user *tele.User) (admin, canBan bool, err error) {
	if user.ID == a.mainAdmin {
		return true, true, nil
	}
	role, err := a.rep.GetAdminRole(user.ID)
	switch {
	case err == nil:
		return true, role == "senior", nil
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return false, false, err
	}
	member, err := bot.ChatMemberOf(chat, user)
	if err != nil {
		return false, false, err
	}
	switch member.Role {
	case tele.Creator:
		return true, true, nil
	case tele.Administrator:
		return true, member.Rights.CanRestrictMembers, nil
	}
	return slices.Contains(a.admins, user.ID), false, nil
}

func spamMessageText(msg *tele.Message) string {
	if msg.Text != "" {
		return msg.Text
	}
	return msg.Caption
}

func quotedMessage(msg *tele.Message, original string) bool {
	if msg.Origin != nil || msg.OriginalSender != nil || msg.OriginalChat != nil {
		return true
	}
	entities := msg.Entities
	if msg.Text == "" {
		entities = msg.CaptionEntities
	}
	for _, entity := range entities {
		if entity.Type != "blockquote" && entity.Type != "expandable_blockquote" {
			continue
		}
		// An embedded quote can carry the recruitment signals even if the
		// author adds a comment. The raw mixed-script rule still runs.
		if strings.TrimSpace(msg.EntityText(entity)) != "" {
			return true
		}
	}
	return strings.HasPrefix(strings.TrimSpace(original), ">")
}

func (a *Antispam) sendAlert(bot tele.API, msg *tele.Message, original string) (string, error) {
	reserved, err := a.rep.ReserveSpamAlert(msg.Chat.ID, spamAlertCooldown)
	if err != nil {
		return "alert_reservation_failed", err
	}
	if !reserved {
		return "alert_rate_limited", nil
	}

	mentions := html.EscapeString(textcases.AdminMentions(a.adminNames))
	if mentions == "" {
		adminIDs := slices.Clone(a.admins)
		if a.mainAdmin != 0 && !slices.Contains(adminIDs, a.mainAdmin) {
			adminIDs = append(adminIDs, a.mainAdmin)
		}
		if len(adminIDs) == 0 {
			members, err := bot.AdminsOf(msg.Chat)
			if err != nil {
				return "alert_admins_lookup_failed", err
			}
			for _, member := range members {
				if member.User != nil && !member.User.IsBot {
					adminIDs = append(adminIDs, member.User.ID)
				}
			}
		}
		for _, id := range adminIDs {
			if id > 0 {
				mentions += fmt.Sprintf(` <a href="tg://user?id=%d">Администратор</a>`, id)
			}
		}
	}
	if mentions == "" {
		return "alert_no_admin_mentions", nil
	}
	menu := &tele.ReplyMarkup{}
	menu.InlineKeyboard = [][]tele.InlineButton{{
		{Text: "Это бот!", Data: spamBotButton},
		{Text: "Это человек!", Data: spamHumanButton},
	}}
	sent, err := bot.Reply(msg, "Бот обнаружил потенциально спамное сообщение. Проверьте его.\n"+mentions,
		&tele.SendOptions{ThreadID: msg.ThreadID, ReplyMarkup: menu, ParseMode: tele.ModeHTML})
	if err != nil {
		return "alert_send_failed", err
	}
	err = a.rep.SaveSpamReview(&database.SpamReview{
		ChatID: msg.Chat.ID, AlertMessageID: sent.ID, SourceMessageID: msg.ID,
		SenderID: msg.Sender.ID, Text: original, SentAt: time.Unix(msg.Unixtime, 0),
	})
	if err != nil {
		if deleteErr := bot.Delete(sent); deleteErr != nil {
			return "alert_sent_without_review", errors.Join(err, deleteErr)
		}
		return "alert_removed_after_storage_error", err
	}
	return "alert_sent", nil
}

func (a *Antispam) ban(bot tele.API, msg *tele.Message, original, command string) (action string, banned bool, err error) {
	record := database.DeletedMessage{
		ChatID: msg.Chat.ID, MessageID: msg.ID, SenderID: msg.Sender.ID, SenderType: "user",
		Text: original, SentAt: time.Unix(msg.Unixtime, 0), BanCommand: command,
	}
	profile, countErr := a.rep.GetUser(msg.Sender.ID)
	if countErr == nil {
		record.MessageCount = &profile.MessageCount
	}
	err = a.rep.ArchiveSpamAndBan(&record, func() error {
		banErr := bot.Ban(msg.Chat, &tele.ChatMember{User: msg.Sender}, false)
		banned = banErr == nil
		if banErr != nil {
			return fmt.Errorf("Telegram ban: %w", banErr)
		}
		return nil
	})
	if !banned {
		return "ban_failed", false, errors.Join(err, countErr)
	}
	defer func() {
		sender := *msg.Sender
		if sender.Username == "" && sender.FirstName == "" && countErr == nil {
			sender.Username, sender.FirstName = profile.Username, profile.FirstName
		}
		text := decapitateBanText(userAppeal(&sender))
		if command == spamAutoBan {
			text += "\nКПСС бот всегда стоит на страже!"
		}
		if err := messages.SendTemporaryMessage(bot, msg.Chat, text, banNotificationLifetime,
			&tele.SendOptions{ThreadID: msg.ThreadID}); err != nil {
			log.Printf("antispam chat=%d message=%d action=ban_notification_failed error=%q", msg.Chat.ID, msg.ID, err)
		}
	}()
	if err != nil {
		// Telegram accepted the ban, but committing the database write failed.
		// The insert is idempotent if PostgreSQL did commit.
		if retryErr := a.rep.SaveDeletedMessage(&record); retryErr != nil {
			return "banned_archive_failed", true, errors.Join(err, retryErr, countErr)
		}
	}
	deleteErr := deleteSpamMessage(bot, msg)
	switch {
	case deleteErr != nil:
		action = "banned_archived_delete_failed"
	default:
		action = "banned_archived_deleted"
	}
	return action, true, errors.Join(err, countErr, deleteErr)
}

func deleteSpamMessage(bot tele.API, msg *tele.Message) error {
	err := bot.Delete(msg)
	if errors.Is(err, tele.ErrNotFoundToDelete) {
		return nil
	}
	return err
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func IsSpamReview(cb *tele.Callback) bool {
	return cb != nil && (cb.Data == spamBotButton || cb.Data == spamHumanButton)
}

func (a *Antispam) Review(c tele.Context) error {
	cb := c.Callback()
	respond := func(text string) error {
		return c.Respond(&tele.CallbackResponse{Text: text, ShowAlert: true})
	}
	if cb.Message == nil || cb.Message.Chat == nil || cb.Sender == nil ||
		!slices.Contains(a.allowedChats, cb.Message.Chat.ID) {
		return respond("Уведомление недоступно.")
	}
	chat := cb.Message.Chat
	admin, canBan, err := a.adminPermissions(c.Bot(), chat, cb.Sender)
	if err != nil {
		log.Printf("antispam review chat=%d alert=%d action=skip_admin_lookup_error error=%q", chat.ID, cb.Message.ID, err)
		return respond("Не удалось проверить права. Попробуйте позже.")
	}
	if !admin {
		return respond("Эта кнопка доступна только администраторам.")
	}
	if cb.Data == spamBotButton && !canBan {
		return respond("Для этого действия нужно право бана.")
	}
	if !a.enforce {
		return respond("Антиспам работает в режиме наблюдения.")
	}

	review, err := a.rep.GetSpamReview(chat.ID, cb.Message.ID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return respond("Уведомление недоступно.")
	}
	if err != nil {
		return err
	}
	if review.Decision != "" {
		return respond("Сообщение уже проверено.")
	}

	target := &tele.User{ID: review.SenderID}
	if cb.Data == spamBotButton {
		protected, _, err := a.adminPermissions(c.Bot(), chat, target)
		if err != nil {
			return respond("Не удалось проверить отправителя. Попробуйте позже.")
		}
		if protected || a.isTrusted(target.ID) {
			return respond("Отправитель защищён от бана антиспамом.")
		}
	}

	claimID := rand.Text()
	claimed, err := a.rep.ClaimSpamReview(review, claimID)
	if err != nil {
		return err
	}
	if !claimed {
		return respond("Сообщение уже проверено или проверяется.")
	}

	decision, action := "human", "alert_deleted"
	if cb.Data == spamBotButton {
		message := &tele.Message{ID: review.SourceMessageID, Chat: chat, Sender: target,
			ThreadID: cb.Message.ThreadID, Unixtime: review.SentAt.Unix()}
		if original := cb.Message.ReplyTo; original != nil && original.ID == message.ID {
			if original.Sender != nil && original.Sender.ID == target.ID {
				message.Sender = original.Sender
			}
			if message.ThreadID == 0 {
				message.ThreadID = original.ThreadID
			}
		}
		var banned bool
		action, banned, err = a.ban(c.Bot(), message, review.Text, "antispam:admin_review")
		if banned {
			decision = "bot"
		} else {
			decision = ""
		}
	}
	if decision != "" {
		if deleteErr := deleteSpamMessage(c.Bot(), cb.Message); deleteErr != nil {
			err = errors.Join(err, deleteErr)
			if decision == "human" {
				action, decision = "alert_delete_failed", ""
			} else {
				action += "_alert_delete_failed"
			}
		}
	}
	err = errors.Join(err, a.rep.FinishSpamReview(review, claimID, decision))
	log.Printf("antispam review chat=%d message=%d alert=%d sender=%d reviewer=%d action=%s decision=%q error=%q",
		chat.ID, review.SourceMessageID, cb.Message.ID, target.ID, cb.Sender.ID, action, decision, errorText(err))
	if err != nil {
		return respond("При модерации произошла ошибка. Проверьте результат.")
	}
	return c.Respond()
}
