package antispam

import (
	_ "embed"
	"strings"
)

// Each line contains a stable identifier and a reviewed advertisement.
//
//go:embed templates.tsv
var templateData string

type template struct {
	id       string
	tokens   int
	trigrams map[string]struct{}
}

var exactTemplates, templates = loadTemplates()

func loadTemplates() (map[string]string, []template) {
	exact := make(map[string]string)
	var list []template
	for _, line := range strings.Split(strings.TrimSpace(templateData), "\n") {
		id, text, _ := strings.Cut(line, "\t")
		key := templateKey(normalize(text))
		tokens := strings.Fields(key)
		if len(tokens) < 12 {
			continue
		}
		exact[key] = id
		list = append(list, template{id: id, tokens: len(tokens), trigrams: trigrams(tokens)})
	}
	return exact, list
}

func trigrams(tokens []string) map[string]struct{} {
	set := make(map[string]struct{}, max(0, len(tokens)-2))
	for i := 0; i+2 < len(tokens); i++ {
		set[strings.Join(tokens[i:i+3], " ")] = struct{}{}
	}
	return set
}

func similarTemplate(key string) string {
	tokens := strings.Fields(key)
	if len(tokens) < 12 {
		return ""
	}
	grams := trigrams(tokens)
	id, best := "", 0.0
	for _, tpl := range templates {
		if min(tpl.tokens, len(tokens))*100 < max(tpl.tokens, len(tokens))*80 {
			continue
		}
		shared := 0
		for gram := range tpl.trigrams {
			if _, ok := grams[gram]; ok {
				shared++
			}
		}
		score := float64(2*shared) / float64(len(grams)+len(tpl.trigrams))
		if shared >= 9 && score >= 0.76 && score > best {
			id, best = tpl.id, score
		}
	}
	return id
}
