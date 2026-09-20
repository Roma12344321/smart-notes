CREATE TABLE IF NOT EXISTS users
(
    id         UUID PRIMARY KEY,
    username   VARCHAR     NOT NULL UNIQUE,
    email      VARCHAR     NOT NULL UNIQUE,
    password   VARCHAR     NOT NULL,
    role       VARCHAR     NOT NULL DEFAULT 'user',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ
);