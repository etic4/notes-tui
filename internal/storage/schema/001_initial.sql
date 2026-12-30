CREATE TABLE notebooks (
    id          INTEGER PRIMARY KEY,
    name        TEXT    NOT NULL UNIQUE,
    sort_key    TEXT    NOT NULL,  -- nom sans accents ni majuscules
    created_at  INTEGER NOT NULL,  -- millisecondes depuis 1970
    updated_at  INTEGER NOT NULL
);

CREATE TABLE notes (
    id           INTEGER PRIMARY KEY,
    notebook_id  INTEGER NOT NULL REFERENCES notebooks(id) ON DELETE CASCADE,
    title        TEXT    NOT NULL,
    sort_key     TEXT    NOT NULL,
    priority     INTEGER NOT NULL DEFAULT 0 CHECK (priority BETWEEN 0 AND 3),
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL,
    -- En dernier : SQLite peut alors lister les titres sans lire les contenus.
    body         TEXT    NOT NULL DEFAULT ''
);

CREATE INDEX notes_by_title    ON notes(notebook_id, sort_key, id);
CREATE INDEX notes_by_date     ON notes(notebook_id, updated_at DESC, id DESC);
CREATE INDEX notes_by_priority ON notes(notebook_id, priority DESC, updated_at DESC, id DESC);

CREATE TABLE plugin_data (
    plugin  TEXT NOT NULL,
    key     TEXT NOT NULL,
    value   TEXT NOT NULL,
    PRIMARY KEY (plugin, key)
);
