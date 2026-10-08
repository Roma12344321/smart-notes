DROP TABLE IF EXISTS oauth_connections;

DROP INDEX IF EXISTS idx_users_username_lower;

DROP INDEX IF EXISTS idx_users_email_lower;

ALTER TABLE users
    RENAME COLUMN password_hash TO password;

ALTER TABLE users
    ALTER COLUMN email SET NOT NULL;

ALTER TABLE users
    ALTER COLUMN password SET NOT NULL;

ALTER TABLE users
    ADD CONSTRAINT users_username_key UNIQUE (username);

ALTER TABLE users
    ADD CONSTRAINT users_email_key UNIQUE (email);
