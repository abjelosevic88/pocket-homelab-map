CREATE TABLE users (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  email         TEXT NOT NULL UNIQUE,
  name          TEXT NOT NULL DEFAULT '',
  password_hash TEXT NOT NULL DEFAULT '',
  role          TEXT NOT NULL DEFAULT 'member',
  created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at    TEXT
);

CREATE TABLE sessions (
  id         TEXT PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TEXT NOT NULL,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE api_tokens (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name         TEXT NOT NULL DEFAULT '',
  token_hash   TEXT NOT NULL UNIQUE,
  prefix       TEXT NOT NULL DEFAULT '',
  last_used_at TEXT,
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

-- Box-wide settings (title, setup flag); everything else is personal.
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL DEFAULT ''
);

CREATE TABLE user_settings (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  value   TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (user_id, key)
);

CREATE TABLE cache (
  key        TEXT PRIMARY KEY,
  value      TEXT NOT NULL DEFAULT '',
  fetched_at TEXT NOT NULL
);



-- ---------- Pocket Map: everything below is per person ----------
-- Most of what the map shows lives in the other Pocket apps and is read
-- from them when the map opens; only your own spots, lines and saved views
-- are kept here. Coordinates are WGS84 degrees, distances metres.

-- A spot of your own: a pin with a name, a note and a list it belongs to.
-- source/source_ref say which app added it ('' = you).
CREATE TABLE spots (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name       TEXT NOT NULL DEFAULT '',
  note       TEXT NOT NULL DEFAULT '',
  kind       TEXT NOT NULL DEFAULT 'pin',     -- pin | home | work | food | coffee | view | nature | camp | parking | shop | culture | sport | star
  list       TEXT NOT NULL DEFAULT '',        -- '' or a list name ("Want to go", "Summer 2026")
  lat        REAL NOT NULL,
  lng        REAL NOT NULL,
  address    TEXT NOT NULL DEFAULT '',
  date       TEXT NOT NULL DEFAULT '',        -- the day you were there ('' = none)
  link_url   TEXT NOT NULL DEFAULT '',
  source     TEXT NOT NULL DEFAULT '',
  source_ref TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX spots_user ON spots(user_id, list, name);
CREATE UNIQUE INDEX spots_source ON spots(user_id, source, source_ref) WHERE source_ref <> '';

-- A line of your own: drawn on the map or brought from a file (GPX, KML,
-- TCX, GeoJSON). line is [[lat, lng], …], thinned to a few thousand points.
CREATE TABLE lines (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name       TEXT NOT NULL DEFAULT '',
  note       TEXT NOT NULL DEFAULT '',
  color      TEXT NOT NULL DEFAULT '',        -- '' = the map's colour for your lines
  list       TEXT NOT NULL DEFAULT '',
  line       TEXT NOT NULL DEFAULT '[]',
  distance_m REAL NOT NULL DEFAULT 0,
  date       TEXT NOT NULL DEFAULT '',
  source     TEXT NOT NULL DEFAULT '',
  source_ref TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX lines_user ON lines(user_id, list, name);
CREATE UNIQUE INDEX lines_source ON lines(user_id, source, source_ref) WHERE source_ref <> '';

-- A saved view: which layers, which time and where the map looks.
CREATE TABLE views (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name       TEXT NOT NULL DEFAULT '',
  layers     TEXT NOT NULL DEFAULT '[]',      -- layer keys that are on
  period     TEXT NOT NULL DEFAULT '30d',     -- today | 7d | 30d | 90d | year | all | custom
  date_from  TEXT NOT NULL DEFAULT '',
  date_to    TEXT NOT NULL DEFAULT '',
  lat        REAL,
  lng        REAL,
  zoom       INTEGER NOT NULL DEFAULT 0,      -- 0 = fit to what is shown
  position   INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX views_user ON views(user_id, position);
