-- 003_rbac.sql (Push 3 — Modul 6 RBAC)
--
-- Membuat tabel roles, permissions, role_permissions, mengisi seed
-- izin paten, memasang FK users.role -> roles(name), dan menyisipkan
-- akun seed administrator.
--
-- Password administrator TIDAK ditulis di repo. Hash bcrypt cost 12
-- dibuat lewat:
--   go run ./tools/hashpw "<password-admin>"
-- Lalu ganti placeholder <BCRYPT_HASH_COST_12> di bawah dengan hash
-- nyata SEBELUM migrasi ini dijalankan.

CREATE TABLE IF NOT EXISTS roles (
  name VARCHAR(20) PRIMARY KEY
);

INSERT INTO roles (name) VALUES
  ('admin'),
  ('mentor'),
  ('peserta')
ON CONFLICT (name) DO NOTHING;

CREATE TABLE IF NOT EXISTS permissions (
  id   SERIAL PRIMARY KEY,
  code VARCHAR(50) UNIQUE NOT NULL
);

INSERT INTO permissions (code) VALUES
  ('category:manage'),
  ('mentor:manage'),
  ('mentor:read'),
  ('enrollment:create'),
  ('enrollment:read-own'),
  ('enrollment:read-all'),
  ('enrollment:read-mentees'),
  ('quota:update-own'),
  ('notification:read-own')
ON CONFLICT (code) DO NOTHING;

CREATE TABLE IF NOT EXISTS role_permissions (
  role_name     VARCHAR(20) NOT NULL REFERENCES roles(name),
  permission_id INT         NOT NULL REFERENCES permissions(id),
  PRIMARY KEY (role_name, permission_id)
);

INSERT INTO role_permissions (role_name, permission_id)
SELECT v.role_name, p.id
FROM (VALUES
  ('admin',   'category:manage'),
  ('admin',   'mentor:manage'),
  ('admin',   'mentor:read'),
  ('admin',   'enrollment:read-all'),
  ('mentor',  'enrollment:read-mentees'),
  ('mentor',  'quota:update-own'),
  ('mentor',  'notification:read-own'),
  ('peserta', 'mentor:read'),
  ('peserta', 'enrollment:create'),
  ('peserta', 'enrollment:read-own'),
  ('peserta', 'notification:read-own')
) AS v(role_name, code)
JOIN permissions p ON p.code = v.code
ON CONFLICT DO NOTHING;

-- Pasang FK users.role -> roles(name). roles sudah terisi 3 nilai valid
-- dan default 'peserta' dari migrasi 002 cocok dengan salah satunya.
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'fk_users_role'
  ) THEN
    ALTER TABLE users
      ADD CONSTRAINT fk_users_role FOREIGN KEY (role) REFERENCES roles(name);
  END IF;
END$$;

-- Seed admin. Placeholder <BCRYPT_HASH_COST_12> WAJIB diganti lebih dulu.
INSERT INTO users (name, email, role, password_hash)
VALUES ('Administrator', 'admin@mentora.local', 'admin', '$2a$12$icaB0Qfgiu5d1oGH1pnbR.KjStTpCaJ73j/cQ7UKSuOMe6j5fH.1K') -- pw : AdminMentora123!
ON CONFLICT DO NOTHING;
