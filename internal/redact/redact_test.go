package redact_test

import (
	"strings"
	"testing"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/redact"
)

func TestRedact_APIKey(t *testing.T) {
	input := "Use key sk-abcdefghijklmnopqrstu to authenticate."
	result, report, err := redact.Redact(input)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result, "sk-abcdefghijklmnopqrstu") {
		t.Error("API key should have been redacted")
	}
	if report.SecretsDetected == 0 {
		t.Error("expected at least one secret detected")
	}
}

func TestRedact_Email(t *testing.T) {
	input := "Contact admin@example.com for access."
	result, report, err := redact.Redact(input)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result, "admin@example.com") {
		t.Error("email should have been redacted")
	}
	if report.SecretsDetected == 0 {
		t.Error("expected email detection")
	}
}

func TestRedact_InternalIP(t *testing.T) {
	input := "Service running at 10.0.1.100 and 192.168.1.50."
	result, report, err := redact.Redact(input)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result, "10.0.1.100") {
		t.Error("internal IP 10.x should have been redacted")
	}
	if strings.Contains(result, "192.168.1.50") {
		t.Error("internal IP 192.168.x should have been redacted")
	}
	if report.SecretsDetected == 0 {
		t.Error("expected secrets detected")
	}
}

func TestRedact_Password(t *testing.T) {
	input := "password=supersecret123 is bad practice"
	result, report, err := redact.Redact(input)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result, "supersecret123") {
		t.Error("password should have been redacted")
	}
	_ = report
}

func TestRedact_NoSecrets(t *testing.T) {
	input := "This is a normal roadmap item about improving CI/CD pipelines."
	result, report, err := redact.Redact(input)
	if err != nil {
		t.Fatal(err)
	}
	if result != input {
		t.Errorf("expected unchanged text, got: %s", result)
	}
	if report.SecretsDetected != 0 {
		t.Errorf("expected 0 secrets, got %d", report.SecretsDetected)
	}
}

func TestRedact_StablePlaceholders(t *testing.T) {
	input := "Keys: sk-key1234567890abcdefgh and sk-key1234567890abcdefgh"
	result, _, err := redact.Redact(input)
	if err != nil {
		t.Fatal(err)
	}
	// Both occurrences should be redacted (may be same or different placeholders)
	if strings.Contains(result, "sk-key") {
		t.Error("keys should be redacted")
	}
}

func TestRedact_PrivateKey(t *testing.T) {
	input := "-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEA...\n-----END RSA PRIVATE KEY-----"
	result, report, err := redact.Redact(input)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result, "PRIVATE KEY") {
		t.Error("private key should have been redacted")
	}
	if report.SecretsDetected == 0 {
		t.Error("expected private key detection")
	}
}
