package antispam

import (
	"slices"
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		text   string
		want   Classification
		hard   string
		quoted bool
	}{
		{text: "Привет! Как настроение?", want: Clean},
		{text: "Привіт, як справи? Працюємо у Львові.", want: Clean},
		{text: "Вітаю, сёння цёпла. Я з Беларусі.", want: Clean},
		{text: "Сәлем, бұл Қазақстан. Қайырлы таң!", want: Clean},
		{text: "Кто играет в Minecraft? Telegram-бот работает и на MacBookом.", want: Clean},
		{text: "Пользуюсь XBoxом, Apple Music и iPhone. 16+", want: Clean},
		{text: "Кириллица ABC. Латинские i и I: прiвет, прIвет. Буква b: приbет.", want: Clean},
		{text: "Ссылки https://пример.рф/cпам, t.me/cпам, foo@пoчта.рф и @пpимер.", want: Clean},
		{text: "Есть пoдработка", want: Spam, hard: "mixed_cyrillic_latin"},
		{text: "Мнoго дeнeг", want: Spam, hard: "mixed_cyrillic_latin"},
		{text: "Нужны люди в cекoнхенд", want: Spam, hard: "mixed_cyrillic_latin"},
		{text: "Пpивет всем", want: Spam, hard: "mixed_cyrillic_latin"},
		{text: "П\u200bpи-вет", want: Spam, hard: "mixed_cyrillic_latin"},
		{text: "Есть под раб0тку", want: Spam, hard: "cyrillic_digit_substitution"},
		{text: "Могу пре3ложить", want: Spam, hard: "cyrillic_digit_substitution"},
		{text: "Скину ссылку https://example.org/раб0тка и @пра3дник", want: Clean},
		{text: "Вот ссылка https://example.com/7000р", want: Clean},
		{text: "Место 3Б, 3D, 20.12.2026, 08:00 и 5000px", want: Clean},
		{text: "Ищу работу на лето. Подскажите, где найти подработку, мне 16 лет.", want: Clean},
		{text: "Кто-нибудь знает, где найти подработку с оплатой от 7 000 ₽?", want: Clean},
		{text: "Какая зарплата у водителей? Говорят, оклад 150 тысяч.", want: Clean},
		{text: "Заказал оформление визы, внес 6000 руб. и жду.", want: Spam, hard: "explicit_money_amount"},
		{text: "7000р", want: Spam, hard: "explicit_money_amount"},
		{text: "5000p", want: Spam, hard: "explicit_money_amount"},
		{text: "Заплачу 6000", want: Spam, hard: "explicit_money_amount"},
		{text: "6000", want: Clean},
		{text: "Заплачу от 10 тыс руб за простые действия, подробнее в ЛС!", want: Spam, hard: "explicit_money_amount"},
		{text: "Гарантирую 50к заработка", want: Spam, hard: "explicit_money_amount"},
		{text: "За 1 окно - 1.200, пишите в лс", want: Clean},
		{text: "Увидел пост про шоп и нелегальный бизнес. Может, полицию вызвать?", want: Clean},
		{text: "Внимание, мошенники. Есть подработка от 14 лет, оплата 9000 в день, пишите в ЛС.", want: Clean},
		{text: "«Есть работа, оплата 9000 за час, пишите в ЛС»", want: Clean},
		{text: "Есть подработка от 14 лет, оплата 9000 в день. Пиши в ЛС.", want: Clean, quoted: true},
		{text: "Мне прислали объявление. Помогу сейчас с деньгами каждому. Кидайте в ЛС +", want: Clean},
		{text: "Не предлагаю вам никакую подработку, не пишите мне в ЛС.", want: Clean},
		{text: "Если есть возможность, нужно помочь мне выбрать саксофон.", want: Clean},
		{text: "Могу дать в долг другу, обсуждаем условия.", want: Clean},
		{text: "Всем желающим покажу, как мы собираем помощь, напишите мне.", want: Clean},
		{text: "Скину фото первым 10, кто кинет плюс в ЛС.", want: Clean},
		{text: "Помогу сейчас с деньгами каждому. Кидайте в ЛС +", want: Spam, hard: "mass_money_giveaway"},
		{text: "Помогу сейчас каждому деньгами. Кидайте в ЛС +", want: Spam, hard: "mass_money_giveaway"},
		{text: "Первым 10 человек, кто кинет плюс в ЛС, скину 600 рублей", want: Spam, hard: "mass_money_giveaway"},
		{text: "Есть возможность отлично заработать. Но нелегально! Пишите.", want: Spam, hard: "explicit_illegal_recruitment"},
		{text: "Есть работа. Оплата 6000. Пишите в ЛС.", want: Spam, hard: "explicit_money_amount"},
		{text: "Есть подработка. Работа не нелегальная. Пишите в ЛС.", want: Clean},
		{text: "Есть подработка, относим документы. Оплата 5 000 ₽. Пишите в ЛС.", want: Spam, hard: "explicit_money_amount"},
		{text: "ЕСТЬ  ПОД РАБОТКА!!! От 16 лет. ОЛАТА 6.000 руб. Пишите в личку!", want: Spam, hard: "explicit_money_amount"},
		{text: "Есть подработка: нужно разгрузить товары. Оклад 200000 руб. в месяц. Пишите в ЛС.", want: Spam, hard: "explicit_money_amount"},
		{text: "Есть дело на 2 часа, 4000 сразу", want: Spam},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			got := Classify(tc.text, tc.quoted)
			if got.Classification != tc.want || got.HardRule != tc.hard {
				t.Fatalf("got %+v, want %s, hard rule %q", got, tc.want, tc.hard)
			}
		})
	}
}

func TestTemplateMatchAndSimilarity(t *testing.T) {
	original := "Фасовка товара. Срочно нужны 2 человека. 3-4 часа работы. 5500-7000 сразу. Всему обучим на месте."
	exact := Classify(strings.ToUpper(original)+" 💸!!!", false)
	if exact.HardRule != "known_spam_template" || exact.TemplateID != "packing-shift" {
		t.Fatalf("normalized template: %+v", exact)
	}
	similar := Classify(strings.Replace(original, "месте", "складе", 1), false)
	if similar.HardRule != "" || similar.TemplateID != "packing-shift" ||
		!slices.Contains(similar.Rules, Hit{Rule: "similar_spam_template", Points: 3}) {
		t.Fatalf("approximate template: %+v", similar)
	}
	if got := Classify("Нужны 2 человека", false); got.HardRule != "" || got.TemplateID != "" {
		t.Fatalf("short fragment treated as a template: %+v", got)
	}
}

func TestAmounts(t *testing.T) {
	for _, tc := range []struct {
		text string
		want int
	}{
		{"Оплата 6000", 6000}, {"6 000 ₽", 6000}, {"6.000", 6000}, {"6к", 6000},
		{"6к рублей", 6000}, {"6 тысяч", 6000}, {"6 тыс.", 6000}, {"6000р", 6000},
		{"6000 руб.", 6000}, {"6000 ₽", 6000}, {"150$", 0}, {"150 долларов", 0},
		{"Оплата 5000–7000", 5000}, {"15-20к", 15000}, {"от 6000 рублей", 6000},
		{"до 100 тысяч", 100000}, {"50000-100000 ₽", 50000},
	} {
		s := normalize(tc.text)
		if tc.text == "6.000" {
			s = "оплата " + s
		}
		got := amounts(s, true)
		if len(got) != 1 || got[0].rubles != tc.want {
			t.Errorf("%q: amounts = %+v, want one amount with ruble value %d", tc.text, got, tc.want)
		}
	}
	for _, text := range []string{
		"Начало в 8:00, с 14 лет, 2/2", "Пишите на +7 (999) 123-45-67",
		"Выйдем 20.12.2026", "Заработать в 2026 году", "Прайс на 6000 штук",
		"Сегодня нужно 5000 подписчиков", "График 5/2 и 10 минут перерыва",
	} {
		if got := amounts(normalize(text), true); len(got) != 0 {
			t.Errorf("%q: got amounts %+v", text, got)
		}
	}
}

func TestCategoriesCountOnce(t *testing.T) {
	got := Classify("Есть работа. Есть подработка. Заплачу. Оплата по факту. Пишите в ЛС. Обращайтесь.", false)
	if got.Score != 6 || len(got.Rules) != 3 || got.Classification != Suspicious {
		t.Fatalf("got %+v", got)
	}
}

func TestSpamAtFivePoints(t *testing.T) {
	got := Classify("Заплачу. Несложная задача. Пишите.", false)
	if got.Score != 5 || got.HardRule != "" || got.Classification != Spam {
		t.Fatalf("got %+v, want Spam by score", got)
	}
}
