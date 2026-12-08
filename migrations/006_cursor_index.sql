CREATE INDEX idx_mentors_cursor     ON mentors     (category_id, created_at DESC, id DESC);
CREATE INDEX idx_enrollments_cursor ON enrollments (created_at DESC, id DESC);
