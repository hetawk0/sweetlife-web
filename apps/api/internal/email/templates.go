package email

import (
	"bytes"
	"errors"
	"fmt"
	htmltemplate "html/template"
	"net/url"
	texttemplate "text/template"
)

type TemplateData struct {
	Name      string
	Company   string
	Role      string
	ActionURL string
	Code      string
	Event     string
	Summary   string
}

type templatePair struct {
	subject string
	html    *htmltemplate.Template
	text    *texttemplate.Template
}

var messageTemplates = map[string]templatePair{
	"user_invitation": {
		subject: "You have been invited to Sweet Life",
		html: htmltemplate.Must(htmltemplate.New("invitation-html").Parse(
			`<p>Hello {{.Name}},</p><p>You have been invited to join <strong>{{.Company}}</strong> as {{.Role}}.</p><p><a href="{{.ActionURL}}">Accept invitation</a></p><p>This link expires soon. If you did not expect this invitation, you can ignore this message.</p>`,
		)),
		text: texttemplate.Must(texttemplate.New("invitation-text").Parse(
			"Hello {{.Name}},\n\nYou have been invited to join {{.Company}} as {{.Role}}.\n\nAccept invitation: {{.ActionURL}}\n\nThis link expires soon. If you did not expect this invitation, you can ignore this message.",
		)),
	},
	"password_reset": {
		subject: "Reset your Sweet Life password",
		html: htmltemplate.Must(htmltemplate.New("password-reset-html").Parse(
			`<p>Hello {{.Name}},</p><p>We received a request to reset your Sweet Life password.</p><p><a href="{{.ActionURL}}">Choose a new password</a></p><p>If you did not request this, you can ignore this message. The link expires soon.</p>`,
		)),
		text: texttemplate.Must(texttemplate.New("password-reset-text").Parse(
			"Hello {{.Name}},\n\nWe received a request to reset your Sweet Life password.\n\nChoose a new password: {{.ActionURL}}\n\nIf you did not request this, you can ignore this message. The link expires soon.",
		)),
	},
	"mfa_login_code": {
		subject: "Your Sweet Life sign-in code",
		html: htmltemplate.Must(htmltemplate.New("mfa-login-code-html").Parse(
			`<p>Hello {{.Name}},</p><p>Use this one-time code to sign in to Sweet Life:</p><p style="font-size:24px;font-weight:bold;letter-spacing:0.2em">{{.Code}}</p><p>This code expires in 10 minutes and can be used once. If you did not request it, you can ignore this message.</p>`,
		)),
		text: texttemplate.Must(texttemplate.New("mfa-login-code-text").Parse(
			"Hello {{.Name}},\n\nUse this one-time code to sign in to Sweet Life:\n\n{{.Code}}\n\nThis code expires in 10 minutes and can be used once. If you did not request it, you can ignore this message.",
		)),
	},
	"email_change_verification": {
		subject: "Verify your new Sweet Life email address",
		html: htmltemplate.Must(htmltemplate.New("email-change-html").Parse(
			`<p>Hello {{.Name}},</p><p>We received a request to change your Sweet Life account email.</p><p><a href="{{.ActionURL}}">Verify this email address</a></p><p>Your current email remains in use until verification. This link expires soon. If you did not request this change, you can ignore this message and contact your company administrator.</p>`,
		)),
		text: texttemplate.Must(texttemplate.New("email-change-text").Parse(
			"Hello {{.Name}},\n\nWe received a request to change your Sweet Life account email.\n\nVerify this email address: {{.ActionURL}}\n\nYour current email remains in use until verification. This link expires soon. If you did not request this change, you can ignore this message and contact your company administrator.",
		)),
	},
	"email_verification": {
		subject: "Verify your Sweet Life email address",
		html: htmltemplate.Must(htmltemplate.New("email-verification-html").Parse(
			`<p>Hello {{.Name}},</p><p>Confirm that you can access this email address. Use either the link or the one-time code below:</p><p><a href="{{.ActionURL}}">Verify this email address</a></p><p style="font-size:24px;font-weight:bold;letter-spacing:0.2em">{{.Code}}</p><p>The link and code expire in 10 minutes. Using either one invalidates the other. If you did not request this, you can ignore this message.</p>`,
		)),
		text: texttemplate.Must(texttemplate.New("email-verification-text").Parse(
			"Hello {{.Name}},\n\nConfirm that you can access this email address. Use either the link or the one-time code below:\n\nVerify this email address: {{.ActionURL}}\n\nCode: {{.Code}}\n\nThe link and code expire in 10 minutes. Using either one invalidates the other. If you did not request this, you can ignore this message.",
		)),
	},
	"security_notice": {
		subject: "A security update for your Sweet Life account",
		html: htmltemplate.Must(htmltemplate.New("security-html").Parse(
			`<p>Hello {{.Name}},</p><p>{{.Event}}</p><p>If this was not you, contact your company administrator immediately.</p>`,
		)),
		text: texttemplate.Must(texttemplate.New("security-text").Parse(
			"Hello {{.Name}},\n\n{{.Event}}\n\nIf this was not you, contact your company administrator immediately.",
		)),
	},
	"business_activity": {
		subject: "A Sweet Life business update",
		html: htmltemplate.Must(htmltemplate.New("business-html").Parse(
			`<p>Hello {{.Name}},</p><p><strong>{{.Company}}</strong></p><p>{{.Event}}</p><p>{{.Summary}}</p>`,
		)),
		text: texttemplate.Must(texttemplate.New("business-text").Parse(
			"Hello {{.Name}},\n\n{{.Company}}\n\n{{.Event}}\n{{.Summary}}",
		)),
	},
}

func RenderTemplate(key, to string, data TemplateData) (Message, error) {
	if err := validateAddress(to); err != nil {
		return Message{}, fmt.Errorf("invalid template recipient: %w", err)
	}
	template, ok := messageTemplates[key]
	if !ok {
		return Message{}, fmt.Errorf("unknown email template %q", key)
	}
	if data.ActionURL != "" {
		if err := validateActionURL(data.ActionURL); err != nil {
			return Message{}, err
		}
	}

	var htmlBody, textBody bytes.Buffer
	if err := template.html.Execute(&htmlBody, data); err != nil {
		return Message{}, fmt.Errorf("render email HTML: %w", err)
	}
	if err := template.text.Execute(&textBody, data); err != nil {
		return Message{}, fmt.Errorf("render email text: %w", err)
	}
	return Message{
		To:      []string{to},
		Subject: template.subject,
		HTML:    htmlBody.String(),
		Text:    textBody.String(),
		Tags:    []string{"sweetlife", key},
	}, nil
}

func validateActionURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return errors.New("email action link is invalid")
	}
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && isLoopback(parsed.Hostname())) {
		return errors.New("email action link must use HTTPS except for loopback development")
	}
	return nil
}
