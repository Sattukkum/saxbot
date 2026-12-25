package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	"saxbot/database"

	tele "gopkg.in/telebot.v4"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type spamTransport func(*http.Request) (*http.Response, error)

func (f spamTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAntispamTelegramFlow(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_DSN to run PostgreSQL integration tests")
	}
	config := &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)}
	adminDB, err := gorm.Open(postgres.Open(dsn), config)
	if err != nil {
		t.Fatal(err)
	}
	sql, err := adminDB.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sql.Close() })
	schema := fmt.Sprintf("spam_handler_test_%d", time.Now().UnixNano())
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
	sql, err = db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sql.Close() })
	if err := database.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	rep := database.NewPostgresRepository(db)

	chat := &tele.Chat{ID: -1001, Type: tele.ChatSuperGroup}
	otherChat := &tele.Chat{ID: -1002, Type: tele.ChatSuperGroup}
	type call struct {
		method string
		body   map[string]any
	}
	var calls []call
	bot, err := tele.NewBot(tele.Settings{Offline: true, Client: &http.Client{
		Transport: spamTransport(func(r *http.Request) (*http.Response, error) {
			method := path.Base(r.URL.Path)
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				return nil, err
			}
			calls = append(calls, call{method, body})
			result := "true"
			switch method {
			case "getChatMember":
				result = `{"user":{"id":500},"status":"member"}`
			case "sendMessage":
				result = fmt.Sprintf(`{"message_id":%d,"chat":{"id":%v,"type":"supergroup"}}`, 900+len(calls), body["chat_id"])
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":` + result + `}`))}, nil
		}),
	}})
	if err != nil {
		t.Fatal(err)
	}
	bot.Me = &tele.User{ID: 800, IsBot: true}
	filter := NewAntispam(rep, []int64{chat.ID, otherChat.ID}, nil, []int64{55}, []string{"chatadmin"}, 60, false)
	updateID := 1000
	deliver := func(msg *tele.Message) bool {
		t.Helper()
		updateID++
		return filter.Filter(bot, &tele.Update{ID: updateID, Message: msg})
	}
	makeMessage := func(chat *tele.Chat, id int, userID int64, text string) *tele.Message {
		return &tele.Message{Chat: chat, ID: id, Sender: &tele.User{ID: userID}, Text: text, Unixtime: time.Now().Unix()}
	}
	const spam = "Помогу сейчас с деньгами каждому. Кидайте в ЛС +"
	const paidOffer = "Есть дело на пару часов, отплата от 3000р"
	const suspicious = "Есть работа. Пишите в ЛС."
	if !deliver(makeMessage(chat, 2, 51, spam)) || len(calls) != 1 || calls[0].method != "getChatMember" {
		t.Fatalf("observe mode performed moderation: %+v", calls)
	}
	filter.enforce = true
	calls = nil
	photo := makeMessage(chat, 4, 52, "")
	photo.Photo = &tele.Photo{}
	if !deliver(photo) || !deliver(makeMessage(otherChat, 5, 52, spam)) || len(calls) != 0 {
		t.Fatalf("message after a captionless photo was evaluated: %+v", calls)
	}
	if !deliver(makeMessage(chat, 8, 55, spam)) || len(calls) != 0 {
		t.Fatalf("trusted author was evaluated: %+v", calls)
	}
	caption := makeMessage(chat, 10, 54, "")
	caption.Photo, caption.Caption = &tele.Photo{}, paidOffer
	caption.ThreadID, caption.Sender.Username = 4, "autobanned"
	if deliver(caption) || deliver(caption) || len(calls) != 4 || calls[1].method != "kickChatMember" ||
		calls[2].method != "deleteMessage" || calls[3].method != "sendMessage" {
		t.Fatalf("first caption or duplicate handled incorrectly: %+v", calls)
	}
	assertBanNotice := func(notice call, chatID int64, threadID int, text string) {
		t.Helper()
		if notice.method != "sendMessage" || notice.body["chat_id"] != fmt.Sprint(chatID) ||
			notice.body["message_thread_id"] != fmt.Sprint(threadID) || notice.body["text"] != text {
			t.Fatalf("unexpected ban notice: %+v", notice)
		}
		if notice.body["reply_parameters"] != nil || notice.body["reply_to_message_id"] != nil {
			t.Fatalf("ban notice replies to another message: %+v", notice)
		}
	}
	assertBanNotice(calls[3], chat.ID, 4, "Мертвый панк выгоняет @autobanned из чатика. Жалким позерам тут не место!\nСработал автобан.")

	if _, err := rep.GetUser(56); err != nil {
		t.Fatal(err)
	}
	firstAlert := makeMessage(chat, 12, 56, "Приветики, есть тут парочка желающих помыть панорамные окна в частом доме знакомой? За 1 окно - 1.200, пишите в лс")
	firstAlert.ThreadID = 3
	if !deliver(firstAlert) || deliver(firstAlert) || calls[len(calls)-1].method != "sendMessage" {
		t.Fatalf("suspicious update flow: %+v", calls)
	}
	lastCall := calls[len(calls)-1]
	alertID := 900 + len(calls)
	rendered, _ := json.Marshal(lastCall.body)
	for _, part := range []string{"chatadmin", spamBotButton, spamHumanButton, "reply", "12", "message_thread_id"} {
		if !strings.Contains(string(rendered), part) {
			t.Errorf("alert is missing %q: %s", part, rendered)
		}
	}
	deliver(makeMessage(chat, 14, 57, suspicious))
	if calls[len(calls)-1].method != "getChatMember" {
		t.Fatalf("another alert escaped the cooldown: %+v", calls)
	}

	junior, err := rep.GetUser(61)
	if err != nil {
		t.Fatal(err)
	}
	if err := rep.SaveAdmin(junior, "junior"); err != nil {
		t.Fatal(err)
	}
	review := func(alert *tele.Message, reviewer int64, button string) {
		t.Helper()
		ctx := bot.NewContext(tele.Update{Callback: &tele.Callback{
			ID: "callback", Sender: &tele.User{ID: reviewer}, Data: button,
			Message: alert,
		}})
		if err := filter.Review(ctx); err != nil {
			t.Fatal(err)
		}
	}
	alert := &tele.Message{ID: alertID, Chat: chat, ThreadID: firstAlert.ThreadID}
	review(alert, 62, spamHumanButton)
	if last := calls[len(calls)-1]; last.method != "answerCallbackQuery" || last.body["show_alert"] != true {
		t.Fatalf("unauthorized button did not show alert: %+v", last)
	}
	review(alert, 61, spamBotButton)
	if last := calls[len(calls)-1]; last.body["text"] != "Для этого действия нужно право бана." {
		t.Fatalf("junior can ban: %+v", last)
	}
	review(alert, 61, spamHumanButton)
	if deletion := calls[len(calls)-2]; deletion.method != "deleteMessage" || deletion.body["message_id"] != fmt.Sprint(alertID) {
		t.Fatalf("human decision didn't delete the alert: %+v", deletion)
	}

	secondSource := makeMessage(otherChat, 2, 58, suspicious)
	secondSource.ThreadID, secondSource.Sender.FirstName = 7, "Имя"
	deliver(secondSource)
	secondAlertID := 900 + len(calls)
	secondAlert := &tele.Message{ID: secondAlertID, Chat: otherChat, ThreadID: 7, ReplyTo: secondSource}
	review(secondAlert, 60, spamBotButton)
	last := calls[len(calls)-5:]
	if last[0].method != "kickChatMember" || last[1].method != "deleteMessage" ||
		last[3].method != "deleteMessage" || last[4].method != "answerCallbackQuery" {
		t.Fatalf("review ban flow: %+v", last)
	}
	assertBanNotice(last[2], otherChat.ID, 7, "Мертвый панк выгоняет Имя из чатика. Жалким позерам тут не место!")
	if err := rep.ExportDeletedMessages(func(records []database.DeletedMessage) error {
		if len(records) != 2 || records[0].Text != paidOffer || records[0].BanCommand != "antispam:auto" ||
			records[1].Text != suspicious || records[1].BanCommand != "antispam:admin_review" ||
			records[0].MessageCount == nil || *records[0].MessageCount != 1 ||
			records[1].MessageCount == nil || *records[1].MessageCount != 1 {
			t.Fatalf("unexpected archive: %+v", records)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
