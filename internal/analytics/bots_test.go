package analytics

import "testing"

func TestDefaultBotDetector(t *testing.T) {
	d := NewBotDetector()
	tests := []struct {
		name string
		ua   string
		want bool
	}{
		{"googlebot", "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", true},
		{"bingbot", "Mozilla/5.0 (compatible; bingbot/2.0; +http://www.bing.com/bingbot.htm)", true},
		{"curl", "curl/8.5.0", true},
		{"python-requests", "python-requests/2.31.0", true},
		{"headless chrome", "Mozilla/5.0 (HeadlessChrome/120.0.0.0)", true},
		{"discord link expander", "Mozilla/5.0 (compatible; Discordbot/2.0; +https://discordapp.com)", true},
		{"ordinary browser", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36", false},
		{"empty UA", "", false},
		{"mobile safari", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := d.IsBot(tt.ua); got != tt.want {
				t.Errorf("IsBot(%q) = %v, want %v", tt.ua, got, tt.want)
			}
		})
	}
}

func TestBotDetectorListIsUpdatable(t *testing.T) {
	// Adding a signature is a data change; the interface and redirect path
	// are untouched (R10).
	d := &DefaultBotDetector{patterns: append(defaultBotPatterns, "mytestcrawler")}
	if !d.IsBot("MyTestCrawler/1.0") {
		t.Fatal("custom signature not detected — list must be append-only updatable")
	}
}
