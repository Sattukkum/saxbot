package handlers

import (
	"bytes"
	"encoding/csv"
	"errors"
	"saxbot/database"
	"testing"
)

func TestDeletedMessagesCSVRoundTrip(t *testing.T) {
	zero := 0
	text := "Доход, \"гарантирован\"!\nПиши мне 🚀"
	var buffer bytes.Buffer
	err := writeDeletedMessagesCSV(&buffer, []database.DeletedMessage{
		{ID: 1, SenderType: "user", Text: text, MessageCount: &zero},
		{ID: 2, SenderType: "channel", Text: "подпись к медиа"},
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buffer).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || len(rows[0]) != 10 {
		t.Fatalf("unexpected CSV structure: %+v", rows)
	}
	if rows[1][5] != text || rows[1][6] != "0" || rows[2][6] != "" {
		t.Fatalf("text or count corrupted: %+v", rows)
	}
}

type failingCSVWriter struct{}

func (failingCSVWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestDeletedMessagesCSVWriteError(t *testing.T) {
	if err := writeDeletedMessagesCSV(failingCSVWriter{}, nil); err == nil {
		t.Fatal("expected error flushing CSV")
	}
}
