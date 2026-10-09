ALTER TABLE users ALTER COLUMN email DROP NOT NULL;

CREATE TABLE IF NOT EXISTS oauth_connections
(
    user_id          UUID         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider         VARCHAR(50)  NOT NULL,
    provider_user_id VARCHAR(255) NOT NULL,
    access_token     TEXT,
    refresh_token    TEXT,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT now(),

    PRIMARY KEY (user_id, provider),

    CONSTRAINT uq_provider_user UNIQUE (provider, provider_user_id)
);