-- +goose Up

CREATE TABLE auth_challenges (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    email TEXT NOT NULL,
    purpose TEXT NOT NULL,

    email_change_request_id UUID
        REFERENCES email_change_requests(id)
        ON DELETE CASCADE,

    code_mac BYTEA NOT NULL,

    failed_attempts INTEGER NOT NULL DEFAULT 0,

    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    invalidated_at TIMESTAMPTZ,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT auth_challenges_email_not_empty
        CHECK (length(trim(email)) > 0),

    CONSTRAINT auth_challenges_purpose_check
        CHECK (purpose IN (
            'sign_in',
            'authorize_email_change',
            'verify_new_email'
        )),

    CONSTRAINT auth_challenges_binding_check
        CHECK (
            (
                purpose = 'sign_in'
                AND email_change_request_id IS NULL
            )
            OR
            (
                purpose IN (
                    'authorize_email_change',
                    'verify_new_email'
                )
                AND email_change_request_id IS NOT NULL
            )
        ),

    CONSTRAINT auth_challenges_mac_length_check
        CHECK (octet_length(code_mac) = 32),

    CONSTRAINT auth_challenges_attempts_check
        CHECK (failed_attempts >= 0),

    CONSTRAINT auth_challenges_expiry_check
        CHECK (expires_at > created_at),

    CONSTRAINT auth_challenges_terminal_state_check
        CHECK (
            consumed_at IS NULL
            OR invalidated_at IS NULL
        )
);

CREATE INDEX auth_challenges_email_purpose_idx
    ON auth_challenges (
        lower(email),
        purpose,
        created_at DESC
    );

CREATE INDEX auth_challenges_expires_at_idx
    ON auth_challenges (expires_at);

CREATE INDEX auth_challenges_email_change_request_idx
    ON auth_challenges (email_change_request_id);

CREATE UNIQUE INDEX auth_challenges_pending_sign_in_idx
    ON auth_challenges (lower(email))
    WHERE purpose = 'sign_in'
      AND consumed_at IS NULL
      AND invalidated_at IS NULL;

CREATE UNIQUE INDEX auth_challenges_pending_email_change_idx
    ON auth_challenges (email_change_request_id, purpose)
    WHERE email_change_request_id IS NOT NULL
      AND consumed_at IS NULL
      AND invalidated_at IS NULL;

-- +goose Down

DROP TABLE auth_challenges;