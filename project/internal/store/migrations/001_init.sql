CREATE TABLE events (
    id          INTEGER PRIMARY KEY,
    type        TEXT    NOT NULL,
    time        INTEGER NOT NULL,
    source_id   TEXT    NOT NULL,
    track_id    INTEGER NOT NULL,
    class       TEXT    NOT NULL,
    rule_id     TEXT    NOT NULL DEFAULT '',
    frame_seq   INTEGER NOT NULL,
    confidence  REAL    NOT NULL
);
CREATE INDEX idx_events_time  ON events(time);
CREATE INDEX idx_events_class ON events(class);
