package mail

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
)

// NormalizeLocale returns one of "en", "fr", or "ar", defaulting to "en".
func NormalizeLocale(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "fr":
		return "fr"
	case "ar":
		return "ar"
	default:
		return "en"
	}
}

type emailTemplateData struct {
	Lang        string
	Dir         string
	Preheader   string
	BrandName   string
	Heading     string
	Greeting    string
	Body        string
	CTALabel    string
	ActionURL   string
	FallbackMsg string
	ExpiryNote  string
	FooterNote  string
}

var baseEmailTmpl = template.Must(template.New("arbah_email").Parse(`<!doctype html>
<html lang="{{.Lang}}" dir="{{.Dir}}">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>{{.Heading}}</title>
</head>
<body style="margin:0;padding:0;background:#f4f5f7;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,'Noto Sans Arabic',Arial,sans-serif;color:#11131f;direction:{{.Dir}};">
  <div style="display:none;max-height:0;overflow:hidden;">{{.Preheader}}</div>
  <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="background:#f4f5f7;padding:32px 16px;">
    <tr>
      <td align="center">
        <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="max-width:560px;background:#ffffff;border:1px solid #e4e6ec;border-radius:14px;overflow:hidden;">
          <tr>
            <td style="padding:24px 28px;border-bottom:1px solid #eef0f4;text-align:{{if eq .Dir "rtl"}}right{{else}}left{{end}};">
              <span style="display:inline-block;background:#11131f;color:#ffffff;font-weight:700;font-size:15px;padding:6px 12px;border-radius:8px;letter-spacing:0.04em;">{{.BrandName}}</span>
            </td>
          </tr>
          <tr>
            <td style="padding:28px;text-align:{{if eq .Dir "rtl"}}right{{else}}left{{end}};">
              <h1 style="margin:0 0 14px;font-size:22px;line-height:1.3;color:#11131f;">{{.Heading}}</h1>
              <p style="margin:0 0 12px;font-size:15px;line-height:1.6;color:#272b3a;">{{.Greeting}}</p>
              <p style="margin:0 0 24px;font-size:15px;line-height:1.6;color:#4a5063;">{{.Body}}</p>
              {{if and .ActionURL .CTALabel}}
              <p style="margin:0 0 24px;">
                <a href="{{.ActionURL}}" style="display:inline-block;background:#11131f;color:#ffffff;text-decoration:none;font-size:14px;font-weight:600;padding:12px 24px;border-radius:999px;">{{.CTALabel}}</a>
              </p>
              <p style="margin:0 0 10px;font-size:12px;line-height:1.5;color:#6c7285;">{{.FallbackMsg}}</p>
              <p style="margin:0 0 20px;font-size:12px;line-height:1.5;word-break:break-all;direction:ltr;text-align:{{if eq .Dir "rtl"}}right{{else}}left{{end}};"><a href="{{.ActionURL}}" style="color:#4f46e5;text-decoration:underline;">{{.ActionURL}}</a></p>
              {{end}}
              <p style="margin:0;font-size:13px;line-height:1.5;color:#6c7285;">{{.ExpiryNote}}</p>
            </td>
          </tr>
          <tr>
            <td style="padding:18px 28px;background:#fafbfc;border-top:1px solid #eef0f4;font-size:12px;line-height:1.5;color:#6c7285;text-align:{{if eq .Dir "rtl"}}right{{else}}left{{end}};">
              {{.FooterNote}}
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`))

func renderEmail(data emailTemplateData) (htmlOut, textOut string, err error) {
	var buf bytes.Buffer
	if err := baseEmailTmpl.Execute(&buf, data); err != nil {
		return "", "", fmt.Errorf("mail: render template: %w", err)
	}
	var text strings.Builder
	text.WriteString(data.BrandName)
	text.WriteString("\n\n")
	text.WriteString(data.Heading)
	text.WriteString("\n\n")
	text.WriteString(data.Greeting)
	text.WriteString("\n\n")
	text.WriteString(data.Body)
	text.WriteString("\n\n")
	if data.ActionURL != "" {
		text.WriteString(data.CTALabel)
		text.WriteString(": ")
		text.WriteString(data.ActionURL)
		text.WriteString("\n\n")
	}
	text.WriteString(data.ExpiryNote)
	text.WriteString("\n\n")
	text.WriteString(data.FooterNote)
	text.WriteString("\n")
	return buf.String(), text.String(), nil
}

// RenderVerificationEmail builds a localized EN/FR/AR email verification message.
func RenderVerificationEmail(locale, recipientName, verifyURL, expiresLabel string) (Message, error) {
	loc := NormalizeLocale(locale)
	name := strings.TrimSpace(recipientName)
	if expiresLabel == "" {
		expiresLabel = "24 hours"
	}

	var d emailTemplateData
	var subject string
	switch loc {
	case "fr":
		subject = "Vérifiez votre adresse e-mail — Arbah"
		d = emailTemplateData{
			Lang: "fr", Dir: "ltr", BrandName: "Arbah",
			Preheader:   "Confirmez votre adresse e-mail pour sécuriser votre compte marchand.",
			Heading:     "Vérifiez votre adresse e-mail",
			Greeting:    fmt.Sprintf("Bonjour %s,", name),
			Body:        "Merci de votre inscription sur Arbah. Confirmez votre adresse e-mail afin de sécuriser l’accès à votre espace marchand.",
			CTALabel:    "Vérifier mon e-mail",
			ActionURL:   verifyURL,
			FallbackMsg: "Si le bouton ne fonctionne pas, copiez et ouvrez ce lien dans votre navigateur :",
			ExpiryNote:  fmt.Sprintf("Ce lien expire dans %s. Si vous n’êtes pas à l’origine de cette demande, ignorez cet e-mail.", expiresLabel),
			FooterNote:  "Message automatique envoyé par Arbah. Ne partagez jamais ce lien.",
		}
	case "ar":
		subject = "تأكيد بريدك الإلكتروني — أرباح"
		d = emailTemplateData{
			Lang: "ar", Dir: "rtl", BrandName: "Arbah",
			Preheader:   "أكّد بريدك الإلكتروني لتأمين حسابك على منصة أرباح.",
			Heading:     "تأكيد بريدك الإلكتروني",
			Greeting:    fmt.Sprintf("مرحبًا %s،", name),
			Body:        "شكرًا لتسجيلك في منصة أرباح. يُرجى تأكيد عنوان بريدك الإلكتروني لتأمين حساب التاجر الخاص بك.",
			CTALabel:    "تأكيد البريد الإلكتروني",
			ActionURL:   verifyURL,
			FallbackMsg: "إذا لم يعمل الزر، انسخ الرابط التالي وافتحه في المتصفح:",
			ExpiryNote:  fmt.Sprintf("تنتهي صلاحية هذا الرابط خلال %s. إذا لم تطلب هذا الإجراء، يمكنك تجاهل الرسالة.", expiresLabel),
			FooterNote:  "رسالة آلية من منصة أرباح. لا تشارك هذا الرابط مع أي شخص.",
		}
	default:
		subject = "Verify your email address — Arbah"
		d = emailTemplateData{
			Lang: "en", Dir: "ltr", BrandName: "Arbah",
			Preheader:   "Confirm your email address to secure your Arbah merchant account.",
			Heading:     "Verify your email address",
			Greeting:    fmt.Sprintf("Hi %s,", name),
			Body:        "Welcome to Arbah. Please confirm your email address to keep your merchant account secure and recoverable.",
			CTALabel:    "Verify email address",
			ActionURL:   verifyURL,
			FallbackMsg: "If the button does not work, copy and open this link in your browser:",
			ExpiryNote:  fmt.Sprintf("This link expires in %s. If you did not create an Arbah account, you can safely ignore this email.", expiresLabel),
			FooterNote:  "Automated transactional email from Arbah. Never share this link.",
		}
	}

	htmlBody, textBody, err := renderEmail(d)
	if err != nil {
		return Message{}, err
	}
	return Message{Subject: subject, HTMLBody: htmlBody, TextBody: textBody}, nil
}

// RenderPasswordResetEmail builds a localized EN/FR/AR password reset message.
func RenderPasswordResetEmail(locale, recipientName, resetURL, expiresLabel string) (Message, error) {
	loc := NormalizeLocale(locale)
	name := strings.TrimSpace(recipientName)
	if expiresLabel == "" {
		expiresLabel = "1 hour"
	}

	var d emailTemplateData
	var subject string
	switch loc {
	case "fr":
		subject = "Réinitialisez votre mot de passe — Arbah"
		d = emailTemplateData{
			Lang: "fr", Dir: "ltr", BrandName: "Arbah",
			Preheader:   "Utilisez ce lien sécurisé pour choisir un nouveau mot de passe.",
			Heading:     "Réinitialisez votre mot de passe",
			Greeting:    fmt.Sprintf("Bonjour %s,", name),
			Body:        "Nous avons reçu une demande de réinitialisation du mot de passe de votre compte marchand Arbah.",
			CTALabel:    "Réinitialiser le mot de passe",
			ActionURL:   resetURL,
			FallbackMsg: "Si le bouton ne fonctionne pas, copiez et ouvrez ce lien dans votre navigateur :",
			ExpiryNote:  fmt.Sprintf("Ce lien est à usage unique et expire dans %s. Si vous n’êtes pas à l’origine de cette demande, ignorez simplement cet e-mail.", expiresLabel),
			FooterNote:  "Message de sécurité envoyé par Arbah. Ne transférez jamais ce lien.",
		}
	case "ar":
		subject = "إعادة تعيين كلمة المرور — أرباح"
		d = emailTemplateData{
			Lang: "ar", Dir: "rtl", BrandName: "Arbah",
			Preheader:   "استخدم هذا الرابط الآمن لاختيار كلمة مرور جديدة لحسابك.",
			Heading:     "إعادة تعيين كلمة المرور",
			Greeting:    fmt.Sprintf("مرحبًا %s،", name),
			Body:        "تلقينا طلبًا لإعادة تعيين كلمة المرور لحساب التاجر الخاص بك في منصة أرباح.",
			CTALabel:    "إعادة تعيين كلمة المرور",
			ActionURL:   resetURL,
			FallbackMsg: "إذا لم يعمل الزر، انسخ الرابط التالي وافتحه في المتصفح:",
			ExpiryNote:  fmt.Sprintf("هذا الرابط للاستخدام مرة واحدة فقط وتنتهي صلاحيته خلال %s. إذا لم تطلب ذلك، يمكنك تجاهل هذه الرسالة بأمان.", expiresLabel),
			FooterNote:  "رسالة أمنية من منصة أرباح. لا تشارك هذا الرابط مع أي جهة.",
		}
	default:
		subject = "Reset your password — Arbah"
		d = emailTemplateData{
			Lang: "en", Dir: "ltr", BrandName: "Arbah",
			Preheader:   "Use this secure link to set a new password for your Arbah account.",
			Heading:     "Reset your password",
			Greeting:    fmt.Sprintf("Hi %s,", name),
			Body:        "We received a request to reset the password for your Arbah merchant account.",
			CTALabel:    "Reset password",
			ActionURL:   resetURL,
			FallbackMsg: "If the button does not work, copy and open this link in your browser:",
			ExpiryNote:  fmt.Sprintf("This single-use link expires in %s. If you did not request a password reset, you can safely ignore this email.", expiresLabel),
			FooterNote:  "Security email from Arbah. Never forward or share this link.",
		}
	}

	htmlBody, textBody, err := renderEmail(d)
	if err != nil {
		return Message{}, err
	}
	return Message{Subject: subject, HTMLBody: htmlBody, TextBody: textBody}, nil
}

// RenderPasswordChangedEmail builds a localized EN/FR/AR security notification after password reset.
func RenderPasswordChangedEmail(locale, recipientName string) (Message, error) {
	loc := NormalizeLocale(locale)
	name := strings.TrimSpace(recipientName)

	var d emailTemplateData
	var subject string
	switch loc {
	case "fr":
		subject = "Votre mot de passe a été modifié — Arbah"
		d = emailTemplateData{
			Lang: "fr", Dir: "ltr", BrandName: "Arbah",
			Preheader:  "Confirmation de modification du mot de passe de votre compte.",
			Heading:    "Mot de passe modifié",
			Greeting:   fmt.Sprintf("Bonjour %s,", name),
			Body:       "Le mot de passe de votre compte marchand Arbah vient d’être modifié et toutes vos sessions actives ont été déconnectées par sécurité.",
			ExpiryNote: "Si vous n’êtes pas à l’origine de cette action, contactez immédiatement notre équipe support.",
			FooterNote: "Alerte de sécurité automatique envoyée par Arbah.",
		}
	case "ar":
		subject = "تم تغيير كلمة المرور الخاصة بك — أرباح"
		d = emailTemplateData{
			Lang: "ar", Dir: "rtl", BrandName: "Arbah",
			Preheader:  "تأكيد تغيير كلمة مرور حسابك على منصة أرباح.",
			Heading:    "تم تغيير كلمة المرور",
			Greeting:   fmt.Sprintf("مرحبًا %s،", name),
			Body:       "تم تحديث كلمة مرور حساب التاجر الخاص بك في منصة أرباح، وتم تسجيل الخروج من جميع الجلسات النشطة لحماية حسابك.",
			ExpiryNote: "إذا لم تقم بهذا التغيير، يُرجى التواصل فورًا مع فريق الدعم.",
			FooterNote: "تنبيه أمني آلي من منصة أرباح.",
		}
	default:
		subject = "Your password was changed — Arbah"
		d = emailTemplateData{
			Lang: "en", Dir: "ltr", BrandName: "Arbah",
			Preheader:  "Confirmation that your Arbah account password was updated.",
			Heading:    "Password changed",
			Greeting:   fmt.Sprintf("Hi %s,", name),
			Body:       "Your Arbah merchant account password was just updated, and all existing active sessions were signed out for your protection.",
			ExpiryNote: "If you did not make this change, please contact support immediately and reset your password again.",
			FooterNote: "Automated security alert from Arbah.",
		}
	}

	htmlBody, textBody, err := renderEmail(d)
	if err != nil {
		return Message{}, err
	}
	return Message{Subject: subject, HTMLBody: htmlBody, TextBody: textBody}, nil
}
