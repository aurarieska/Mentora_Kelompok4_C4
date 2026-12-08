BEGIN;

-- Apply directly after 008 on an existing legacy database, or after 009 if
-- 009 already ran. Never rely on the mapping previously produced by 009.
DO $$
BEGIN
  IF to_regclass('public.outbox') IS NULL THEN
    ALTER TABLE public.outbox_events RENAME TO outbox;
  END IF;
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'public' AND table_name = 'notifications' AND column_name = 'outbox_id'
  ) THEN
    ALTER TABLE public.notifications
      ADD COLUMN outbox_id BIGINT REFERENCES public.outbox(id),
      ADD COLUMN channel VARCHAR(20) NOT NULL DEFAULT 'email',
      ADD COLUMN sent_at TIMESTAMPTZ;
    ALTER TABLE public.notifications RENAME COLUMN title TO subject;
  END IF;
END
$$;

LOCK TABLE public.outbox, public.notifications IN ACCESS EXCLUSIVE MODE;

-- Keep source values outside the application schema before removing legacy fields.
CREATE SCHEMA IF NOT EXISTS mentora_legacy;
REVOKE ALL ON SCHEMA mentora_legacy FROM PUBLIC;
CREATE TABLE mentora_legacy.notification_migration_010 (
  source_table TEXT NOT NULL,
  source_id BIGINT NOT NULL,
  original_row JSONB NOT NULL,
  PRIMARY KEY (source_table, source_id)
);
INSERT INTO mentora_legacy.notification_migration_010
SELECT 'outbox', o.id, to_jsonb(o) FROM public.outbox o
UNION ALL
SELECT 'notifications', n.id, to_jsonb(n) FROM public.notifications n;

DO $$
DECLARE
  bad_id BIGINT;
BEGIN
  SELECT id INTO bad_id FROM public.outbox WHERE char_length(event_type) > 50 ORDER BY id LIMIT 1;
  IF FOUND THEN
    RAISE EXCEPTION 'migration 010: outbox % has event_type longer than 50 characters', bad_id;
  END IF;
END
$$;

UPDATE public.outbox
SET event_type = 'enrollment.created'
WHERE event_type = 'enrollment.confirmed';

CREATE TEMP TABLE notification_mapping ON COMMIT DROP AS
SELECT n.id AS notification_id, count(o.id) AS matches, min(o.id) AS outbox_id
FROM public.notifications n
LEFT JOIN public.enrollments e ON e.id = n.enrollment_id
LEFT JOIN public.mentors mentor ON mentor.id = e.mentor_id
LEFT JOIN public.outbox o
  ON o.aggregate_type = 'enrollment'
 AND o.aggregate_id = n.enrollment_id
 AND (NOT (o.payload ? 'enrollment_id') OR o.payload->>'enrollment_id' = n.enrollment_id::text)
 AND CASE WHEN n.event_type = 'mentor.mentee_assigned'
     THEN n.user_id::text = COALESCE(o.payload->>'mentor_user_id', mentor.user_id::text)
     ELSE n.user_id::text = COALESCE(o.payload->>'participant_id', e.participant_id::text)
 END
 AND o.event_type = CASE n.event_type
   WHEN 'enrollment.confirmed' THEN 'enrollment.created'
   WHEN 'enrollment.created' THEN 'enrollment.created'
   WHEN 'enrollment.redirected' THEN 'enrollment.redirected'
   WHEN 'mentor.mentee_assigned' THEN CASE e.redirected
     WHEN true THEN 'enrollment.redirected'
     WHEN false THEN 'enrollment.created'
   END
 END
GROUP BY n.id;

DO $$
DECLARE
  bad RECORD;
BEGIN
  SELECT * INTO bad FROM notification_mapping WHERE matches <> 1 ORDER BY notification_id LIMIT 1;
  IF FOUND THEN
    RAISE EXCEPTION 'migration 010: notification % has % matching outbox events (expected exactly one)',
      bad.notification_id, bad.matches;
  END IF;

  SELECT m.outbox_id, n.user_id INTO bad
  FROM notification_mapping m JOIN public.notifications n ON n.id = m.notification_id
  GROUP BY m.outbox_id, n.user_id HAVING count(*) > 1
  ORDER BY m.outbox_id, n.user_id LIMIT 1;
  IF FOUND THEN
    RAISE EXCEPTION 'migration 010: duplicate notifications for outbox % and user %', bad.outbox_id, bad.user_id;
  END IF;
END
$$;

-- Repoint all rows as one operation. Rebuild the unique constraint afterward
-- so a valid swap does not fail on the obsolete mapping from migration 009.
ALTER TABLE public.notifications DROP CONSTRAINT IF EXISTS uq_notifications_outbox_user;
UPDATE public.notifications n
SET outbox_id = m.outbox_id, sent_at = COALESCE(n.sent_at, n.created_at)
FROM notification_mapping m WHERE n.id = m.notification_id;

-- Old application payloads normally already include this field. Recover it
-- for historical rows that used only the legacy aggregate_id column.
UPDATE public.outbox
SET payload = jsonb_set(payload, '{enrollment_id}', to_jsonb(aggregate_id))
WHERE aggregate_type = 'enrollment' AND jsonb_typeof(payload) = 'object'
  AND NOT (payload ? 'enrollment_id');

ALTER TABLE public.notifications
  ALTER COLUMN outbox_id SET NOT NULL,
  ALTER COLUMN subject TYPE VARCHAR(200),
  ADD CONSTRAINT uq_notifications_outbox_user UNIQUE (outbox_id, user_id),
  DROP COLUMN enrollment_id,
  DROP COLUMN event_type,
  DROP COLUMN idempotency_key,
  DROP COLUMN read_at;

ALTER TABLE public.outbox
  ALTER COLUMN event_type TYPE VARCHAR(50),
  DROP COLUMN aggregate_type,
  DROP COLUMN aggregate_id,
  DROP COLUMN status,
  DROP COLUMN attempts,
  DROP COLUMN last_error,
  DROP COLUMN available_at;

ALTER TABLE public.outbox RENAME CONSTRAINT outbox_events_pkey TO outbox_pkey;
ALTER SEQUENCE public.outbox_events_id_seq RENAME TO outbox_id_seq;

CREATE INDEX IF NOT EXISTS idx_outbox_unpublished ON public.outbox (id) WHERE published_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_notifications_user ON public.notifications (user_id, id DESC);
DROP INDEX IF EXISTS public.idx_notifications_user_created;

COMMIT;
