package email

import (
	"strings"
	"testing"
)

func TestRenderTemplateEscapesUserProvidedHTML(t *testing.T) {
	t.Parallel()

	message, err := RenderTemplate("business_activity", "user@example.test", TemplateData{
		Name:    "<script>alert(1)</script>",
		Company: "Sweet Life",
		Event:   "Sale recorded",
		Summary: `<img src=x onerror="alert(1)">`,
	})
	if err != nil {
		t.Fatalf("render email template: %v", err)
	}
	if strings.Contains(message.HTML, "<script>") || strings.Contains(message.HTML, "<img") {
		t.Fatalf("HTML template did not escape user values: %s", message.HTML)
	}
	if !strings.Contains(message.Text, `<img src=x onerror="alert(1)">`) {
		t.Fatal("plain-text template should preserve readable text")
	}
}

func TestRenderTemplateRejectsInsecureActionLinks(t *testing.T) {
	t.Parallel()

	for _, actionURL := range []string{
		"http://sweetlife.example/reset?token=abc",
		"javascript:alert(1)",
		"https://user:pass@sweetlife.example/reset",
	} {
		if _, err := RenderTemplate("password_reset", "user@example.test", TemplateData{ActionURL: actionURL}); err == nil {
			t.Fatalf("expected unsafe action link %q to be rejected", actionURL)
		}
	}
}

func TestRenderTemplateRejectsUnknownTemplate(t *testing.T) {
	t.Parallel()

	if _, err := RenderTemplate("unknown", "user@example.test", TemplateData{}); err == nil {
		t.Fatal("expected unknown email template to be rejected")
	}
}

func TestMFALoginCodeTemplateEscapesNameAndIncludesCode(t *testing.T) {
	t.Parallel()

	message, err := RenderTemplate("mfa_login_code", "user@example.test", TemplateData{
		Name: "<script>unsafe</script>",
		Code: "012345",
	})
	if err != nil {
		t.Fatalf("render MFA email code: %v", err)
	}
	if strings.Contains(message.HTML, "<script>") || !strings.Contains(message.HTML, "012345") {
		t.Fatalf("MFA email HTML was not safely rendered: %s", message.HTML)
	}
	if !strings.Contains(message.Text, "012345") {
		t.Fatal("MFA email text did not include its code")
	}
}

func TestEmailVerificationTemplateIncludesBothMethodsAndEscapesData(t *testing.T) {
	t.Parallel()

	message, err := RenderTemplate("email_verification", "user@example.test", TemplateData{
		Name:      "<script>unsafe</script>",
		ActionURL: "https://sweetlife.example/verify-email#token=opaque",
		Code:      "012345",
	})
	if err != nil {
		t.Fatalf("render email verification message: %v", err)
	}
	if strings.Contains(message.HTML, "<script>") ||
		!strings.Contains(message.HTML, "token=opaque") ||
		!strings.Contains(message.HTML, "012345") ||
		!strings.Contains(message.Text, "token=opaque") ||
		!strings.Contains(message.Text, "012345") {
		t.Fatalf("email verification message omitted or failed to escape required data: %#v", message)
	}
}

func TestEmailChangeVerificationTemplateValidatesAndEscapesData(t *testing.T) {
	t.Parallel()

	message, err := RenderTemplate(
		"email_change_verification",
		"user@example.test",
		TemplateData{
			Name:      "<script>unsafe</script>",
			ActionURL: "https://sweetlife.example/verify-email-change#token=opaque",
		},
	)
	if err != nil {
		t.Fatalf("render email verification template: %v", err)
	}
	if strings.Contains(message.HTML, "<script>") || !strings.Contains(message.Text, "token=opaque") {
		t.Fatalf("email verification template output was not safely rendered: %s", message.HTML)
	}
}
