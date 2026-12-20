package database

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (p *PostgresRepository) SaveDeletedMessage(message *DeletedMessage) error {
	return saveDeletedMessage(p.db, message)
}

func saveDeletedMessage(db *gorm.DB, message *DeletedMessage) error {
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(message).Error
}

// ArchiveSpamAndBan verifies that the archive accepts the original before
// invoking Telegram. A rejected ban rolls back the archive insert.
func (p *PostgresRepository) ArchiveSpamAndBan(message *DeletedMessage, ban func() error) error {
	return p.db.Transaction(func(tx *gorm.DB) error {
		if err := saveDeletedMessage(tx, message); err != nil {
			return fmt.Errorf("archive spam: %w", err)
		}
		return ban()
	})
}

// ExportDeletedMessages удаляет только переданный снимок после успешной доставки.
// Ошибки доставки или очистки оставляют данные для повторной выгрузки.
func (p *PostgresRepository) ExportDeletedMessages(deliver func([]DeletedMessage) error) error {
	p.deletedMessagesExportMu.Lock()
	defer p.deletedMessagesExportMu.Unlock()

	var messages []DeletedMessage
	if err := p.db.Order("id").Find(&messages).Error; err != nil {
		return fmt.Errorf("failed to read deleted messages: %w", err)
	}
	if err := deliver(messages); err != nil {
		return err
	}
	return p.db.Transaction(func(tx *gorm.DB) error {
		for start := 0; start < len(messages); start += 1000 {
			end := min(start+1000, len(messages))
			ids := make([]uint64, 0, end-start)
			for _, message := range messages[start:end] {
				ids = append(ids, message.ID)
			}
			if err := tx.Where("id IN ?", ids).Delete(&DeletedMessage{}).Error; err != nil {
				return fmt.Errorf("failed to clear exported messages: %w", err)
			}
		}
		return nil
	})
}
