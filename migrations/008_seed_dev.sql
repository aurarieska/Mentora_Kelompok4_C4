-- HANYA untuk dev/test (jangan dipakai di produksi)
-- Password semua akun seed: "DevSeed123!"

INSERT INTO categories (name, description) VALUES
  ('UI/UX Design',    'Lomba desain antarmuka dan pengalaman pengguna'),
  ('Web Development', 'Lomba pengembangan aplikasi web')
ON CONFLICT DO NOTHING;

INSERT INTO users (name, email, role, password_hash) VALUES
  ('Mentor Rina', 'rina@mentora.test', 'mentor', '$2a$12$Z3LtTUAUnoy8fGRxEE6r0OBzDApESFIN6Lx5OkX4z3Sa0heV9wjyi'),
  ('Mentor Budi', 'budi@mentora.test', 'mentor', '$2a$12$Z3LtTUAUnoy8fGRxEE6r0OBzDApESFIN6Lx5OkX4z3Sa0heV9wjyi'),
  ('Mentor Sari', 'sari@mentora.test', 'mentor', '$2a$12$Z3LtTUAUnoy8fGRxEE6r0OBzDApESFIN6Lx5OkX4z3Sa0heV9wjyi')
ON CONFLICT DO NOTHING;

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

INSERT INTO users (name, email, role, password_hash)
SELECT 'Peserta ' || LPAD(i::text, 3, '0'),
       'peserta'  || LPAD(i::text, 3, '0') || '@mentora.test',
       'peserta',
       '$2a$12$Z3LtTUAUnoy8fGRxEE6r0OBzDApESFIN6Lx5OkX4z3Sa0heV9wjyi'
FROM generate_series(1, 60) AS i
ON CONFLICT DO NOTHING;
