package mailer

import (
	"strings"
	"testing"
)

func TestRenderCodes(t *testing.T) {
	for _, purpose := range []CodePurpose{SignIn, AuthorizeEmailChange, VerifyNewEmail} {
		t.Run(string(purpose), func(t *testing.T) {
			msg, err := RenderCode(purpose, "004281", 10)
			if err != nil {
				t.Fatal(err)
			}
			for _, body := range []string{msg.HTML, msg.Text} {
				if !strings.Contains(body, "004281") || !strings.Contains(body, "10 minutes") {
					t.Fatal("missing code or expiry")
				}
			}
			if strings.Contains(msg.HTML, "ZgotmplZ") {
				t.Fatal("invalid HTML URL")
			}
		})
	}
}

func TestInvalidCode(t *testing.T) {
	if _, err := RenderCode(SignIn, "12345", 10); err == nil {
		t.Fatal("accepted invalid code")
	}
	if _, err := RenderCode("unknown", "123456", 10); err == nil {
		t.Fatal("accepted unknown purpose")
	}
}

func TestEmailChanged(t *testing.T) {
	msg, err := RenderEmailChanged()
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{msg.HTML, msg.Text} {
		if !strings.Contains(body, "email address was changed") || !strings.Contains(body, "secure your email account") {
			t.Fatal("missing security notification")
		}
		if strings.Contains(body, "mailto:") || strings.Contains(body, "Cardwise support") {
			t.Fatal("unexpected support reference")
		}
	}
}

func TestLogoMarkup(t *testing.T) {
	data := codeData{Subject: "Test", Code: "123456", ExpiresInMinutes: 10, ShowLogo: true}
	msg, err := render(data.Subject, true, codeHTML, codeText, "code.txt", data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg.HTML, `src="cid:cardwise-logo@cardwise"`) {
		t.Fatal("missing CID logo reference")
	}
}
