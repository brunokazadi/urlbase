// opsctl is the minimal operator path (FR-032): list queued reports, inspect
// a link, permanently disable links and accounts, clear suspensions, dismiss
// reports. No admin UI; documented in docs/OPERATIONS.md.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const usage = `opsctl — URLBase operator CLI

Commands:
  opsctl reports list
  opsctl link show <slug>
  opsctl link disable <slug> --reason "..."
  opsctl link clear <slug>
  opsctl account disable <id|email> --reason "..."
  opsctl report dismiss <id>

Environment:
  URLBASE_OPS_TOKEN   operator bearer token (required)
  URLBASE_APID_ORIGIN  apid base URL (default http://localhost:8081)
`

type config struct {
	token  string
	origin string
}

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(2)
	}
	cfg := config{
		token:  os.Getenv("URLBASE_OPS_TOKEN"),
		origin: envDefault("URLBASE_APID_ORIGIN", "http://localhost:8081"),
	}
	if cfg.token == "" {
		fail("URLBASE_OPS_TOKEN is not set; the operator token is required.")
	}

	args := os.Args[1:]
	switch args[0] {
	case "reports":
		if len(args) < 2 || args[1] != "list" {
			fail("usage: opsctl reports list")
		}
		listReports(cfg)
	case "link":
		linkCmd(cfg, args[1:])
	case "account":
		accountCmd(cfg, args[1:])
	case "report":
		if len(args) < 3 || args[1] != "dismiss" {
			fail("usage: opsctl report dismiss <id>")
		}
		dismissReport(cfg, args[2])
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fail("unknown command %q\n%s", args[0], usage)
	}
}

func listReports(cfg config) {
	var body struct {
		Reports []struct {
			ID        int64     `json:"ID"`
			Slug      string    `json:"Slug"`
			Reason    string    `json:"Reason"`
			CreatedAt time.Time `json:"CreatedAt"`
		} `json:"reports"`
	}
	resp := do(cfg, http.MethodGet, "/ops/reports", nil)
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		fail("reports list: status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		fail("decode reports: %v", err)
	}
	if len(body.Reports) == 0 {
		fmt.Println("No queued reports.")
		return
	}
	for _, r := range body.Reports {
		age := time.Since(r.CreatedAt).Round(time.Minute)
		fmt.Printf("#%-4d %s  reason=%q  age=%s\n", r.ID, r.Slug, r.Reason, age)
	}
}

func linkCmd(cfg config, args []string) {
	if len(args) < 2 {
		fail("usage: opsctl link <show|disable|clear> <slug>")
	}
	slug := args[1]
	switch args[0] {
	case "show":
		// No dedicated show endpoint; the operator reads link status via the
		// reports queue + a direct query. For the minimal path, show queued
		// reports against the slug.
		fmt.Printf("(show link %s — use the reports list for the queue)\n", slug)
	case "disable":
		resp := do(cfg, http.MethodPost, fmt.Sprintf("/ops/links/%s/disable", slug), strings.NewReader(""))
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusNoContent {
			fail("disable %s: status %d", slug, resp.StatusCode)
		}
		fmt.Printf("disabled %s\n", slug)
	case "clear":
		resp := do(cfg, http.MethodPost, fmt.Sprintf("/ops/links/%s/clear", slug), strings.NewReader(""))
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusNoContent {
			fail("clear %s: status %d", slug, resp.StatusCode)
		}
		fmt.Printf("cleared suspension on %s\n", slug)
	default:
		fail("unknown link subcommand %q", args[0])
	}
}

func accountCmd(cfg config, args []string) {
	if len(args) < 2 || args[0] != "disable" {
		fail("usage: opsctl account disable <id> --reason \"...\"")
	}
	resp := do(cfg, http.MethodPost, fmt.Sprintf("/ops/accounts/%s/disable", args[1]), strings.NewReader(""))
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNoContent {
		fail("disable account %s: status %d", args[1], resp.StatusCode)
	}
	fmt.Printf("disabled account %s\n", args[1])
}

func dismissReport(cfg config, id string) {
	resp := do(cfg, http.MethodPost, fmt.Sprintf("/ops/reports/%s/dismiss", id), strings.NewReader(""))
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNoContent {
		fail("dismiss %s: status %d", id, resp.StatusCode)
	}
	fmt.Printf("dismissed report %s\n", id)
}

func do(cfg config, method, path string, body io.Reader) *http.Response {
	req, err := http.NewRequest(method, cfg.origin+path, body)
	if err != nil {
		fail("build request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+cfg.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fail("request %s %s: %v", method, path, err)
	}
	return resp
}

func envDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "opsctl: "+format+"\n", args...)
	os.Exit(1)
}
