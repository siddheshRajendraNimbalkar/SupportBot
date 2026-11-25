package chat

import (
	"strings"
	"unicode"
)

func NormalizeText(input string) string {
	input = strings.ToLower(strings.TrimSpace(input))
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
			return r
		}
		return ' '
	}, input)
}

func ClassifyIntent(input string) Intent {
	normalized := strings.Join(strings.Fields(NormalizeText(input)), " ")

	greetings := map[string]bool{
		"hi":             true,
		"hello":          true,
		"hey":            true,
		"good morning":   true,
		"good afternoon": true,
		"good evening":   true,
	}
	if greetings[normalized] {
		return IntentGreeting
	}

	smalltalk := map[string]bool{
		"thanks":    true,
		"thank you": true,
		"goodbye":   true,
		"bye":       true,
		"see you":   true,
	}
	if smalltalk[normalized] {
		return IntentSmalltalk
	}
	return IntentQuestion
}
