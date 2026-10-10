CREATE TABLE IF NOT EXISTS notes
(
    id         UUID PRIMARY KEY,
    user_id    UUID         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       VARCHAR(255) NOT NULL,
    text       TEXT         NOT NULL,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS files
(
    user_id    UUID         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id         UUID         NOT NULL,
    note_id    UUID REFERENCES notes (id) ON DELETE CASCADE,
    file_name  VARCHAR(255) NOT NULL,
    size_bytes BIGINT       NOT NULL,
    mime_type  VARCHAR(100) NOT NULL,
    status     VARCHAR(20)  NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ,

    PRIMARY KEY (user_id, id)
);

CREATE INDEX IF NOT EXISTS idx_files_user_note ON files (user_id, note_id);
CREATE INDEX IF NOT EXISTS idx_files_orphans ON files (created_at) WHERE status = 'pending';