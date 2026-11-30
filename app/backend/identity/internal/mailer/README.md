# Cardwise mailer — Glacier

Replace `identity/internal/mailer/` with this directory, rather than merging old files. The four `Sender` methods, Zap development output, embedded logo, Glacier HTML templates and plain-text alternatives are preserved.

## Setup

Requires the existing `cardhub/backend/foundation/config` package to define `AppEnv` and the typed constants `PROD` (`production`) and `DEVELOPMENT` (`development`). Use the `LoadAppEnv` parser discussed previously. For deployment safety, require `APP_ENV` explicitly rather than silently defaulting to development. The application's config loader should parse SMTP fields only in production.

The identity Go module needs `github.com/wneessen/go-mail` and `go.uber.org/zap`. Keep the dependency versions already used by your project; if go-mail is missing, run `go get github.com/wneessen/go-mail` from the identity module.

```go
sender, err := mailer.NewSender(cfg.AppEnv, cfg.SMTP, logger)
if err != nil {
    logger.Fatal("failed to initialize mailer", zap.Error(err))
}
```

- `APP_ENV=development`: Zap console mailer. All SMTP settings are ignored. Codes are secrets; only use local development accounts and logs.
- `APP_ENV=production`: SMTP mailer. TLS required; invalid SMTP settings fail initialization. No fallback to the development mailer.
- Unknown environments: error.

Remove old `Mode`, `MAIL_MODE`, `MAIL_DEVELOPMENT_MODE`, `DevelopmentMode`, `SupportEmail` and `mailer.Config` references. Use `mailer.SMTPConfig`. A standalone preview program can call `mailer.New(smtpConfig)` directly to test actual SMTP delivery without starting the application in production mode. Direct construction bypasses the factory's production policy and is intended for deliberate transport testing or trusted callers.

The production application config loader should require `SMTP_HOST`, `SMTP_USERNAME`, `SMTP_PASSWORD`, and `SMTP_FROM` for STRATO. The SMTP constructor remains provider-independent and supports trusted unauthenticated relays. Its default TLS policy is mandatory STARTTLS; explicit implicit TLS is used for STRATO on port 465. The constructor also supports plaintext local SMTP (e.g. Mailpit) without authentication, but the environment-based production factory rejects it.

## Templates

The three OTP purposes share `code.html`/`code.txt`. The email change notification uses `email-changed.html`/`email-changed.txt`. All share the same Glacier layout and actual embedded PNG logo. No support address is required. The email change notification does not provide an account recovery channel.

```go
sender.SendSignInCode(ctx, recipient, "004281", 10)
sender.SendEmailChangeAuthorizationCode(ctx, currentEmail, "192837", 10)
sender.SendNewEmailVerificationCode(ctx, newEmail, "736291", 10)
sender.SendEmailChanged(ctx, previousEmail)
```

Check every returned error. Call the change notification only after committing the change. OTP generation, persistence, limits, and verification belong to the auth service.

## Tests

Run `go test ./internal/mailer` from the identity module root. The factory tests cover environment selection, no SMTP requirement in development, mandatory TLS in production, and unknown environments. Development tests cover structured logging and input validation. Template tests cover the four emails and CID logo markup.
