CREATE TABLE IF NOT EXISTS messages
(
    id           UUID         NOT NULL PRIMARY KEY,
    user_id      UUID         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    chat_user_id UUID         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    text         TEXT         NOT NULL,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_messages_chat ON messages (chat_user_id, created_at);

-- пользователь-бот: автор ответов агента (domain.BotID)
INSERT INTO users (id, username, email, password, role, created_at)
VALUES ('00000000-0000-0000-0000-000000000001', 'agent-bot', 'agent-bot@myartifact.local', '!', 'bot', now())
ON CONFLICT (id) DO NOTHING;
