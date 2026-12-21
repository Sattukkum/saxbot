package antispam

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var (
	productWithCyrillicEnding = regexp.MustCompile(`(?i)^(?:macbook|xbox|mac)[\p{Cyrillic}\pM]+$`)
	wordPattern               = regexp.MustCompile(`[\pL\pM\pN]+`)
	digitSubstitution         = regexp.MustCompile(`\p{Cyrillic}\pM*[03]+\p{Cyrillic}`)
	linkPattern               = regexp.MustCompile(`(?i)(?:[a-z][a-z0-9+.-]*://|tg:|www\.)[^\s<>"«»]+|[\pL\pN._%+-]+@[\pL\pN.-]+\.[\pL]{2,}|@[\pL\pN_]+|(?:[\pL\pN](?:[\pL\pN-]*[\pL\pN])?\.)+(?:[a-z]{2,24}|рф|рус|укр|бел|қаз|xn--[a-z0-9-]+)(?::[0-9]+)?(?:[/#?][^\s<>"«»]*)?(?:$|[^\pL\pN])`)
	spellings                 = []struct {
		pattern *regexp.Regexp
		word    string
	}{
		{regexp.MustCompile(`(?:под\s*[- ]\s*работ|плдработ|подрабто)(ка|ку|ки|ке|кой|ок|ками|ках)`), `подработ${1}`},
		{regexp.MustCompile(`(^|[^\pL])олат(а|ой|у|ы)([^\pL]|$)`), `${1}оплат${2}${3}`},
		{regexp.MustCompile(`(^|[^\pL])нап(?:шиите|иишите|ишыте)([^\pL]|$)`), `${1}напишите${2}`},
		{regexp.MustCompile(`(^|[^\pL])нуженн([^\pL]|$)`), `${1}нужен${2}`},
		{regexp.MustCompile(`(^|[^\pL])не\s+чего\s+сложного([^\pL]|$)`), `${1}ничего сложного${2}`},
	}
)

func visible(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.Is(unicode.Cf, r), unicode.IsControl(r),
			r == '\u034f', r >= '\ufe00' && r <= '\ufe0f', r >= '\U000e0100' && r <= '\U000e01ef':
			return -1
		}
		return r
	}, text)
}

func normalize(text string) string {
	text = strings.ToLower(visible(norm.NFKC.String(text)))
	text = strings.NewReplacer("ё", "е", "–", "-", "—", "-", "−", "-").Replace(text)
	for _, rule := range spellings {
		text = rule.pattern.ReplaceAllString(text, rule.word)
	}
	return strings.Join(strings.Fields(text), " ")
}

func words(text string) string {
	return strings.Join(wordPattern.FindAllString(text, -1), " ")
}

func hasDigitSubstitution(normalized string) bool {
	return digitSubstitution.MatchString(linkPattern.ReplaceAllString(normalized, " "))
}

func mixedScript(text string) bool {
	const lookalikes = "AaBCcEeHKkMOoPpTXxYy"
	text = linkPattern.ReplaceAllString(visible(norm.NFC.String(text)), " ")
	for _, word := range wordPattern.FindAllString(text, -1) {
		if productWithCyrillicEnding.MatchString(word) {
			continue
		}
		hasCyrillic, hasSubstitute, foreignRun := false, false, false
		runLength, runHasOther := 0, false
		for _, r := range word {
			if unicode.Is(unicode.Latin, r) {
				runLength++
				if strings.ContainsRune(lookalikes, r) {
					hasSubstitute = true
				} else {
					runHasOther = true
				}
				foreignRun = foreignRun || (runLength >= 2 && runHasOther)
			} else if !unicode.IsMark(r) {
				runLength, runHasOther = 0, false
				hasCyrillic = hasCyrillic || unicode.Is(unicode.Cyrillic, r)
			}
		}
		if hasCyrillic && hasSubstitute && !foreignRun {
			return true
		}
	}
	return false
}
