// Package safebrowsing adapts Google Safe Browsing Lookup API v4 to the
// safety.Screener interface. The domain package owns the interface; this
// adapter owns the third-party HTTP call (Constitution IV).
package safebrowsing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"urlbase/internal/safety"
)

// Client is a safety.Screener backed by the Safe Browsing Lookup API v4.
type Client struct {
	apiKey  string
	http    *http.Client
	baseURL string
}

// New returns a Safe Browsing screener for the given API key.
func New(apiKey string) (safety.Screener, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("safebrowsing: empty API key")
	}
	return &Client{
		apiKey:  apiKey,
		http:    &http.Client{Timeout: 3 * time.Second},
		baseURL: "https://safebrowsing.googleapis.com/v4/threatMatches:find",
	}, nil
}

type sbRequest struct {
	Client struct {
		ClientID  string `json:"clientId"`
		ClientVer string `json:"clientVersion"`
	} `json:"client"`
	ThreatInfo struct {
		ThreatTypes      []string `json:"threatTypes"`
		PlatformTypes    []string `json:"platformTypes"`
		ThreatEntryTypes []string `json:"threatEntryTypes"`
		ThreatEntries    []struct {
			URL string `json:"url"`
		} `json:"threatEntries"`
	} `json:"threatInfo"`
}

type sbResponse struct {
	Matches []struct {
		ThreatType string `json:"threatType"`
	} `json:"matches"`
}

// Check screens a destination URL. A timeout or transport error is reported
// as "unavailable" (no error returned) so safety.Decide can apply its
// fail-open/fail-closed policy (FR-027).
func (c *Client) Check(ctx context.Context, destination string) (safety.ScreeningResult, error) {
	var req sbRequest
	req.Client.ClientID = "urlbase"
	req.Client.ClientVer = "1.0"
	req.ThreatInfo.ThreatTypes = []string{"MALWARE", "SOCIAL_ENGINEERING", "UNWANTED_SOFTWARE", "POTENTIALLY_HARMFUL_APPLICATION"}
	req.ThreatInfo.PlatformTypes = []string{"ANY_PLATFORM"}
	req.ThreatInfo.ThreatEntryTypes = []string{"URL"}
	req.ThreatInfo.ThreatEntries = []struct {
		URL string `json:"url"`
	}{{URL: destination}}

	body, err := json.Marshal(req)
	if err != nil {
		return safety.ScreeningResult{Verdict: safety.VerdictUnavailable, Reason: "encode failed"}, nil
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.baseURL+"?key="+c.apiKey, bytes.NewReader(body))
	if err != nil {
		return safety.ScreeningResult{Verdict: safety.VerdictUnavailable, Reason: "build request failed"}, nil
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return safety.ScreeningResult{Verdict: safety.VerdictUnavailable, Reason: "transport: " + c.sanitize(err.Error())}, nil
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return safety.ScreeningResult{Verdict: safety.VerdictUnavailable, Reason: fmt.Sprintf("status %d", resp.StatusCode)}, nil
	}
	var sbResp sbResponse
	if err := json.NewDecoder(resp.Body).Decode(&sbResp); err != nil {
		return safety.ScreeningResult{Verdict: safety.VerdictUnavailable, Reason: "decode failed"}, nil
	}
	if len(sbResp.Matches) > 0 {
		types := make([]string, 0, len(sbResp.Matches))
		for _, m := range sbResp.Matches {
			types = append(types, m.ThreatType)
		}
		return safety.ScreeningResult{Verdict: safety.VerdictFlagged, Reason: strings.Join(types, ",")}, nil
	}
	return safety.ScreeningResult{Verdict: safety.VerdictPassed}, nil
}

// sanitize strips the API key if it ever appears in an error string.
func (c *Client) sanitize(s string) string {
	// Errors from http.Client don't normally echo the URL with the key, but
	// defend in depth.
	return strings.ReplaceAll(s, c.apiKey, "[redacted]")
}
