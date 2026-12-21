package template_test

import (
	"errors"
	"strings"
	"testing"

	"notification-service/internal/domain"
	"notification-service/internal/template"
)

func TestTemplateEngine_RenderAndStrictValidation(t *testing.T) {
	eng := template.NewEngine()

	subj, body, err := eng.Render(
		"Welcome {{user_name}}!",
		"<p>Hi {{ user_name }}, your OTP is <b>{{otp_code}}</b>.</p>",
		map[string]string{
			"user_name": "Gia Huy",
			"otp_code":  "482910",
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if subj != "Welcome Gia Huy!" {
		t.Fatalf("subject = %q, want %q", subj, "Welcome Gia Huy!")
	}
	if body != "<p>Hi Gia Huy, your OTP is <b>482910</b>.</p>" {
		t.Fatalf("body = %q", body)
	}

	// Missing variable must fail strictly with ErrMissingTemplateVar
	_, _, err = eng.Render("Hi {{user_name}}", "OTP: {{otp_code}}", map[string]string{"user_name": "Huy"})
	if !errors.Is(err, domain.ErrMissingTemplateVar) {
		t.Fatalf("expected ErrMissingTemplateVar, got %v", err)
	}
	if !strings.Contains(err.Error(), "otp_code") {
		t.Fatalf("error should mention missing var name, got %v", err)
	}
}

func TestMaskingSensitivePayloads(t *testing.T) {
	masked := template.MaskVariablesForLog(map[string]string{
		"user_name": "Huy",
		"otp_code":  "998877",
		"api_token": "secret123",
	})
	if masked["user_name"] != "Huy" {
		t.Fatalf("non-sensitive field should remain intact: %v", masked)
	}
	if masked["otp_code"] != "[REDACTED]" || masked["api_token"] != "[REDACTED]" {
		t.Fatalf("sensitive fields must be redacted: %v", masked)
	}

	preview := template.MaskSensitiveText("Your OTP verification code is 482910")
	if strings.Contains(preview, "482910") {
		t.Fatalf("OTP leaked in masked text: %q", preview)
	}
}
