package database

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SpamChatHistory struct {
	ChatID         int64  `gorm:"primaryKey;autoIncrement:false"`
	UserID         int64  `gorm:"primaryKey;autoIncrement:false;index"`
	JoinMessageID  int    `gorm:"not null"`
	FirstMessageID int    `gorm:"not null"`
	Session        string `gorm:"not null"`
	LastMessageID  int    `gorm:"not null;default:0"`
}

type SpamAlertCooldown struct {
	ChatID int64     `gorm:"primaryKey;autoIncrement:false"`
	NextAt time.Time `gorm:"not null"`
}

type SpamReview struct {
	ChatID          int64  `gorm:"primaryKey;autoIncrement:false"`
	AlertMessageID  int    `gorm:"primaryKey;autoIncrement:false"`
	SourceMessageID int    `gorm:"not null"`
	SenderID        int64  `gorm:"not null"`
	Text            string `gorm:"type:text;not null"`
	SentAt          time.Time
	Decision        string `gorm:"not null"`
	ClaimID         string `gorm:"not null"`
	ClaimedUntil    time.Time
}

// RecordChatMessage counts an ordered message once and returns the user's
// total across allowed chats, including this message.
func (p *PostgresRepository) RecordChatMessage(chatID, userID int64, messageID int) (count int, recorded bool, err error) {
	err = p.db.Transaction(func(tx *gorm.DB) error {
		// The old first-message ID also identifies an already observed update.
		history := tx.Exec(`
			INSERT INTO spam_chat_histories (chat_id, user_id, join_message_id, first_message_id, session, last_message_id)
			VALUES (?, ?, 0, 0, '', ?)
			ON CONFLICT (chat_id, user_id) DO UPDATE SET last_message_id = EXCLUDED.last_message_id
			WHERE EXCLUDED.last_message_id > GREATEST(spam_chat_histories.last_message_id, spam_chat_histories.first_message_id)`,
			chatID, userID, messageID)
		if history.Error != nil || history.RowsAffected == 0 {
			return history.Error
		}

		user := User{UserID: userID, MessageCount: 1}
		result := tx.Clauses(
			clause.OnConflict{
				Columns: []clause.Column{{Name: "user_id"}},
				DoUpdates: clause.Assignments(map[string]any{
					"message_count": gorm.Expr("COALESCE(users.message_count, 0) + 1"),
					"updated_at":    gorm.Expr("EXCLUDED.updated_at"),
				}),
				Where: clause.Where{Exprs: []clause.Expression{gorm.Expr("users.deleted_at IS NULL")}},
			},
			clause.Returning{Columns: []clause.Column{{Name: "message_count"}}},
		).Create(&user)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		count, recorded = user.MessageCount, true
		return nil
	})
	return count, recorded, err
}

func (p *PostgresRepository) ReserveSpamAlert(chatID int64, cooldown time.Duration) (bool, error) {
	result := p.db.Exec(`
		INSERT INTO spam_alert_cooldowns (chat_id, next_at)
		VALUES (?, CURRENT_TIMESTAMP + ? * INTERVAL '1 second')
		ON CONFLICT (chat_id) DO UPDATE SET next_at = EXCLUDED.next_at
		WHERE spam_alert_cooldowns.next_at <= CURRENT_TIMESTAMP`, chatID, cooldown.Seconds())
	return result.RowsAffected == 1, result.Error
}

func (p *PostgresRepository) SaveSpamReview(review *SpamReview) error {
	return p.db.Create(review).Error
}

func (p *PostgresRepository) GetSpamReview(chatID int64, alertID int) (SpamReview, error) {
	var review SpamReview
	err := p.db.First(&review, "chat_id = ? AND alert_message_id = ?", chatID, alertID).Error
	return review, err
}

func (p *PostgresRepository) ClaimSpamReview(review SpamReview, claimID string) (bool, error) {
	result := p.db.Model(&SpamReview{}).
		Where("chat_id = ? AND alert_message_id = ? AND decision = ''", review.ChatID, review.AlertMessageID).
		Where("claim_id = '' OR claimed_until <= CURRENT_TIMESTAMP").
		Updates(map[string]any{"claim_id": claimID, "claimed_until": gorm.Expr("CURRENT_TIMESTAMP + INTERVAL '2 minutes'")})
	return result.RowsAffected == 1, result.Error
}

func (p *PostgresRepository) FinishSpamReview(review SpamReview, claimID, decision string) error {
	result := p.db.Model(&SpamReview{}).
		Where("chat_id = ? AND alert_message_id = ? AND claim_id = ?", review.ChatID, review.AlertMessageID, claimID).
		Updates(map[string]any{"decision": decision, "claim_id": "", "claimed_until": nil})
	return result.Error
}
