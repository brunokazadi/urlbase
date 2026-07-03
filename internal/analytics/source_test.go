package analytics

import "testing"

func TestClassifySource(t *testing.T) {
	tests := []struct {
		name    string
		referer string
		want    string
	}{
		{"empty referer is direct", "", SourceDirect},
		{"garbage referer is direct", "not-a-url", SourceDirect},
		{"scheme-only is direct", "https://", SourceDirect},
		{"bare domain", "https://example.com/path", "example.com"},
		{"subdomain collapses to registrable", "https://news.example.com/article/1", "example.com"},
		{"deep subdomain collapses", "https://a.b.c.example.com/x", "example.com"},
		{"co.uk-style handled pragmatically", "https://site.co.uk/page", "co.uk"},
		{"query and fragment ignored", "https://t.co/share?utm_source=x#frag", "t.co"},
		{"http scheme accepted", "http://ref.example.org/", "example.org"},
		{"unknown groups as direct", "", SourceDirect},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ClassifySource(tt.referer); got != tt.want {
				t.Errorf("ClassifySource(%q) = %q, want %q", tt.referer, got, tt.want)
			}
		})
	}
}
