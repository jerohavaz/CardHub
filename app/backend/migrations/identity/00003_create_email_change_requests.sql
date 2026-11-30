-- +goose Up

CREATE TABLE email_change_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    user_id UUID NOT NULL
        REFERENCES users(id) ON DELETE CASCADE,

    current_email TEXT NOT NULL,
    new_email TEXT NOT NULL,

    authorized_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,

    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT email_change_requests_different_email
        CHECK (lower(current_email) <> lower(new_email)),

    CONSTRAINT email_change_requests_expiry_check
        CHECK (expires_at > created_at),

    CONSTRAINT email_change_requests_authorization_check
        CHECK (
            completed_at IS NULL
            OR authorized_at IS NOT NULL
        ),

    CONSTRAINT email_change_requests_terminal_state_check
        CHECK (
            completed_at IS NULL
            OR cancelled_at IS NULL
        )
);

CREATE UNIQUE INDEX email_change_requests_pending_idx
    ON email_change_requests (user_id)
    WHERE completed_at IS NULL
      AND cancelled_at IS NULL;

CREATE INDEX email_change_requests_expires_at_idx
    ON email_change_requests (expires_at);

-- +goose Down

DROP TABLE email_change_requests;