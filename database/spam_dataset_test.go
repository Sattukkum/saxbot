package database

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TEST_DATABASE_DSN должен указывать на PostgreSQL с правом создания схем.
// Все таблицы теста изолированы во временной схеме.
func TestSpamDatasetIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_DSN to run PostgreSQL integration tests")
	}
	config := &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)}
	adminDB, err := gorm.Open(postgres.Open(dsn), config)
	if err != nil {
		t.Fatal(err)
	}
	adminSQL, err := adminDB.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { adminSQL.Close() })
	schema := fmt.Sprintf("spam_dataset_test_%d", time.Now().UnixNano())
	if err := adminDB.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := adminDB.Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
			t.Error(err)
		}
	})
	db, err := gorm.Open(postgres.Open(dsn+" search_path="+schema), config)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	sqlDB.SetMaxOpenConns(8)
	if err := AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	rep := NewPostgresRepository(db)

	t.Run("concurrent creation and increments", func(t *testing.T) {
		var wg sync.WaitGroup
		for range 12 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := rep.GetUser(123); err != nil {
					t.Error(err)
					return
				}
				for range 5 {
					if err := rep.UpdateUserMessageCount(123, 1); err != nil {
						t.Error(err)
					}
				}
			}()
		}
		wg.Wait()
		if count, err := rep.GetUserMessageCount(123); err != nil || count != 60 {
			t.Fatalf("count=%d, err=%v; want 60", count, err)
		}
	})

	t.Run("stale profile save preserves count", func(t *testing.T) {
		user, err := rep.GetUser(123)
		if err != nil {
			t.Fatal(err)
		}
		if err := rep.UpdateUserMessageCount(user.UserID, 1); err != nil {
			t.Fatal(err)
		}
		user.Status = "banned"
		if err := rep.SaveUser(&user); err != nil {
			t.Fatal(err)
		}
		stored, err := rep.GetUser(user.UserID)
		if err != nil || stored.MessageCount != 61 || stored.Status != "banned" {
			t.Fatalf("stored=%+v, err=%v", stored, err)
		}
	})

	t.Run("ordered messages count across chats and preserve legacy history", func(t *testing.T) {
		wantCount := func(chatID, userID int64, messageID, want int, wantRecorded bool) {
			t.Helper()
			count, recorded, err := rep.RecordChatMessage(chatID, userID, messageID)
			if err != nil || count != want || recorded != wantRecorded {
				t.Fatalf("message %d: count=%d recorded=%v err=%v, want %d and %v", messageID, count, recorded, err, want, wantRecorded)
			}
		}
		wantCount(-501, 301, 101, 1, true)
		wantCount(-501, 301, 101, 0, false)
		wantCount(-501, 301, 102, 2, true)
		wantCount(-501, 301, 101, 0, false)
		wantCount(-502, 301, 101, 3, true)
		legacy := SpamChatHistory{ChatID: -501, UserID: 302, JoinMessageID: 50, FirstMessageID: 51, Session: "old"}
		if err := db.Create(&User{UserID: legacy.UserID, MessageCount: 7}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&legacy).Error; err != nil {
			t.Fatal(err)
		}
		wantCount(-501, 302, 51, 0, false)
		wantCount(-501, 302, 104, 8, true)
	})

	t.Run("concurrent duplicate messages, alerts and review claims", func(t *testing.T) {
		review := SpamReview{ChatID: -501, AlertMessageID: 115, SenderID: 306, SourceMessageID: 101, Text: "ad"}
		if err := rep.SaveSpamReview(&review); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		outcomes := make(chan [3]bool, 8)
		for i := range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, recorded, err := rep.RecordChatMessage(-501, 306, 101)
				if err != nil {
					t.Error(err)
				}
				alert, err := rep.ReserveSpamAlert(-501, time.Minute)
				if err != nil {
					t.Error(err)
				}
				claim, err := rep.ClaimSpamReview(review, fmt.Sprintf("claim-%d", i))
				if err != nil {
					t.Error(err)
				}
				if claim {
					if err := rep.FinishSpamReview(review, fmt.Sprintf("claim-%d", i), "human"); err != nil {
						t.Error(err)
					}
				}
				outcomes <- [3]bool{recorded, alert, claim}
			}()
		}
		wg.Wait()
		close(outcomes)
		var counts [3]int
		for row := range outcomes {
			for i, ok := range row {
				if ok {
					counts[i]++
				}
			}
		}
		if counts != [3]int{1, 1, 1} {
			t.Fatalf("success counts = %v, want one per action", counts)
		}
		if count, err := rep.GetUserMessageCount(306); err != nil || count != 1 {
			t.Fatalf("duplicate messages changed count to %d, err=%v", count, err)
		}
	})

	t.Run("archive rolls back when Telegram rejects ban", func(t *testing.T) {
		expected := errors.New("ban rejected")
		message := DeletedMessage{ChatID: -501, MessageID: 200, SenderID: 301, SenderType: "user", Text: "ad"}
		if err := rep.ArchiveSpamAndBan(&message, func() error { return expected }); !errors.Is(err, expected) {
			t.Fatalf("got %v, want %v", err, expected)
		}
		var count int64
		if err := db.Model(&DeletedMessage{}).Where("chat_id = ?", -501).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("count=%d, err=%v", count, err)
		}
	})

	t.Run("failed delivery retains snapshot and success removes only snapshot", func(t *testing.T) {
		makeMessage := func(id int) *DeletedMessage {
			return &DeletedMessage{ChatID: -100, MessageID: id, SenderID: 123, SenderType: "user", Text: "spam"}
		}
		if err := rep.SaveDeletedMessage(makeMessage(1)); err != nil {
			t.Fatal(err)
		}
		// Повторная команда бана не должна дублировать пример.
		if err := rep.SaveDeletedMessage(makeMessage(1)); err != nil {
			t.Fatal(err)
		}
		deliveryErr := errors.New("Telegram unavailable")
		err := rep.ExportDeletedMessages(func(records []DeletedMessage) error {
			if len(records) != 1 {
				t.Fatalf("got %d records, want 1", len(records))
			}
			return deliveryErr
		})
		if !errors.Is(err, deliveryErr) {
			t.Fatalf("got %v, want delivery error", err)
		}
		err = rep.ExportDeletedMessages(func(records []DeletedMessage) error {
			if len(records) != 1 || records[0].MessageID != 1 {
				t.Fatalf("snapshot lost after failed delivery: %+v", records)
			}
			return rep.SaveDeletedMessage(makeMessage(2))
		})
		if err != nil {
			t.Fatal(err)
		}
		err = rep.ExportDeletedMessages(func(records []DeletedMessage) error {
			if len(records) != 1 || records[0].MessageID != 2 {
				t.Fatalf("newly arrived message lost: %+v", records)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		var remaining int64
		if err := db.Model(&DeletedMessage{}).Count(&remaining).Error; err != nil || remaining != 0 {
			t.Fatalf("remaining=%d, err=%v", remaining, err)
		}
	})

	t.Run("cleanup failure rolls back every batch", func(t *testing.T) {
		records := make([]DeletedMessage, 1001)
		for i := range records {
			records[i] = DeletedMessage{ChatID: -200, MessageID: i + 1, SenderID: 123, SenderType: "user", Text: "spam"}
		}
		if err := db.Create(&records).Error; err != nil {
			t.Fatal(err)
		}
		// Ошибка на последней записи должна откатить и предыдущую пачку.
		if err := db.Exec(`CREATE FUNCTION reject_test_delete() RETURNS trigger AS $$
			BEGIN
				IF OLD.message_id = 1001 THEN RAISE EXCEPTION 'test cleanup failure'; END IF;
				RETURN OLD;
			END;
			$$ LANGUAGE plpgsql`).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec(`CREATE TRIGGER reject_test_delete BEFORE DELETE ON deleted_messages
			FOR EACH ROW EXECUTE FUNCTION reject_test_delete()`).Error; err != nil {
			t.Fatal(err)
		}
		if err := rep.ExportDeletedMessages(func([]DeletedMessage) error { return nil }); err == nil {
			t.Fatal("expected cleanup failure")
		}
		var remaining int64
		if err := db.Model(&DeletedMessage{}).Count(&remaining).Error; err != nil || remaining != 1001 {
			t.Fatalf("remaining=%d, err=%v; want all 1001 records retained", remaining, err)
		}
		if err := db.Exec("DROP TRIGGER reject_test_delete ON deleted_messages").Error; err != nil {
			t.Fatal(err)
		}
		if err := rep.ExportDeletedMessages(func([]DeletedMessage) error { return nil }); err != nil {
			t.Fatal(err)
		}
	})
}
