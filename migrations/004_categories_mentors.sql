CREATE TABLE categories (
  id          SERIAL PRIMARY KEY,
  name        VARCHAR(100) NOT NULL,
  description TEXT         NOT NULL DEFAULT '',
  created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX idx_categories_name ON categories (LOWER(name));

CREATE TABLE mentors (
  id             SERIAL PRIMARY KEY,
  user_id        INT         NOT NULL UNIQUE REFERENCES users(id) ON DELETE RESTRICT,
  category_id    INT         NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
  bio            TEXT        NOT NULL DEFAULT '',
  quota          INT         NOT NULL DEFAULT 10 CHECK (quota > 0 AND quota <= 10),
  enrolled_count INT         NOT NULL DEFAULT 0  CHECK (enrolled_count >= 0),
  version        INT         NOT NULL DEFAULT 1,
  is_active      BOOLEAN     NOT NULL DEFAULT true,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT chk_mentors_enrolled_le_quota CHECK (enrolled_count <= quota),
  CONSTRAINT uq_mentors_id_category UNIQUE (id, category_id)
);
CREATE INDEX idx_mentors_category_active ON mentors (category_id) WHERE is_active;
