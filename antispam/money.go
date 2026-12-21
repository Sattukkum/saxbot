package antispam

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const number = `(?:[0-9]{1,3}(?:[ .][0-9]{3})+|[0-9]+)`
const magnitude = `(?:[кk]|тысяч\pL*|тыс\.?)`
const currency = `(?:рубл\pL*|руб\.?|[рp]\.?|₽|доллар\pL*|\$|usd|зелен\pL*|€|евро|eur)`

var (
	amountPattern   = regexp.MustCompile(`([$€₽])?\s*(` + number + `)\s*(` + magnitude + `)?(?:\s*-\s*(` + number + `)\s*(` + magnitude + `)?)?\s*(` + currency + `)?`)
	numericNoise    = regexp.MustCompile(`(?:\+?[78][ (][0-9]{3}[ )-]+[0-9]{3}(?:[ -][0-9]{2}){2}|\+[0-9]{10,}|[0-9]{10,})|[0-9]{1,4}(?:[:/][0-9]{1,4})+|(?:^|[^0-9])[0-9]{1,2}\.[0-9]{1,2}(?:\.[0-9]{2,4})?(?:$|[^0-9])`)
	groupedNumber   = regexp.MustCompile(`[0-9]{1,3}(?:[ .][0-9]{3})+`)
	moneyBeforeEnd  = regexp.MustCompile(`(?:^| )(?:оплат\pL*|заплач\pL*|плач\pL*|платим|дадим|дам|скин\pL*|скидыва\pL*|получ\pL*|ставк\pL*|оклад\pL*|вознагражд\pL*|обещаю|гарантирую|за помощь|(?:за|в) (?:(?:\pL+ )?час\pL*|смену|день|вечер)|пару часов|зарплат\pL*|доход\pL*)(?: (?:от|до|по|сразу|составит|будет|я|вам)){0,3}$`)
	explicitPayEnd  = regexp.MustCompile(`(?:^| )(?:оплата|оплачу|заплач\pL*|плачу|платим|оклад|вознаграждение|зарплата|доход)(?: (?:от|до|по|сразу|составит|будет|вам)){0,3}$`)
	moneyAfterStart = regexp.MustCompile(`^(?:за (?:час\pL*|минут\pL*|смен\pL*|день|недел\pL*|месяц\pL*|вечер|выезд|рейс|пару часов)|сразу|на руки|по факту|каждому|заработка|дохода|прибыли|в (?:час|день|недел\pL*|месяц\pL*))(?: |$)`)
	nonMoneyAfter   = regexp.MustCompile(`^(?:лет|год\pL*|людей|человек\pL*|час\pL*|минут\pL*|секунд\pL*|метр\pL*|километр\pL*|штук\pL*|подписчик\pL*|заявок|заказов|единиц|грамм\pL*|мест\pL*|кг)(?: |$)`)
	payPeriod       = phrase(`(?:за|в) (?:недел\pL*|месяц\pL*|год)|в месяц|месячн\pL*|ежемесячно`)
)

type amount struct {
	rubles   int
	near     string
	explicit bool
}

func amounts(text string, offer bool) []amount {
	// Keep byte positions while excluding phones, dates and clock times.
	masked := numericNoise.ReplaceAllStringFunc(text, func(s string) string { return strings.Repeat(" ", len(s)) })
	var found []amount
	for _, ix := range amountPattern.FindAllStringSubmatchIndex(masked, -1) {
		part := func(group int) string {
			i := 2 * group
			if ix[i] < 0 {
				return ""
			}
			return masked[ix[i]:ix[i+1]]
		}
		start, end := ix[0], ix[1]
		for start < end && masked[start] == ' ' {
			start++
		}
		for end > start && masked[end-1] == ' ' {
			end--
		}
		prev, _ := utf8.DecodeLastRuneInString(masked[:start])
		next, _ := utf8.DecodeRuneInString(masked[end:])
		if unicode.IsLetter(prev) || unicode.IsNumber(prev) || unicode.IsLetter(next) || unicode.IsNumber(next) {
			continue
		}
		before := words(masked[:start])
		after := words(masked[end:])
		if nonMoneyAfter.MatchString(after) {
			continue
		}
		mag, rightMag := part(3), part(5)
		if mag == "" {
			mag = rightMag
		}
		value, err := strconv.Atoi(strings.NewReplacer(" ", "", ".", "").Replace(part(2)))
		if err != nil || value == 0 || value > 100_000_000 {
			continue
		}
		if mag != "" {
			value *= 1000
		}
		unit := part(1) + part(6)
		nearPay := moneyBeforeEnd.MatchString(before) || moneyAfterStart.MatchString(after)
		explicit := unit != "" || explicitPayEnd.MatchString(before) || (mag != "" && nearPay)
		switch {
		case !explicit && mag == "" && (!offer || !nearPay || value < 1000):
			continue
		case !explicit && mag != "" && !offer:
			continue
		}
		// Use the lower endpoint of a range, and avoid converting foreign
		// currencies using an assumed exchange rate.
		rubles := value
		if strings.ContainsAny(unit, "$€") || strings.HasPrefix(unit, "доллар") ||
			strings.HasPrefix(unit, "зелен") || unit == "usd" || unit == "eur" || unit == "евро" {
			rubles = 0
		}
		near := strings.Join(append(lastWords(before, 6), firstWords(after, 7)...), " ")
		found = append(found, amount{rubles: rubles, near: near, explicit: explicit})
	}
	return found
}

func lastWords(text string, count int) []string {
	parts := strings.Fields(text)
	return parts[max(0, len(parts)-count):]
}

func firstWords(text string, count int) []string {
	parts := strings.Fields(text)
	return parts[:min(len(parts), count)]
}

func highCompensation(text string, sums []amount) bool {
	for _, sum := range sums {
		if payPeriod.MatchString(sum.near) {
			continue
		}
		switch {
		case sum.rubles >= 3000 && hour.MatchString(sum.near):
			return true
		case sum.rubles >= 4000 && severalHours.MatchString(sum.near):
			return true
		case sum.rubles >= 6000 && shift.MatchString(sum.near) &&
			(easy.MatchString(text) || simpleTask.MatchString(text)):
			return true
		}
	}
	return false
}
