ALTER TABLE notes ADD COLUMN IF NOT EXISTS graph_status VARCHAR(20) NOT NULL DEFAULT 'pending';

CREATE TABLE IF NOT EXISTS note_labels
(
    note_id UUID         NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
    user_id UUID         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name    VARCHAR(255) NOT NULL,
    summary TEXT         NOT NULL DEFAULT '',

    PRIMARY KEY (note_id, name)
);

CREATE INDEX IF NOT EXISTS idx_note_labels_user ON note_labels (user_id);

CREATE TABLE IF NOT EXISTS graph_entities
(
    user_id    UUID         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    uuid       UUID         NOT NULL,
    name       VARCHAR(255) NOT NULL,
    summary    TEXT         NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT now(),

    PRIMARY KEY (user_id, uuid)
);

CREATE TABLE IF NOT EXISTS graph_facts
(
    user_id     UUID         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    uuid        UUID         NOT NULL,
    source_uuid UUID         NOT NULL,
    target_uuid UUID         NOT NULL,
    name        VARCHAR(255) NOT NULL,
    fact        TEXT         NOT NULL,
    expired_at  TIMESTAMPTZ,
    invalid_at  TIMESTAMPTZ,
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),

    PRIMARY KEY (user_id, uuid)
);
