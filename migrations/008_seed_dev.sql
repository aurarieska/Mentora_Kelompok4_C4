-- 008_seed_dev.sql — HANYA dev/test (dimount ke docker-entrypoint-initdb.d).
-- Hapus/pindahkan file ini untuk environment produksi

-- 2 kategori lomba
INSERT INTO categories (name, description) VALUES
  ('UI/UX Design',     'Lomba desain antarmuka dan pengalaman pengguna'),
  ('Web Development',  'Lomba pengembangan aplikasi web')
ON CONFLICT DO NOTHING;

-- 3 akun mentor (role=mentor)
INSERT INTO users (name, email, role, password_hash) VALUES
  ('Mentor Rina', 'rina@mentora.test', 'mentor', '$2a$12$owNt3aDVEQj2IO/vVHB4HOP4pGgynIhCoU7cBFvaqJ0LAJxceFe4e'), -- RinaMentor123
  ('Mentor Budi', 'budi@mentora.test', 'mentor', '$2a$12$Jb7Kft0mS2J4rUDu1VvCP.eEOBpJFNEOCslWYSgpyxUXnlFPFRHAa'), -- BudiMentor123
  ('Mentor Sari', 'sari@mentora.test', 'mentor', '$2a$12$rZl2jCdOARKWj4w5vJzO6O6B1y7FNxBVYxQ2BUUrZK6073LGDfM2W') -- SariMentor123
ON CONFLICT DO NOTHING;

-- 3 profil mentor (quota 10, enrolled_count 0, version 1, is_active true)
-- Distribusi: Rina & Budi di UI/UX (uji skenario pengalihan),
--            Sari di Web Development (uji NO_MENTOR_AVAILABLE saat Sari nonaktif)
INSERT INTO mentors (user_id, category_id, bio, quota, enrolled_count, version, is_active)
SELECT u.id, c.id, v.bio, 10, 0, 1, true
FROM (VALUES
  ('rina@mentora.test', 'UI/UX Design',    'Spesialis riset pengguna dan desain UI'),
  ('budi@mentora.test', 'UI/UX Design',    'Spesialis prototyping dan usability testing'),
  ('sari@mentora.test', 'Web Development', 'Spesialis backend Go dan arsitektur layanan')
) AS v(email, category, bio)
JOIN users u      ON u.email = v.email
JOIN categories c ON LOWER(c.name) = LOWER(v.category)
ON CONFLICT DO NOTHING;

-- 60 akun peserta uji (peserta001@mentora.test .. peserta060@mentora.test)
-- Cukup untuk uji race condition rebutan kuota (sampai 50+ goroutine paralel)
INSERT INTO users (name, email, role, password_hash)
SELECT 'Peserta ' || LPAD(i::text, 3, '0'),
       'peserta'  || LPAD(i::text, 3, '0') || '@mentora.test',
       'peserta',
       '$2a$12$6bh9zz1xqOpsJWCGBaY5m.0eJ4e28FfHCTPBiy03xHFekNOOXcyAe'
FROM generate_series(1, 60) AS i
ON CONFLICT DO NOTHING;
