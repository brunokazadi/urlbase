package analytics

import "strings"

// BotDetector decides whether a request is a known automated crawler, so its
// clicks are excluded from counts (FR-036). The interface is owned here; the
// maintained list is data so it can be updated without touching the redirect
// path (R10).
type BotDetector interface {
	IsBot(userAgent string) bool
}

// defaultBotPatterns is the maintained list of known crawler signatures (R10).
// Updates are data-only; the redirect path never changes when the list grows.
var defaultBotPatterns = []string{
	"googlebot", "bingbot", "bingpreview", "duckduckbot", "duckduckgo",
	"applebot", "yandexbot", "baiduspider", "sogou", "exabot",
	"ahrefsbot", "semrushbot", "mj12bot", "dotbot", "bytespider",
	"facebookexternalhit", "xenu link", "slackbot", "discordbot",
	"telegrambot", "whatsapp", "linkedinbot", "twitterbot",
	"curl/", "wget/", "headlesschrome", "phantomjs", "selenium",
	"python-requests", "go-http-client", "java/", "okhttp",
	"google-safety", "google-structured", "googlebot-image",
	"ia_archiver", "archive.org_bot",
}

// DefaultBotDetector matches case-insensitively against the maintained list.
type DefaultBotDetector struct {
	patterns []string
}

// NewBotDetector returns a detector backed by the maintained signature list.
func NewBotDetector() *DefaultBotDetector {
	return &DefaultBotDetector{patterns: defaultBotPatterns}
}

func (d *DefaultBotDetector) IsBot(userAgent string) bool {
	if userAgent == "" {
		return false
	}
	ua := strings.ToLower(userAgent)
	for _, p := range d.patterns {
		if strings.Contains(ua, p) {
			return true
		}
	}
	return false
}
