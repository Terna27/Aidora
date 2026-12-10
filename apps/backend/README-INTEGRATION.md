# AIDORA provider integration patch

This patch adds SMTP email and Africa's Talking SMS delivery for the existing
`auth.VerificationCodeSender` interface.

## Files

Copy these files into the matching locations in `apps/backend`:

- `internal/config/auth_delivery.go`
- `internal/config/auth_delivery_test.go`
- `internal/notification/sender.go`
- `internal/notification/sender_test.go`

No third-party Go dependency is added.

## Wire the sender in `cmd/api/main.go`

Add this import:

```go
"github.com/Terna27/Aidora/apps/backend/internal/notification"
```

Immediately after `config.LoadAuthChallengeConfig()` succeeds, load delivery config:

```go
deliveryConfig, err := config.LoadAuthDeliveryConfig()
if err != nil {
    return fmt.Errorf("load authentication delivery configuration: %w", err)
}
```

Replace the existing `ConfigureVerification(challengeConfig.Pepper, nil)` block with:

```go
verificationSender := notification.NewSender(deliveryConfig)

if err := authService.ConfigureVerification(
    challengeConfig.Pepper,
    verificationSender,
); err != nil {
    return fmt.Errorf("configure authentication verification: %w", err)
}
```

The sender satisfies `auth.VerificationCodeSender` structurally. The notification
package intentionally does not import `internal/auth`, avoiding an import cycle.

## Environment

Add these values to the backend environment. Use real provider credentials only
in your local secret environment or deployment secret manager; do not commit them.

```env
AUTH_CHALLENGE_PEPPER=<existing-secret-of-at-least-32-bytes>

SMTP_HOST=<your-smtp-host>
SMTP_PORT=587
SMTP_USERNAME=<smtp-username>
SMTP_PASSWORD=<smtp-password>
SMTP_FROM_EMAIL=<verified-sender-email>
SMTP_FROM_NAME=AIDORA

AFRICASTALKING_USERNAME=<your-africas-talking-username>
AFRICASTALKING_API_KEY=<your-africas-talking-api-key>
AFRICASTALKING_SENDER_ID=<approved-sender-id-if-enabled-for-your-account>
```

`SMTP_PORT` defaults to `587`. SMTP delivery requires STARTTLS; the sender refuses
to send if the SMTP server does not advertise STARTTLS. Use a provider endpoint
that supports STARTTLS on the configured port. Africa's Talking sender ID is
optional because availability/approval depends on the account and destination.

## Tests

From `apps/backend`:

```powershell
gofmt -w internal/config/auth_delivery.go internal/config/auth_delivery_test.go internal/notification/sender.go internal/notification/sender_test.go cmd/api/main.go
go test -count=1 ./internal/config ./internal/notification ./internal/auth
go test -count=1 ./...
```

The SMS adapter tests use `httptest`; they do not call Africa's Talking. SMTP
delivery still requires a real configured SMTP account for an end-to-end send.
