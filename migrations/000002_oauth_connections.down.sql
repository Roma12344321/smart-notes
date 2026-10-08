DROP TABLE IF EXISTS oauth_connections;

DROP INDEX IF EXISTS idx_users_username_lower;

DROP INDEX IF EXISTS idx_users_email_lower;

ALTER TABLE users
    ADD CONSTRAINT users_username_key UNIQUE (username);

ALTER TABLE users
    ADD CONSTRAINT users_email_key UNIQUE (email);
