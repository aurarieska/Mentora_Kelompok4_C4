CREATE INDEX IF NOT EXISTS idx_mentors_cursor     ON mentors     (category_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_enrollments_cursor ON enrollments (created_at DESC, id DESC);
