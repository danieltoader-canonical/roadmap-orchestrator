package redact

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/model"
)

// counter tracks per-category redaction indices for stable placeholders.
type counter struct {
	counts map[string]int
}

func newCounter() *counter {
	return &counter{counts: make(map[string]int)}
}

func (c *counter) next(category string) string {
	c.counts[category]++
	return fmt.Sprintf("[REDACTED_%s_%d]", strings.ToUpper(category), c.counts[category])
}

var (
	// API keys: sk-... or Bearer token
	reAPIKey    = regexp.MustCompile(`(?i)(sk-[A-Za-z0-9]{20,}|Bearer\s+[A-Za-z0-9._\-]{20,})`)
	// JWT: three base64url segments
	reJWT = regexp.MustCompile(`[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}`)
	// password=value
	rePassword = regexp.MustCompile(`(?i)(password\s*[:=]\s*)(\S+)`)
	// Private key blocks
	rePrivateKey = regexp.MustCompile(`-----BEGIN[^-]+PRIVATE KEY-----[\s\S]*?-----END[^-]+PRIVATE KEY-----`)
	// Email addresses
	reEmail = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)
	// Internal IPs
	reInternalIP = regexp.MustCompile(`\b(10\.\d{1,3}\.\d{1,3}\.\d{1,3}|172\.(1[6-9]|2\d|3[0-1])\.\d{1,3}\.\d{1,3}|192\.168\.\d{1,3}\.\d{1,3})\b`)
	// Database URLs with credentials: proto://user:pass@host
	reDBURL = regexp.MustCompile(`(?i)[a-z][a-z0-9+\-.]*://[^:@\s]+:[^@\s]+@\S+`)
	// High-entropy key=value (32+ char value in assignment context)
	reHighEntropy = regexp.MustCompile(`(?i)(?:key|token|secret|api_key|apikey|auth)\s*[:=]\s*([A-Za-z0-9+/=_\-]{32,})`)
)

// Redact scans text for secrets and replaces them with stable indexed placeholders.
func Redact(text string) (string, model.RedactionReport, error) {
	c := newCounter()
	categories := map[string]bool{}

	// Private keys (multi-line, first pass)
	text = rePrivateKey.ReplaceAllStringFunc(text, func(m string) string {
		categories["PRIVATE_KEY"] = true
		return c.next("PRIVATE_KEY")
	})

	// Database URLs
	text = reDBURL.ReplaceAllStringFunc(text, func(m string) string {
		categories["DB_URL"] = true
		return c.next("DB_URL")
	})

	// JWT tokens
	text = reJWT.ReplaceAllStringFunc(text, func(m string) string {
		categories["JWT"] = true
		return c.next("JWT")
	})

	// API keys / Bearer tokens
	text = reAPIKey.ReplaceAllStringFunc(text, func(m string) string {
		categories["SECRET"] = true
		return c.next("SECRET")
	})

	// High-entropy tokens in key=value context
	text = reHighEntropy.ReplaceAllStringFunc(text, func(m string) string {
		categories["SECRET"] = true
		return c.next("SECRET")
	})

	// Passwords
	text = rePassword.ReplaceAllStringFunc(text, func(m string) string {
		sub := rePassword.FindStringSubmatch(m)
		if len(sub) > 1 {
			categories["SECRET"] = true
			return sub[1] + c.next("SECRET")
		}
		return m
	})

	// Email addresses
	text = reEmail.ReplaceAllStringFunc(text, func(m string) string {
		categories["EMAIL"] = true
		return c.next("EMAIL")
	})

	// Internal IPs
	text = reInternalIP.ReplaceAllStringFunc(text, func(m string) string {
		categories["IP"] = true
		return c.next("IP")
	})

	// Build report
	var catList []string
	for k := range categories {
		catList = append(catList, k)
	}
	total := 0
	for _, v := range c.counts {
		total += v
	}

	report := model.RedactionReport{
		SecretsDetected: total,
		Categories:      catList,
	}
	return text, report, nil
}
