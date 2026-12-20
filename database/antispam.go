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

func (p *PostgresRepository) RecordSpamJoin(chatID, userID int64, joinID int, session string) error {
	return p.db.Transaction(func(tx *gorm.DB) error {
		// Register only accounts absent from the whole database, including
		// soft-deleted profiles. Claiming the profile and join is atomic.
		var known int
		if err := tx.Model(&SpamChatHistory{}).Where("user_id = ?", userID).
			Limit(1).Select("1").Scan(&known).Error; err != nil || known != 0 {
			return err
		}
		created := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&User{UserID: userID})
		if created.Error != nil || created.RowsAffected == 0 {
			return created.Error
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&SpamChatHistory{
			ChatID: chatID, UserID: userID, JoinMessageID: joinID, Session: session,
		}).Error
	})
}

// ObserveSpamMessage records even non-text updates and consumes eligibility
// once. A row created by a message before a known join is never eligible.
func (p *PostgresRepository) ObserveSpamMessage(chatID, userID int64, messageID int, session string) (bool, error) {
	var history SpamChatHistory
	result := p.db.Raw(`
		INSERT INTO spam_chat_histories (chat_id, user_id, join_message_id, first_message_id, session)
		VALUES (?, ?, 0, ?, '')
		ON CONFLICT (chat_id, user_id) DO UPDATE SET first_message_id = EXCLUDED.first_message_id
		WHERE spam_chat_histories.first_message_id = 0
		RETURNING join_message_id, session`, chatID, userID, messageID).Scan(&history)
	if result.Error != nil || history.Session != session || history.JoinMessageID == 0 || history.JoinMessageID >= messageID {
		return false, result.Error
	}
	var archived int64
	err := p.db.Model(&DeletedMessage{}).
		Where("chat_id = ? AND sender_type = ? AND sender_id = ? AND message_id <= ?", chatID, "user", userID, messageID).
		Limit(1).Select("1").Scan(&archived).Error
	return archived == 0 && err == nil, err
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
