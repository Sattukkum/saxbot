package environment

import (
	"log"
	"os"
	"strconv"
	"strings"
)

type MainEnvironment struct {
	Token        string
	AllowedChats []int64
	Admins       []int64
	MainAdminID  int64
	// KatyaID             int64
	AdminsUsernames      []string
	QuizChatID           int64
	HoroscopChannelLink  string
	AntispamEnforce      bool
	AntispamTrustedUsers []int64
}

type PostgreSQLEnvironment struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
	SSLMode  string
}

type DataEnvironment struct {
	YandexLink  string
	YoutubeLink string
	VkLink      string
	DonateLink  string
	BoostLink   string
	ConcertLink string
}

func GetMainEnvironment() MainEnvironment {

	allowedChats := getAllowedChats()
	admins := GetAdmins()
	quizChatID := getQuizChatID()
	adminUsernames := getAdminsUsernames()
	mainAdminID := getMainAdminID()
	// katyaID := getKatyaID()
	horoscopChannelLink := getHoroscopChannelLink()
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("ANTISPAM_MODE")))
	if mode != "" && mode != "observe" && mode != "enforce" {
		log.Printf("Неизвестный ANTISPAM_MODE %q, используется observe", mode)
	}

	return MainEnvironment{
		Token:           os.Getenv("BOT_TOKEN"),
		AllowedChats:    allowedChats,
		Admins:          admins,
		AdminsUsernames: adminUsernames,
		QuizChatID:      quizChatID,
		MainAdminID:     mainAdminID,
		// KatyaID:             katyaID,
		HoroscopChannelLink:  horoscopChannelLink,
		AntispamEnforce:      mode == "enforce",
		AntispamTrustedUsers: getTelegramIDs("ANTISPAM_TRUSTED_USERS"),
	}
}

func GetDataEnvironment() DataEnvironment {
	return DataEnvironment{
		YandexLink:  os.Getenv("YANDEX_LINK"),
		YoutubeLink: os.Getenv("YOUTUBE_LINK"),
		VkLink:      os.Getenv("VK_LINK"),
		DonateLink:  os.Getenv("DONATE_LINK"),
		BoostLink:   os.Getenv("BOOST_LINK"),
		ConcertLink: os.Getenv("CONCERT_LINK"),
	}
}

func GetPostgreSQLEnvironment() PostgreSQLEnvironment {
	portStr := os.Getenv("POSTGRES_PORT")
	port, err := strconv.Atoi(portStr)
	if err != nil || port == 0 {
		port = 5432 //default value
	}

	host := os.Getenv("POSTGRES_HOST")
	if host == "" {
		host = "localhost"
	}

	user := os.Getenv("POSTGRES_USER")
	if user == "" {
		user = "saxbot"
	}

	database := os.Getenv("POSTGRES_DB")
	if database == "" {
		database = "saxbot"
	}

	sslmode := os.Getenv("POSTGRES_SSLMODE")
	if sslmode == "" {
		sslmode = "disable"
	}

	password := os.Getenv("POSTGRES_PASSWORD")
	if password == "" {
		panic("POSTGRES_PASSWORD environment variable is empty")
	}

	return PostgreSQLEnvironment{
		Host:     host,
		Port:     port,
		User:     user,
		Password: password,
		Database: database,
		SSLMode:  sslmode,
	}
}

func getAllowedChats() []int64 {
	return getTelegramIDs("ALLOWED_CHATS")
}

func getTelegramIDs(name string) []int64 {
	var ids []int64
	for part := range strings.SplitSeq(os.Getenv(name), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			log.Printf("Ошибка парсинга %s %q: %v", name, part, err)
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

func GetAdmins() []int64 {
	admins := os.Getenv("ADMINS")
	if admins == "" {
		log.Printf("ADMINS environment variable is empty")
		return []int64{}
	}
	adminInts := make([]int, 0)
	for s := range strings.SplitSeq(admins, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if adminInt, err := strconv.Atoi(s); err == nil {
			adminInts = append(adminInts, adminInt)
		}
	}
	adminInts64 := make([]int64, 0)
	for _, adminInt := range adminInts {
		adminInts64 = append(adminInts64, int64(adminInt))
	}
	return adminInts64
}

func getAdminsUsernames() []string {
	adminsUsernames := os.Getenv("ADMINS_USERNAMES")
	if adminsUsernames == "" {
		log.Println("ADMINS_USERNAMES environment variable is empty")
		return []string{}
	}
	adminsUsernamesSlice := strings.Split(adminsUsernames, ",")
	return adminsUsernamesSlice
}

func getQuizChatID() int64 {
	quizChatID := os.Getenv("TARGET_CHAT")
	if quizChatID == "" {
		log.Printf("TARGET_CHAT environment variable is empty")
		return 0
	}
	quizChatIDInt, err := strconv.ParseInt(strings.TrimSpace(quizChatID), 10, 64)
	if err != nil {
		log.Printf("Ошибка парсинга TARGET_CHAT: %v", err)
		return 0
	}
	return quizChatIDInt
}

func getMainAdminID() int64 {
	mainAdminID := os.Getenv("MAIN_ADMIN_ID")
	if mainAdminID == "" {
		log.Printf("MAIN_ADMIN_ID environment variable is empty")
		return 0
	}
	mainAdminIDInt, err := strconv.ParseInt(strings.TrimSpace(mainAdminID), 10, 64)
	if err != nil {
		log.Printf("Ошибка парсинга MAIN_ADMIN_ID: %v", err)
		return 0
	}
	return mainAdminIDInt
}

// func getKatyaID() int64 {
// 	katyaID := os.Getenv("KATYA_ID")
// 	if katyaID == "" {
// 		log.Printf("KATYA_ID environment variable is empty")
// 		return 0
// 	}
// 	katyaIDInt, err := strconv.ParseInt(strings.TrimSpace(katyaID), 10, 64)
// 	if err != nil {
// 		log.Printf("Ошибка парсинга KATYA_ID: %v", err)
// 		return 0
// 	}
// 	return katyaIDInt
// }

func getHoroscopChannelLink() string {
	horoscopChannelLink := os.Getenv("HOROSCOP_CHANNEL_LINK")
	if horoscopChannelLink == "" {
		log.Printf("HOROSCOP_CHANNEL_LINK environment variable is empty")
		return ""
	}
	return horoscopChannelLink
}
