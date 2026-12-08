BEGIN;

ALTER TABLE outbox_events RENAME TO outbox;
UPDATE outbox SET event_type = 'enrollment.created' WHERE event_type = 'enrollment.confirmed';
CREATE INDEX idx_outbox_unpublished ON outbox (id) WHERE published_at IS NULL;

ALTER TABLE notifications
  ADD COLUMN outbox_id BIGINT REFERENCES outbox(id),
  ADD COLUMN channel VARCHAR(20) NOT NULL DEFAULT 'email',
  ADD COLUMN sent_at TIMESTAMPTZ;
ALTER TABLE notifications RENAME COLUMN title TO subject;
ALTER TABLE notifications ALTER COLUMN subject TYPE VARCHAR(200);

UPDATE notifications n
SET outbox_id = (
  SELECT o.id FROM outbox o
  WHERE o.aggregate_type = 'enrollment' AND o.aggregate_id = n.enrollment_id
  ORDER BY o.id LIMIT 1
),
sent_at = n.created_at;

-- Constraints validate the backfill before taking effect. On unmapped historical
-- data, the transaction fails and leaves the original tables intact.
ALTER TABLE notifications
  ALTER COLUMN outbox_id SET NOT NULL,
  ADD CONSTRAINT uq_notifications_outbox_user UNIQUE (outbox_id, user_id),
  DROP CONSTRAINT notifications_enrollment_id_fkey;
CREATE INDEX idx_notifications_user ON notifications (user_id, id DESC);

COMMIT;
