UPDATE users SET email = 'unknown_' || id || '@unknown.com' WHERE email IS NULL;
ALTER TABLE users ALTER COLUMN email SET NOT NULL;

DROP TABLE IF EXISTS oauth_connections;
