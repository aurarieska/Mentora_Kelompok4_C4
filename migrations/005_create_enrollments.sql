CREATE TABLE IF NOT EXISTS enrollments (
  id                  SERIAL PRIMARY KEY,
  participant_id      INT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  category_id         INT NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
  mentor_id           INT NOT NULL,
  requested_mentor_id INT NOT NULL REFERENCES mentors(id) ON DELETE RESTRICT,
  redirected          BOOLEAN GENERATED ALWAYS AS (mentor_id <> requested_mentor_id) STORED,
  created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT uq_enrollments_participant_category UNIQUE (participant_id, category_id),
  CONSTRAINT fk_enrollments_mentor_category FOREIGN KEY (mentor_id, category_id)
    REFERENCES mentors (id, category_id) ON DELETE RESTRICT
);
CREATE INDEX IF NOT EXISTS idx_enrollments_mentor ON enrollments (mentor_id, created_at DESC, id DESC);
