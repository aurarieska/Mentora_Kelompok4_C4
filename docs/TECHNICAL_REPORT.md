# Laporan Teknis Implementasi Backend Mentora

## BAB I — PENDAHULUAN

Mentora menyediakan REST API pemilihan mentor lomba dan mengelola kategori, kuota mentor, alokasi peserta, dan pemberitahuan hasil pendaftaran. Masalah utama adalah mempertahankan batas kuota saat request bersamaan, memberi alternatif bila mentor pilihan penuh, dan menjaga hasil pendaftaran ketika pengiriman email tertunda.

Tujuan audit ini adalah memeriksa backend Push 1–12 terhadap SRS, menguji ulang kasus yang berisiko, dan mencatat langkah deployment dan verifikasi yang dapat diulang. Cakupan meliputi API, PostgreSQL, Redis, worker, Docker, migrasi, dan pengujian. Pengujian memakai database sementara. Aplikasi mengirim melalui LogMailer dalam lingkungan ini.

## BAB II — ANALISIS KEBUTUHAN SISTEM

Peserta memilih kategori dan mentor, mendaftar satu kali per kategori, melihat enrollment sendiri, serta membaca notifikasi sendiri. Mentor melihat profil dan daftar peserta bimbingannya, mengubah kuota dengan versi, dan membaca notifikasi sendiri. Admin mengelola kategori dan akun mentor, serta membaca atau mengekspor enrollment.

| Permission | Admin | Mentor | Peserta |
|---|---|---|---|
| `category:manage` | Ya | — | — |
| `mentor:manage` | Ya | — | — |
| `mentor:read` | Ya | — | Ya |
| `enrollment:create` | — | — | Ya |
| `enrollment:read-own` | — | — | Ya |
| `enrollment:read-all` | Ya | — | — |
| `enrollment:read-mentees` | — | Ya | — |
| `quota:update-own` | — | Ya | — |
| `notification:read-own` | — | Ya | Ya |

Akun terautentikasi dengan izin `mentor:read` dapat membaca kategori. Pemeriksaan izin memuat role dan permission tersimpan. Profil mentor memetakan identitas token ke profil sendiri. Urutan kandidat harus deterministik, pendaftaran dan pencatatan event harus atomik, perubahan kuota memakai optimistic locking, dan pembacaan daftar memakai pagination sesuai kontrak. Sistem juga memerlukan batas rate login, format error yang konsisten, health check kedua dependency, log, timeout, dan shutdown teratur.

## BAB III — TECHNOLOGY STACK DAN ARSITEKTUR

| Komponen | Teknologi dan peran |
|---|---|
| API | Go 1.26, Fiber 2.52.12, validasi DTO |
| Data | PostgreSQL 16, pgx 5.9.1 dan pgxpool |
| Cache dan antrean | Redis 7.4 dan Asynq 0.25.1 |
| Autentikasi | JWT v5.4.0, bcrypt biaya 12, refresh token acak |
| Dokumentasi, packaging, pengujian | Swagger 2.0, Docker dan Docker Compose, Go testing dan race detector Linux |
| Library pendukung | go-playground/validator v10.30.6, go-redis v9.7.0, godotenv v1.5.1, lumberjack v2.2.1 |

Router menghubungkan middleware dan handler service. Service mengelola keputusan bisnis dan batas transaksi melalui antarmuka. Repository menjalankan SQL parameterized. Entity dan DTO memberi bentuk data dan kontrak. Background relay membaca outbox setelah commit. Worker mengolah pesan Asynq dan menulis notifikasi melalui repository.

```mermaid
flowchart LR
    Client[Klien] --> Route[Router Fiber]
    Route --> Auth[Middleware dan RBAC]
    Auth --> Service[Handler dan service]
    Service --> Repo[Repository dan transaksi]
    Repo --> PG[(PostgreSQL)]
    Auth --> Redis[(Redis dan antrean Asynq)]
    PG --> Outbox[(Tabel outbox)]
    Outbox --> Relay[Outbox relay]
    Relay --> Redis
    Redis --> Worker[Worker Asynq]
    Worker --> Repo
    Worker --> Mail[LogMailer]
```

## BAB IV — DATABASE DESIGN

ERD menunjukkan schema operasional sesudah migrasi 010. Migrasi 010 membuat tabel arsip data historis. Arsip terbatas pada skema `mentora_legacy`. Tabel `notification_migration_010` menyimpan `source_table` (`TEXT`), `source_id` (`BIGINT`), dan `original_row` (`JSONB`), seluruhnya `NOT NULL`. Primary key mencakup `(source_table, source_id)`.

```mermaid
erDiagram
    ROLES ||--o{ USERS : assigns
    ROLES ||--o{ ROLE_PERMISSIONS : includes
    PERMISSIONS ||--o{ ROLE_PERMISSIONS : grants
    USERS ||--o{ REFRESH_TOKENS : owns
    USERS ||--o| MENTORS : profiles
    CATEGORIES ||--o{ MENTORS : contains
    USERS ||--o{ ENROLLMENTS : participates
    CATEGORIES ||--o{ ENROLLMENTS : classifies
    MENTORS ||--o{ ENROLLMENTS : assigned
    MENTORS ||--o{ ENROLLMENTS : requested
    USERS ||--o{ NOTIFICATIONS : receives
    OUTBOX ||--o{ NOTIFICATIONS : produces
    USERS {
        int id PK
        string role FK
        string email
    }
    MENTORS {
        int id PK
        int user_id FK
        int category_id FK
        int quota
        int enrolled_count
        int version
    }
    ENROLLMENTS {
        int id PK
        int participant_id FK
        int category_id FK
        int mentor_id FK
        int requested_mentor_id FK
        boolean redirected
    }
    NOTIFICATIONS {
        bigint id PK
        bigint outbox_id FK
        int user_id FK
        datetime sent_at
    }
```

### Data dictionary

Nilai kolom berasal dari katalog PostgreSQL hasil migrasi 001–010. Nilai ekspresi `redirected` dihitung dan disimpan oleh PostgreSQL.

| Tabel | Kolom | Tipe | Dapat NULL | Default atau ekspresi | Arti |
|---|---|---|---|---|---|
| categories | id | integer | Tidak | `nextval('categories_id_seq'::regclass)` | Identitas baris |
| categories | name | character varying(100) | Tidak | — | Nama tampilan atau kode role |
| categories | description | text | Tidak | `''::text` | Deskripsi kategori |
| categories | created_at | timestamp with time zone | Tidak | `now()` | Waktu pembuatan |
| categories | updated_at | timestamp with time zone | Tidak | `now()` | Waktu perubahan |
| enrollments | id | integer | Tidak | `nextval('enrollments_id_seq'::regclass)` | Identitas baris |
| enrollments | participant_id | integer | Tidak | — | Akun peserta |
| enrollments | category_id | integer | Tidak | — | Kategori relasi |
| enrollments | mentor_id | integer | Tidak | — | Mentor yang ditetapkan |
| enrollments | requested_mentor_id | integer | Tidak | — | Mentor pilihan peserta |
| enrollments | redirected | boolean | Ya | `(mentor_id <> requested_mentor_id)` | Kolom generated untuk pengalihan |
| enrollments | created_at | timestamp with time zone | Tidak | `now()` | Waktu pembuatan |
| mentors | id | integer | Tidak | `nextval('mentors_id_seq'::regclass)` | Identitas baris |
| mentors | user_id | integer | Tidak | — | Akun terkait |
| mentors | category_id | integer | Tidak | — | Kategori relasi |
| mentors | bio | text | Tidak | `''::text` | Profil singkat mentor |
| mentors | quota | integer | Tidak | `10` | Kapasitas mentor |
| mentors | enrolled_count | integer | Tidak | `0` | Jumlah peserta terdaftar |
| mentors | version | integer | Tidak | `1` | Versi perubahan kuota |
| mentors | is_active | boolean | Tidak | `true` | Status aktif |
| mentors | created_at | timestamp with time zone | Tidak | `now()` | Waktu pembuatan |
| mentors | updated_at | timestamp with time zone | Tidak | `now()` | Waktu perubahan |
| notifications | id | bigint | Tidak | `nextval('notifications_id_seq'::regclass)` | Identitas baris |
| notifications | user_id | integer | Tidak | — | Akun terkait |
| notifications | subject | character varying(200) | Tidak | — | Subjek notifikasi |
| notifications | body | text | Tidak | — | Pesan notifikasi |
| notifications | created_at | timestamp with time zone | Tidak | `now()` | Waktu pembuatan |
| notifications | outbox_id | bigint | Tidak | — | Event asal |
| notifications | channel | character varying(20) | Tidak | `'email'::character varying` | Kanal pengiriman |
| notifications | sent_at | timestamp with time zone | Ya | — | Waktu berhasil dikirim |
| outbox | id | bigint | Tidak | `nextval('outbox_id_seq'::regclass)` | Identitas baris |
| outbox | event_type | character varying(50) | Tidak | — | Tipe event |
| outbox | payload | jsonb | Tidak | — | Data event |
| outbox | published_at | timestamp with time zone | Ya | — | Waktu masuk antrean |
| outbox | created_at | timestamp with time zone | Tidak | `now()` | Waktu pembuatan |
| permissions | id | integer | Tidak | `nextval('permissions_id_seq'::regclass)` | Identitas baris |
| permissions | code | character varying(50) | Tidak | — | Kode izin |
| refresh_tokens | id | integer | Tidak | `nextval('refresh_tokens_id_seq'::regclass)` | Identitas baris |
| refresh_tokens | user_id | integer | Tidak | — | Akun terkait |
| refresh_tokens | token_hash | character varying(64) | Tidak | — | SHA-256 refresh token |
| refresh_tokens | expires_at | timestamp with time zone | Tidak | — | Batas masa berlaku |
| refresh_tokens | revoked | boolean | Tidak | `false` | Status pencabutan |
| refresh_tokens | created_at | timestamp with time zone | Tidak | `now()` | Waktu pembuatan |
| role_permissions | role_name | character varying(20) | Tidak | — | Role penerima izin |
| role_permissions | permission_id | integer | Tidak | — | Izin yang diberikan |
| roles | name | character varying(20) | Tidak | — | Nama tampilan atau kode role |
| users | id | integer | Tidak | `nextval('users_id_seq'::regclass)` | Identitas baris |
| users | name | character varying(100) | Tidak | — | Nama tampilan atau kode role |
| users | email | character varying(100) | Tidak | — | Alamat login |
| users | created_at | timestamp with time zone | Tidak | `now()` | Waktu pembuatan |
| users | updated_at | timestamp with time zone | Tidak | `now()` | Waktu perubahan |
| users | role | character varying(20) | Tidak | `'peserta'::character varying` | Peran akun |
| users | password_hash | character varying(255) | Tidak | `''::character varying` | Hash bcrypt |
| users | is_active | boolean | Tidak | `true` | Status aktif |

### Constraint dan indeks

| Jenis | Tabel | Nama | Definisi PostgreSQL |
|---|---|---|---|
| Constraint | categories | `categories_pkey` | `PRIMARY KEY (id)` |
| Constraint | enrollments | `enrollments_category_id_fkey` | `FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE RESTRICT` |
| Constraint | enrollments | `enrollments_participant_id_fkey` | `FOREIGN KEY (participant_id) REFERENCES users(id) ON DELETE RESTRICT` |
| Constraint | enrollments | `enrollments_pkey` | `PRIMARY KEY (id)` |
| Constraint | enrollments | `enrollments_requested_mentor_id_fkey` | `FOREIGN KEY (requested_mentor_id) REFERENCES mentors(id) ON DELETE RESTRICT` |
| Constraint | enrollments | `fk_enrollments_mentor_category` | `FOREIGN KEY (mentor_id, category_id) REFERENCES mentors(id, category_id) ON DELETE RESTRICT` |
| Constraint | enrollments | `uq_enrollments_participant_category` | `UNIQUE (participant_id, category_id)` |
| Constraint | mentors | `chk_mentors_enrolled_le_quota` | `CHECK ((enrolled_count <= quota))` |
| Constraint | mentors | `mentors_category_id_fkey` | `FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE RESTRICT` |
| Constraint | mentors | `mentors_enrolled_count_check` | `CHECK ((enrolled_count >= 0))` |
| Constraint | mentors | `mentors_pkey` | `PRIMARY KEY (id)` |
| Constraint | mentors | `mentors_quota_check` | `CHECK (((quota > 0) AND (quota <= 10)))` |
| Constraint | mentors | `mentors_user_id_fkey` | `FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE RESTRICT` |
| Constraint | mentors | `mentors_user_id_key` | `UNIQUE (user_id)` |
| Constraint | mentors | `uq_mentors_id_category` | `UNIQUE (id, category_id)` |
| Constraint | notifications | `notifications_outbox_id_fkey` | `FOREIGN KEY (outbox_id) REFERENCES outbox(id)` |
| Constraint | notifications | `notifications_pkey` | `PRIMARY KEY (id)` |
| Constraint | notifications | `notifications_user_id_fkey` | `FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE` |
| Constraint | notifications | `uq_notifications_outbox_user` | `UNIQUE (outbox_id, user_id)` |
| Constraint | outbox | `outbox_pkey` | `PRIMARY KEY (id)` |
| Constraint | permissions | `permissions_code_key` | `UNIQUE (code)` |
| Constraint | permissions | `permissions_pkey` | `PRIMARY KEY (id)` |
| Constraint | refresh_tokens | `refresh_tokens_pkey` | `PRIMARY KEY (id)` |
| Constraint | refresh_tokens | `refresh_tokens_user_id_fkey` | `FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE` |
| Constraint | role_permissions | `role_permissions_permission_id_fkey` | `FOREIGN KEY (permission_id) REFERENCES permissions(id)` |
| Constraint | role_permissions | `role_permissions_pkey` | `PRIMARY KEY (role_name, permission_id)` |
| Constraint | role_permissions | `role_permissions_role_name_fkey` | `FOREIGN KEY (role_name) REFERENCES roles(name)` |
| Constraint | roles | `roles_pkey` | `PRIMARY KEY (name)` |
| Constraint | users | `fk_users_role` | `FOREIGN KEY (role) REFERENCES roles(name)` |
| Constraint | users | `users_pkey` | `PRIMARY KEY (id)` |
| Indeks | categories | `idx_categories_name` | `CREATE UNIQUE INDEX idx_categories_name ON public.categories USING btree (lower((name)::text))` |
| Indeks | enrollments | `idx_enrollments_cursor` | `CREATE INDEX idx_enrollments_cursor ON public.enrollments USING btree (created_at DESC, id DESC)` |
| Indeks | enrollments | `idx_enrollments_mentor` | `CREATE INDEX idx_enrollments_mentor ON public.enrollments USING btree (mentor_id, created_at DESC, id DESC)` |
| Indeks | enrollments | `uq_enrollments_participant_category` | `CREATE UNIQUE INDEX uq_enrollments_participant_category ON public.enrollments USING btree (participant_id, category_id)` |
| Indeks | mentors | `idx_mentors_category_active` | `CREATE INDEX idx_mentors_category_active ON public.mentors USING btree (category_id) WHERE is_active` |
| Indeks | mentors | `idx_mentors_cursor` | `CREATE INDEX idx_mentors_cursor ON public.mentors USING btree (category_id, created_at DESC, id DESC)` |
| Indeks | mentors | `mentors_user_id_key` | `CREATE UNIQUE INDEX mentors_user_id_key ON public.mentors USING btree (user_id)` |
| Indeks | mentors | `uq_mentors_id_category` | `CREATE UNIQUE INDEX uq_mentors_id_category ON public.mentors USING btree (id, category_id)` |
| Indeks | notifications | `idx_notifications_user` | `CREATE INDEX idx_notifications_user ON public.notifications USING btree (user_id, id DESC)` |
| Indeks | notifications | `uq_notifications_outbox_user` | `CREATE UNIQUE INDEX uq_notifications_outbox_user ON public.notifications USING btree (outbox_id, user_id)` |
| Indeks | outbox | `idx_outbox_unpublished` | `CREATE INDEX idx_outbox_unpublished ON public.outbox USING btree (id) WHERE (published_at IS NULL)` |
| Indeks | refresh_tokens | `idx_refresh_tokens_hash` | `CREATE INDEX idx_refresh_tokens_hash ON public.refresh_tokens USING btree (token_hash) WHERE (NOT revoked)` |
| Indeks | users | `idx_users_email` | `CREATE UNIQUE INDEX idx_users_email ON public.users USING btree (lower((email)::text))` |

### Urutan migrasi

| Nomor | Peran |
|---|---|
| 001 | Tabel users, email unik case-insensitive, timestamp |
| 002 | Kolom autentikasi dan refresh token |
| 003 | Role, permission, relasi dan seed admin historis |
| 004 | Kategori, mentor dan batas kuota |
| 005 | Enrollment, referensi mentor dan kategori, satu peserta per kategori |
| 006 | Indeks keyset untuk daftar |
| 007 | Schema historis outbox dan notifikasi |
| 008 | Seed data lokal opsional |
| 009 | Rekonsiliasi struktur dan referensi historis |
| 010 | Schema kanonis outbox dan notifications serta resolusi aman data lama |

Pada volume kosong, entrypoint PostgreSQL menjalankan skrip yang dipasang melalui `/docker-entrypoint-initdb.d`. Untuk upgrade, buat backup dan periksa riwayat migrasi pada salinan. Jalankan 010 langsung setelah 008 pada database legacy atau setelah 009 jika 009 pernah berhasil dijalankan. Compose menjalankan skrip inisialisasi ketika volume database baru dibuat. Upgrade volume existing dijalankan terpisah dengan `psql -X -v ON_ERROR_STOP=1`. Validasi hasil meliputi referensi event, jumlah baris dan metadata historis, serta operasi insert dan claim. Kandidat pencocokan ambigu atau notifikasi yatim menyebabkan kegagalan transaksional. Operator harus menyelesaikan relasi berdasarkan bukti data sebelum mencoba kembali. Audit menguji lima keadaan tersebut memakai fixture PostgreSQL.

## BAB V — IMPLEMENTASI DAN ALUR BISNIS

### Registrasi, login, refresh, logout, dan profil

Registrasi memvalidasi input, menormalisasi email, dan membuat peserta dengan password bcrypt. Login memeriksa email dan password, memakai dummy hash untuk akun yang tidak ditemukan, dan membatasi percobaan melalui Redis. Access JWT memberikan identitas untuk request berikutnya. Refresh token disimpan sebagai hash dan dirotasi dalam transaksi. Logout mencabut refresh token. Profil memakai subjek access token.

```mermaid
flowchart TD
    Start[Request auth] --> Mode{Operasi}
    Mode -->|Register| Validate[Validasi DTO dan bcrypt]
    Validate --> Participant[Buat akun peserta]
    Mode -->|Login| Rate[Periksa rate limit Redis]
    Rate --> Compare[Bandingkan bcrypt]
    Compare --> Issue[Terbitkan access dan refresh token]
    Mode -->|Refresh| Rotate[Validasi dan rotasi refresh token]
    Rotate --> Issue
    Mode -->|Logout| Revoke[Cabut refresh token]
    Mode -->|Me| Identity[Ambil profil dari identitas token]
```

### RBAC, kategori, profil mentor, dan admin mentor

Izin tegas melindungi route. Kategori mendukung daftar dan detail bagi admin dan peserta dengan izin `mentor:read`. Mutasi kategori memerlukan `category:manage`. Admin membuat akun dan profil mentor dalam satu transaksi. Perubahan kategori mentor diperiksa terhadap jumlah peserta, termasuk bila mutasi admin bertabrakan dengan enrollment. Penghapusan mentor menjaga FK enrollment. Profil mentor dan daftar peserta bimbingan dibatasi ke mentor yang berasal dari akun peminta.

### Kuota dan optimistic locking

```mermaid
flowchart TD
    Input[PATCH kuota] --> Key[Validasi role dan permission]
    Key --> Bounds{Rentang satu sampai sepuluh}
    Bounds -->|Tidak| Invalid[422 VALIDATION_ERROR]
    Bounds -->|Ya| Record{Profil mentor ditemukan}
    Record -->|Tidak| Missing[404 MENTOR_NOT_FOUND]
    Record -->|Ya| Owner{Pemilik profil}
    Owner -->|Tidak| Denied[403 NOT_OWNER]
    Owner -->|Ya| Atomic[UPDATE dengan predikat versi dan jumlah peserta]
    Atomic -->|Berhasil| OK[200 dengan versi bertambah]
    Atomic -->|Versi usang| Stale[409 VERSION_CONFLICT]
    Atomic -->|Kuota kurang| Low[409 QUOTA_BELOW_CURRENT]
```

### Enrollment, fallback, redirect, dan concurrency

Service mengunci peserta dalam transaksi, memeriksa kategori dan duplikasi, kemudian mencoba mentor yang aktif sesuai kategori. Increment memakai syarat kapasitas pada SQL. Bila mentor pilihan penuh, kandidat diurutkan dari sisa kuota terbesar. Jika seri, ID terkecil dulu. Setiap increment menguji batas lagi ketika row telah terkunci. Jika kapasitas habis, transaksi menghasilkan konflik dan tidak mencatat enrollment atau event. SQLSTATE yang dapat dicoba ulang tetap tersedia di rangkaian error transaksi.

```mermaid
flowchart TD
    Link[Kunci akun peserta] --> Category{Kategori tersedia}
    Category -->|Tidak| NotFound[404 CATEGORY_NOT_FOUND]
    Category -->|Ya| Dup{Pendaftaran sudah ada}
    Dup -->|Ya| Conflict[409 ALREADY_ENROLLED_IN_CATEGORY]
    Dup -->|Tidak| Active{Ada mentor aktif dalam kategori}
    Active -->|Tidak| None[409 NO_MENTOR_AVAILABLE]
    Active -->|Ya| Chosen{Mentor pilihan valid dan aktif}
    Chosen -->|Tidak| Invalid[404 MENTOR_NOT_FOUND]
    Chosen -->|Ya| Try[Increment mentor pilihan secara atomik]
    Try -->|Berhasil| Save[Simpan enrollment dan outbox]
    Try -->|Penuh| Candidates[Urutkan fallback berdasarkan sisa kuota lalu ID]
    Candidates --> Has{Masih ada kandidat}
    Has -->|Tidak| Full[409 CATEGORY_FULL]
    Has -->|Ya| Next[Coba increment kandidat]
    Next -->|Berhasil| Save
    Next -->|Penuh| Has
    Save --> Commit[Commit lalu 201]
```

```mermaid
sequenceDiagram
    participant P as Peserta
    participant A as API enrollment
    participant D as PostgreSQL
    P->>A: POST enrollments
    A->>D: Mulai transaksi dan kunci akun peserta
    A->>D: Validasi kategori mentor dan duplikasi
    A->>D: Increment kapasitas dengan predikat
    alt Kapasitas tersedia
        A->>D: Insert enrollment dan event
        A->>D: Commit
        A-->>P: 201
    else Seluruh kapasitas habis
        A->>D: Rollback
        A-->>P: 409 CATEGORY_FULL
    end
```

```mermaid
flowchart LR
    A[Mentor pilihan penuh] --> B[Ambil kandidat aktif dalam kategori]
    B --> C[Sisa kuota menurun lalu ID menaik]
    C --> D{Kandidat memperoleh slot}
    D -->|Ya| E[Simpan mentor pilihan dan mentor aktual]
    E --> F[Peserta menerima nama kedua mentor di notifikasi]
    D -->|Tidak ada slot| G[409 CATEGORY_FULL]
```

### Pagination, daftar enrollment dan CSV

Cursor daftar menggunakan urutan stabil dan menyediakan `next_cursor` bila halaman berikutnya tersedia. Filter mentor diterapkan sebelum batas halaman. Peserta melihat enrollment sendiri dan mentor melihat daftar bimbingannya. Admin melihat seluruh enrollment dengan filter yang didukung. Daftar mentor dalam kategori menyediakan CSV melalui `Accept: text/csv`. Format error bersama menjaga HTTP status, kode, pesan, serta detail validasi ketika tersedia.

### Outbox, worker, dan notifikasi

Enrollment dan event dicatat dalam satu commit. Relay mengirim event yang belum dipublikasikan dan menandai waktu publikasi setelah enqueue. Worker memproses penerima peserta serta mentor aktual. Klaim unik pada pasangan event/pengguna membuat replay yang sudah selesai aman. Galat mail sementara dikembalikan kepada Asynq untuk retry. Jalur ini memakai LogMailer.

```mermaid
sequenceDiagram
    participant R as Outbox relay
    participant D as PostgreSQL
    participant Q as Redis Asynq
    participant W as Worker
    participant L as LogMailer
    R->>D: Baca outbox belum terbit
    R->>Q: Enqueue event
    R->>D: Tandai published_at
    Q->>W: Antar tugas
    loop Peserta dan mentor aktual
        W->>D: Mulai transaksi dan claim event pengguna
        alt Claim berhasil
            W->>L: Kirim notifikasi
            alt Berhasil
                W->>D: Isi sent_at dan commit
            else Galat sementara
                W->>D: Rollback
                W-->>Q: Minta retry
            end
        else Sudah diklaim
            W->>D: Selesaikan replay
        end
    end
```

### Health, Swagger, dan lifecycle

Health membedakan kegagalan PostgreSQL dan Redis dengan kode `DB_DOWN` dan `REDIS_DOWN`. Swagger tersedia melalui flag konfigurasi. Docker menjalankan API dan worker secara terpisah menggunakan image yang sama. Saat penghentian, worker menunggu pekerjaan yang sedang aktif sesuai konfigurasi dan koneksi ditutup.

```mermaid
flowchart LR
    Client[Klien HTTP] --> API[Service API]
    Migrate[Inisialisasi SQL pada volume baru] --> PG[(PostgreSQL)]
    PG --> API
    PG --> Worker[Service worker]
    Redis[(Redis AOF)] --> API
    Redis --> Worker
    Worker --> Mail[LogMailer]
```

## BAB VI — DOKUMENTASI API

| No | Method | Endpoint | Permission | Deskripsi | HTTP status |
|---:|---|---|---|---|---:|
| 1 | GET | `/api/v1/health` | Publik | Status PostgreSQL dan Redis | 200, 503 |
| 2 | POST | `/api/v1/auth/register` | Publik | Registrasi peserta | 201, 409, 422, 400 |
| 3 | POST | `/api/v1/auth/login` | Publik | Terbitkan pasangan token | 200, 401, 429, 422, 400 |
| 4 | POST | `/api/v1/auth/refresh` | Publik | Rotasi refresh token | 200, 401, 422, 400 |
| 5 | POST | `/api/v1/auth/logout` | Akun terautentikasi | Cabut refresh token milik sendiri | 204, 401, 422, 400 |
| 6 | GET | `/api/v1/auth/me` | Akun terautentikasi | Profil pengguna login | 200, 401 |
| 7 | GET | `/api/v1/categories` | mentor:read | Daftar kategori | 200 |
| 8 | GET | `/api/v1/categories/:id` | mentor:read | Detail kategori | 200, 404 |
| 9 | POST | `/api/v1/categories` | category:manage | Tambah kategori lomba | 201, 409, 422, 400 |
| 10 | PUT | `/api/v1/categories/:id` | category:manage | Perbarui kategori | 200, 404, 409, 422, 400 |
| 11 | DELETE | `/api/v1/categories/:id` | category:manage | Hapus kategori | 204, 409, 404 |
| 12 | GET | `/api/v1/categories/:id/mentors` | mentor:read | Temukan mentor aktif pada kategori | 200, 404, 406, 400, 422 |
| 13 | GET | `/api/v1/mentors/me` | quota:update-own | Profil mentor sendiri | 200, 404 |
| 14 | GET | `/api/v1/mentors/:id` | mentor:read | Detail mentor aktif | 200, 404 |
| 15 | PATCH | `/api/v1/mentors/:id/quota` | quota:update-own | Ubah kuota dengan optimistic locking | 200, 409, 403, 404, 422, 400 |
| 16 | GET | `/api/v1/mentors/:id/mentees` | enrollment:read-mentees | Daftar peserta bimbingan sendiri | 200, 403, 404 |
| 17 | POST | `/api/v1/admin/mentors` | mentor:manage | Buat akun pengguna dan mentor | 201, 404, 409, 422, 400 |
| 18 | GET | `/api/v1/admin/mentors` | mentor:manage | Daftar mentor untuk admin | 200, 400, 422 |
| 19 | PATCH | `/api/v1/admin/mentors/:id` | mentor:manage | Perbarui atribut nonkuota | 200, 409, 404, 422, 400 |
| 20 | DELETE | `/api/v1/admin/mentors/:id` | mentor:manage | Hapus mentor dan akun terkait | 204, 409, 404 |
| 21 | POST | `/api/v1/enrollments` | enrollment:create | Pilih mentor pada kategori | 201, 409, 404, 422, 400 |
| 22 | GET | `/api/v1/enrollments/mine` | enrollment:read-own | Daftar enrollment sendiri | 200 |
| 23 | GET | `/api/v1/admin/enrollments` | enrollment:read-all | Daftar enrollment untuk admin | 200, 400, 422 |
| 24 | GET | `/api/v1/notifications/mine` | notification:read-own | Daftar notifikasi sendiri | 200, 400, 422 |
| 25 | GET | `/swagger/*` | Publik | Swagger UI dan spesifikasi OpenAPI 2 | 200, 404 |

Daftar tersebut merangkum respon khusus endpoint. Autentikasi, izin, payload, contoh request dan response, serta daftar error per endpoint tersedia di [Dokumentasi API](API_DOCUMENTATION.md). Swagger Push 9 mencakup operasi auth dan health. Spesifikasi tersedia pada [OpenAPI JSON](swagger.json).

## BAB VII — PENGUJIAN SISTEM

Audit menggunakan source workspace, termasuk file yang belum dicatat di Git. Race detector berjalan di container Linux. Pengujian integrasi memakai PostgreSQL 16 dan Redis 7.4 terisolasi. Skenario Compose memakai proyek dan volume baru. Pemeriksaan HTTP mencakup happy path dan negative case pada 25 endpoint.

| Pemeriksaan | Status | Bukti |
|---|---|---|
| `go mod tidy`, `go build ./...` | PASS | Perintah keluar dengan kode 0 |
| `go vet ./...`, `go vet -tags=integration ./...` | PASS | Kedua mode selesai dengan kode 0 |
| `go test -count=1 ./...` | PASS | Unit dan component, termasuk rules, kategori, admin mentor, cursor dan CSV |
| Coverage service dan laporan per fungsi | PASS | 33,6% package `app/service`, enam fungsi yang diwajibkan 100% |
| `go test -race -shuffle=on -count=5 ./app/service/` | PASS | 189,136 detik |
| `go test -tags=integration -race -count=1 -v ./tests/integration/` | PASS | 131,652 detik |
| `go test -race -shuffle=on -count=5 ./...` | PASS | Package service 194,543 detik, package lainnya juga lulus |
| `go test -tags=integration -race -shuffle=on -count=5 ./tests/integration/` | PASS | 625,423 detik |
| HTTP negatif dan positif tambahan | PASS | Profil, kategori, daftar, RBAC, notifikasi dan Swagger |
| Enrollment bersamaan dengan mutasi kategori | PASS | Transaksi admin menunggu row lock, lalu merespons 409 |
| Retry transaksi enrollment | PASS | SQLSTATE 40001 sekali dan satu event sesudah percobaan ulang |
| Migrasi | PASS | Fresh, legacy pre-009, sesudah 009, ambigu, orphan |
| Docker rebuild, clean start, E2E dan recovery | PASS | Empat service healthy, API dan worker non-root, Redis AOF, port worker tertutup, tanpa .env dalam image |
| Health dan Swagger dalam Docker | PASS | 200 normal, 503 REDIS_DOWN, 503 DB_DOWN, pulih ke 200, Swagger 404 saat mati dan 200 saat aktif |
| JWT kosong dan terlalu pendek | PASS | Compose menolak JWT kosong, aplikasi menolak JWT pendek |
| Graceful shutdown Docker | PASS | API dan worker keluar dengan kode 0. Mode gabungan juga berhenti dengan SIGINT dan Asynq mencatat seluruh worker selesai |
| Swagger generated artifacts | PASS | Ketiga file sama byte demi byte dengan hasil generator sementara |
| Dokumentasi | PASS | 25 route cocok dengan kode, 56 cuplikan JSON valid, tautan relatif diperiksa, 9 diagram lolos parser Mermaid |
| Migrasi database existing milik tim | NOT RUN | Fixture terisolasi dipakai untuk menguji jalur upgrade |

Fungsi yang mencapai 100% coverage adalah `ValidateQuotaRange`, `ValidateQuotaChange`, `RemainingQuota`, `FallbackOrder`, `CanChangeCategory`, dan `BuildMessage`.

Pada Docker, satu alur enrollment biasa dan satu pengalihan berhasil. Satu permintaan saat kategori penuh ditolak. Akhir skenario memiliki dua enrollment, dua event outbox, dan empat notifikasi terkirim. Gangguan LogMailer sementara teramati sebelum retry kembali berhasil. Status pengiriman adalah status LogMailer lokal.

## BAB VIII — MUTATION TESTING

Mutation test membuktikan pengujian gagal saat kondisi yang menjaga kontrak sengaja dihilangkan. Go overlay menempatkan perubahan di lingkungan sementara. Predikat SQL dan constraint database pada workspace tetap dipertahankan.

| Mutation | Fungsi | Perubahan | Test terkait | Sebelum | Saat aktif | Setelah |
|---|---|---|---|---|---|---|
| M1 | ValidateQuotaChange | Tolak kuota yang sama dengan jumlah peserta | TestValidateQuotaChange | PASS | FAIL | PASS |
| M2 | FallbackOrder | Balik tie-break ID | TestFallbackOrder | PASS | FAIL | PASS |
| M3 | TryIncrement | Buang predikat kapasitas | TestEnroll_LastSlotRace | PASS | FAIL | PASS |
| M4 | UpdateQuota | Hilangkan pencocokan versi | TestUpdateQuota_VersionConflict | PASS | FAIL | PASS |
| M5 | Claim | Buang penanganan unique conflict | TestNotification_ClaimedOnceEach | PASS | FAIL | PASS |

M3 menghasilkan HTTP 500 ketika PostgreSQL menolak pelanggaran CHECK, sementara kontrak mengharuskan HTTP 409 CATEGORY_FULL. M4 menerima versi usang dengan HTTP 200, sementara kontrak mengharuskan HTTP 409 VERSION_CONFLICT. Catatan lengkap ada di [bukti mutation test](../tests/mutation/mutation_test.md).

## BAB IX — LOADTEST DAN CONCURRENCY

| Skenario | Hasil |
|---|---|
| 50 peserta berbeda, mentor kuota 10, tanpa kandidat lain | 10 HTTP 201, 40 HTTP 409 CATEGORY_FULL, 10 enrolled_count, 10 enrollment, 10 outbox |
| Perebutan slot terakhir oleh 10 peserta | 1 HTTP 201, 9 HTTP 409 CATEGORY_FULL, 1 enrollment, 1 outbox |
| Duplikasi enrollment serentak | Satu enrollment per peserta dan kategori |
| Optimistic locking | Request dengan versi usang menghasilkan 409 VERSION_CONFLICT |
| Enrollment dan update kuota serentak | Counter enrollment dan kuota memenuhi constraint setelah transaksi |
| Replay tugas notifikasi | Satu klaim untuk tiap pasangan event dan penerima |

Perintah SRS `go run ./tools/loadtest -n=50 -quota=10` mencantumkan opsi yang tidak tersedia pada CLI sekarang. Skenario ekuivalen `TestEnroll_Load50` menetapkan kuota melalui fixture PostgreSQL, menjalankan 50 request pada handler HTTP produksi, lalu memeriksa respons dan baris. Pengujian ini mengukur integritas pada bentuk beban tersebut. Kapasitas produksi memerlukan pengukuran terpisah.

```powershell
go test -tags=integration -count=1 -v ./tests/integration/ -run '^TestEnroll_Load50$'
```

## BAB X — KEAMANAN SISTEM

Password memakai bcrypt biaya 12. Access token ditandatangani dengan JWT secret minimal 32 karakter dan refresh token persisten berbentuk hash. Login gagal menggunakan pesan generik dan memakai rate limiting di Redis. RBAC dan ownership diterapkan sebelum layanan membaca atau mengubah data. Batas body, validation DTO, origin CORS eksplisit, dan parameter binding SQL membatasi input. Ekspor CSV melindungi nilai awal yang dapat ditafsirkan sebagai formula spreadsheet. Image menjalankan proses dengan user non-root. Pengguna deployment mengatur secret melalui environment dan mengganti seed admin pada database baru sebelum eksposur.

LogMailer menyimulasikan pengiriman. Dengan kanal eksternal, kegagalan di antara pengiriman dan commit dapat menimbulkan pengiriman ulang sehingga garansi sebaiknya dipahami sebagai satu record notifikasi per pasangan event/penerima.

## BAB XI — DEPLOYMENT DAN PANDUAN PENGGUNAAN

Siapkan `.env` dengan nilai lokal sesuai [README](../README.md), lalu jalankan dari root repository.

```powershell
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
curl.exe -i http://localhost:8080/api/v1/health
docker compose logs --tail 50 api worker
```

Atur password seed untuk database lokal sesuai README. Gunakan `SWAGGER_ENABLED=true` dan alamat `/swagger/index.html` untuk melihat Swagger. Untuk native, siapkan PostgreSQL dan Redis, lalu jalankan `go run . -role=api` dan `go run . -role=worker` pada terminal terpisah. Untuk shutdown Compose jalankan `docker compose stop api worker`. Linux atau container Go di README menyediakan toolchain CGO untuk race detector. Untuk salinan database existing yang sudah menerapkan 001–008 atau 001–009, jalankan 010 satu kali setelah backup dan verifikasi versi sesuai Bab IV. Gunakan nama database salinan dan role terotorisasi. Opsi `-f` menggunakan mount migrasi pada container PostgreSQL.

```powershell
$dbSalinan = '<database-salinan>'
$dbUser = '<role-migrasi>'
docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U $dbUser -d $dbSalinan -f /docker-entrypoint-initdb.d/010_align_notification_schema.sql
```

Validasi data historis dan FK pada salinan sebelum menentukan jadwal upgrade live.

## BAB XII — EVALUASI KESESUAIAN SRS

| Push | Requirement | Implementasi dan verifikasi | Status |
|---|---|---|---|
| 1 | Scaffold, DB pool, health dan log | Startup, health DB dan uji recovery | PASS |
| 2 | Clean Architecture, auth dan validasi | Bcrypt, JWT, refresh rotation, logout, rate limit dan sesi profil | PASS |
| 3 | Role/permission dan CRUD kategori | RBAC, HTTP tests, fixture role dan konflik kategori | PASS |
| 4 | Profil, kuota dan optimistic locking | HTTP profile/quota, ownership, batas, stale version | PASS |
| 5 | CRUD admin mentor dan satu transaksi | Component/integration, akun dan profil atomik, FK dan perubahan kategori | PASS |
| 6 | Error, cursor, CSV dan daftar mentor | Handler, pagination, filter, negotiation, formula protection | PASS |
| 7 | Enrollment, fallback, concurrency dan load | Decision order, locking, last slot, 50 request dan uji konflik SQL | PASS |
| 8 | Notifikasi dan background jobs | Outbox atomik, relay, retry dan claim idempoten, migrasi rekonsiliasi | PASS |
| 9 | Docker, Compose, Swagger, health Redis | Clean start, empat service, flags, dep recovery, shutdown | PASS |
| 10 | Integration test auth, quota, health | Suite integrasi dengan PostgreSQL dan Redis | PASS |
| 11 | Component test kategori, admin mentor, CSV, cursor | Suite component dan helper | PASS |
| 12 | Enrollment, notification dan mutation | Concurrency, replay, redirect, penolakan dan M1–M5 | PASS |

## BAB XIII — KESIMPULAN

**READY untuk deployment lokal dan demonstrasi.** Backend lulus clean start Docker, verifikasi 25 endpoint, dan seluruh regresi wajib. Tiga jalur migrasi yang didukung lulus pada fixture. Dua kasus integritas buruk berakhir dengan rollback sesuai ekspektasi.

Audit menggunakan PostgreSQL dan Redis sementara. Database existing milik tim berstatus NOT RUN. Hasil beban berlaku untuk fixture 50 request. Pengiriman yang terverifikasi berasal dari LogMailer. Tiga dokumen dan Swagger dapat digunakan untuk menjalankan deployment lokal dan memeriksa kontrak API.
