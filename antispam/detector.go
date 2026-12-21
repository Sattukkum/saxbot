// Package antispam classifies text without calling Telegram or a datastore.
package antispam

import "strings"

type Classification string

const (
	Clean      Classification = "Clean"
	Suspicious Classification = "Suspicious"
	Spam       Classification = "Spam"
)

type Hit struct {
	Rule   string `json:"rule"`
	Points int    `json:"points"`
}

type Result struct {
	Classification Classification `json:"classification"`
	Score          int            `json:"score"`
	Rules          []Hit          `json:"rules"`
	HardRule       string         `json:"hard_rule,omitempty"`
	TemplateID     string         `json:"template_id,omitempty"`
}

// Classify accepts the original message or caption. quoted is set for
// Telegram forwards and messages made entirely of a Telegram quote entity.
func Classify(original string, quoted bool) Result {
	result := Result{Classification: Clean, Rules: []Hit{}}
	hard := func(rule string) Result {
		result.Classification, result.HardRule = Spam, rule
		result.Rules = append(result.Rules, Hit{Rule: rule})
		return result
	}
	if mixedScript(original) {
		return hard("mixed_cyrillic_latin")
	}

	normalized := normalize(original)
	if hasDigitSubstitution(normalized) {
		return hard("cyrillic_digit_substitution")
	}
	plain := words(normalized)
	if plain == "" || quoted || quoteOnly.MatchString(normalized) ||
		discussion.MatchString(plain) || inquiry.MatchString(plain) {
		return result
	}

	key := templateKey(normalized)
	if id, ok := exactTemplates[key]; ok {
		result.TemplateID = id
		return hard("known_spam_template")
	}

	work := workOffer.MatchString(plain)
	help := helpRequest.MatchString(plain)
	seeksWork := seeking.MatchString(plain)
	hasContact := contact.MatchString(plain) || plusContact.MatchString(normalized) ||
		(contactLink.MatchString(normalized) && contactContext.MatchString(plain))
	hasFinance := finance.MatchString(plain)
	massAudience := mass.MatchString(plain)
	sums := amounts(linkPattern.ReplaceAllString(normalized, " "), work || help || hasFinance || massAudience)
	hasOffer := !seeksWork && (work || (help && (pay.MatchString(plain) || len(sums) > 0)))
	transfer := payout.MatchString(plain) || (massAudience && len(sums) > 0 &&
		massTransfer.MatchString(plain))
	if (hasFinance || transfer) && massAudience && hasContact {
		return hard("mass_money_giveaway")
	}

	// A vague offer of "a topic" alone doesn't establish recruitment.
	illegal := illegalExplicit.MatchString(plain)
	hasReward := !hasFinance && (directPay.MatchString(plain) || (hasOffer && (pay.MatchString(plain) || len(sums) > 0)))
	if hasOffer && illegal && (hasContact || hasReward) {
		return hard("explicit_illegal_recruitment")
	}
	for _, sum := range sums {
		if sum.explicit && !seeksWork {
			return hard("explicit_money_amount")
		}
	}

	add := func(condition bool, rule string, points int) {
		if condition {
			result.Rules = append(result.Rules, Hit{Rule: rule, Points: points})
			result.Score += points
		}
	}
	add(hasOffer, "work_offer", 3)
	add(hasReward, "payment", 2)
	add(hasContact, "contact", 1)
	add(hasOffer && hasReward && highCompensation(plain, sums), "high_pay_short_or_easy_work", 2)
	add(hasOffer && (minors.MatchString(plain) || agePlus.MatchString(normalized)), "recruiting_minors", 2)
	add((hasOffer || hasFinance || transfer) && universal.MatchString(plain), "universal_offer", 2)
	add(hasFinance || (transfer && massAudience), "money_offer", 3)
	add(hasOffer && (illegal || illegalHints.MatchString(plain)), "illegal_work_indicators", 4)
	// Vague wording is separate from the concrete duration or task used by
	// the high-pay rule. The simple-work pattern does not include vague tasks.
	add(hasReward && vague.MatchString(plain) && !concrete.MatchString(plain), "vague_paid_task", 2)
	distinctive := false
	for _, hit := range result.Rules {
		switch hit.Rule {
		case "work_offer", "payment", "contact":
		default:
			distinctive = true
		}
	}
	if id := similarTemplate(key); id != "" {
		result.TemplateID = id
		add(true, "similar_spam_template", 3)
	}
	if result.Score >= 3 {
		result.Classification = Suspicious
	}
	if result.Score >= 5 && distinctive && len(result.Rules) >= 3 {
		result.Classification = Spam
	}
	return result
}

func templateKey(normalized string) string {
	// Preserve meaningful symbols and join digit groups independently of formatting.
	normalized = groupedNumber.ReplaceAllStringFunc(normalized, func(s string) string {
		return strings.NewReplacer(" ", "", ".", "").Replace(s)
	})
	return words(strings.NewReplacer("+", " плюс ", "₽", " рублей ", "$", " долларов ", "€", " евро ").Replace(normalized))
}
