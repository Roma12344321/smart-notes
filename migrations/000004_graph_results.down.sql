DROP TABLE IF EXISTS graph_facts;
DROP TABLE IF EXISTS graph_entities;
DROP TABLE IF EXISTS note_labels;

ALTER TABLE notes DROP COLUMN IF EXISTS graph_status;
