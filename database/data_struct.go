package database

import (
	"time"

	"gorm.io/gorm"
)

// User представляет пользователя бота в Postgres
type User struct {
	UserID       int64          `gorm:"primaryKey" json:"user_id"`
	FirstName    string         `gorm:"size:255" json:"first_name"`
	Username     string         `gorm:"size:255" json:"username"`
	Warns        int            `gorm:"default:0" json:"warns"`
	Status       string         `gorm:"size:50;default:'active'" json:"status"`
	MessageCount int            `gorm:"default:0" json:"message_count"`
	MutedUntil   time.Time      `gorm:"default:null" json:"muted_until"`
	Birthday     time.Time      `gorm:"default:null" json:"birthday"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`
}

// DeletedMessage хранит примеры сообщений, удаленных командами бана.
type DeletedMessage struct {
	ID           uint64 `gorm:"primaryKey"`
	ChatID       int64  `gorm:"not null;uniqueIndex:idx_deleted_message;index:idx_deleted_sender"`
	MessageID    int    `gorm:"not null;uniqueIndex:idx_deleted_message"`
	SenderID     int64  `gorm:"not null;index:idx_deleted_sender"`
	SenderType   string `gorm:"not null"`
	Text         string `gorm:"type:text;not null"`
	MessageCount *int
	SentAt       time.Time
	BanCommand   string `gorm:"type:text"`
	CreatedAt    time.Time
}

// Channel представляет каналы в Postgres
type Channel struct {
	SenderChatID int64          `gorm:"PrimaryKey" json:"sender_chat_id"`
	Title        string         `gorm:"size:255" json:"title"`
	Warns        int            `gorm:"default:0" json:"warns"`
	Status       string         `gorm:"size:50;default:'active'" json:"status"`
	MutedUntil   time.Time      `gorm:"default:null" json:"muted_until"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`
}

// Quiz представляет данные квиза в Postgres
type Quiz struct {
	ID         uint           `gorm:"primaryKey" json:"id"`
	Date       time.Time      `gorm:"uniqueIndex;not null" json:"date"` // Дата квиза (без времени)
	Quote      string         `gorm:"type:text" json:"quote"`
	SongName   string         `gorm:"size:500" json:"song_name"`
	QuizTime   time.Time      `gorm:"not null" json:"quiz_time"` // Время проведения квиза
	IsActive   bool           `gorm:"default:true" json:"is_active"`
	WinnerID   int64          `gorm:"default:0" json:"winner_id"`
	Winner     User           `gorm:"foreignKey:WinnerID;references:UserID" json:"winner,omitempty"`
	IsClip     bool           `gorm:"default:false" json:"is_clip"`
	ScreenPath string         `gorm:"size:500" json:"screen_path"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`
}

// Admin представляет админов в Postgres
type Admin struct {
	ID        int64  `gorm:"primaryKey" json:"id"`
	User      User   `gorm:"foreignKey:ID;references:UserID" json:"admin,omitempty"`
	AdminRole string `gorm:"size:500,default:'junior'" json:"admin_role"` // Два уровня - junior и senior. Отличаются возможностью банить
}

type Audio struct {
	ID          int    `gorm:"primaryKey" json:"id"`
	AlbumID     int    `gorm:"not null" json:"album_id"`
	TrackNumber int    `gorm:"not null" json:"track_number"` // Порядковый номер трека в альбоме
	Name        string `gorm:"size:500" json:"name"`
	Description string `gorm:"type:text" json:"description"`
	FileID      string `gorm:"type:text" json:"file_id"`
	UniqueID    string `gorm:"type:text" json:"unique_id"`
	ClipURL     string `gorm:"type:text" json:"clip_url"`
}

type Horoscope struct {
	ID          int    `gorm:"primaryKey" json:"id"`
	Aries       string `gorm:"type:text" json:"aries"`
	Taurus      string `gorm:"type:text" json:"taurus"`
	Gemini      string `gorm:"type:text" json:"gemini"`
	Cancer      string `gorm:"type:text" json:"cancer"`
	Leo         string `gorm:"type:text" json:"leo"`
	Virgo       string `gorm:"type:text" json:"virgo"`
	Libra       string `gorm:"type:text" json:"libra"`
	Scorpio     string `gorm:"type:text" json:"scorpio"`
	Sagittarius string `gorm:"type:text" json:"sagittarius"`
	Capricorn   string `gorm:"type:text" json:"capricorn"`
	Aquarius    string `gorm:"type:text" json:"aquarius"`
	Pisces      string `gorm:"type:text" json:"pisces"`
}

func (User) TableName() string {
	return "users"
}

func (Channel) TableName() string {
	return "channels"
}

func (Quiz) TableName() string {
	return "quizzes"
}

func (Admin) TableName() string {
	return "admins"
}

func (Audio) TableName() string {
	return "audios"
}

func (Horoscope) TableName() string {
	return "horoscopes"
}
