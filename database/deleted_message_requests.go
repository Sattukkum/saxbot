package database

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (p *PostgresRepository) SaveDeletedMessage(message *DeletedMessage) error {
	return p.db.Clauses(clause.OnConflict{DoNothing: true}).Create(message).Error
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
