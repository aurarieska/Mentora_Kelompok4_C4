# Mentora

Mentora adalah REST API untuk pemilihan mentor lomba. Peserta memilih mentor dalam sebuah kategori. Sistem menjaga kuota secara atomik dan mengalihkan peserta ke mentor aktif lain dalam kategori yang sama jika pilihan pertama penuh.

## Fungsi utama

- Registrasi peserta, login JWT, rotasi refresh token, dan logout.
- Pengelolaan kategori dan mentor oleh admin.
- Profil mentor, pengelolaan kuota dengan optimistic locking, dan daftar peserta bimbingan.
- Penelusuran mentor aktif dengan cursor dan ekspor CSV.
- Enrollment satu mentor per kategori, pengalihan otomatis, dan notifikasi peserta serta mentor melalui outbox, Redis, dan Asynq.
- Health check PostgreSQL dan Redis serta Swagger UI opsional.

Teknologi utama adalah Go 1.26, Fiber v2, PostgreSQL 16 dengan pgx v5, Redis 7.4, Asynq, JWT HS256, bcrypt, Swagger, dan Docker Compose. Mailer hanya menulis ke log lokal.

## Struktur repository

| Path | Isi |
|---|---|
| `app/model/` | DTO, entity, dan bentuk respons |
| `app/repository/` | SQL PostgreSQL, repository, dan transaksi |
| `app/service/` | Handler dan aturan bisnis, relay, serta notification worker |
| `middleware/`, `route/` | Autentikasi, izin, dan registrasi rute |
| `config/`, `database/`, `helper/` | Konfigurasi, koneksi, validasi, cursor, JWT, dan fungsi pendukung |
| `main.go`, `worker.go` | Perakitan API, peran proses, dan siklus hidup worker |
| `migrations/` | Migrasi SQL 001–010 |
| `tests/integration/`, `tests/mutation/` | Pengujian integrasi dan bukti mutasi |
| `docs/`, `tools/` | Swagger, dokumentasi, hash password, dan loadtest |

## Menjalankan dari instalasi baru

Siapkan Docker Engine atau Docker Desktop dengan Linux containers, Docker Compose v2, dan PowerShell. Go 1.26 diperlukan untuk perintah Go di host, termasuk `tools/hashpw`. Jalankan perintah dari root repository.

### 1. Siapkan environment lokal

Contoh berikut membuat `.env` baru dari template dengan password database dan JWT secret acak tanpa menampilkannya. Pertahankan `.env` yang sudah ada dan sesuaikan secara manual bila diperlukan.

```powershell
if (Test-Path -LiteralPath .env) { throw '.env sudah tersedia' }
$dbLocal = [Guid]::NewGuid().ToString('N')
$jwtLocal = [Guid]::NewGuid().ToString('N') + [Guid]::NewGuid().ToString('N')
$text = (Get-Content -Raw .env.example) -replace '(?m)^DB_PASSWORD=.*$', "DB_PASSWORD=$dbLocal"
$text = $text -replace '(?m)^JWT_SECRET=.*$', "JWT_SECRET=$jwtLocal"
[IO.File]::WriteAllText((Join-Path $PWD.Path '.env'), $text, [Text.UTF8Encoding]::new($false))
Remove-Variable dbLocal,jwtLocal,text
```

`DB_PASSWORD` dan `JWT_SECRET` wajib saat menjalankan Compose. Secret JWT wajib minimal 32 karakter. `WORKER_CONCURRENCY` harus positif dan lebih kecil dari `DB_MAX_CONNS`. Default JWT adalah 15 menit untuk akses dan 7 hari untuk refresh. `ALLOWED_ORIGINS` diisi daftar origin eksplisit yang dipisahkan koma. `REDIS_PASSWORD` opsional tertutup di jaringan Compose. Biarkan `SWAGGER_ENABLED=false` untuk deployment yang tidak memerlukan dokumentasi publik.

### 2. Mulai empat service

```powershell
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
curl.exe -i "http://localhost:8080/api/v1/health"
```

Compose memublikasikan API di `8080:3000`. Worker, PostgreSQL, dan Redis berkomunikasi di jaringan Compose. Volume PostgreSQL yang kosong menjalankan 001–010 melalui mekanisme init image. Gunakan hanya fixture 008 pada dev/test. Untuk produksi, siapkan mount inisialisasi tanpa seed dev. Volume yang sudah berisi data memerlukan prosedur upgrade terpisah. [Prosedur database dan upgrade](docs/TECHNICAL_REPORT.md#bab-xi--deployment-dan-panduan-penggunaan).

### 3. Atur password admin lokal

Migrasi 003 menyiapkan akun `admin@mentora.local` dengan hash seed historis. Atur password unik sebelum mengekspos API. Jalankan contoh hanya untuk database lokal yang baru dibuat. Bila `DB_USER` atau `DB_NAME` diubah, sesuaikan argumen `psql`.

```powershell
$inputAdmin = Read-Host 'Password admin lokal baru' -AsSecureString
$adminPlain = [System.Net.NetworkCredential]::new('', $inputAdmin).Password
$adminHash = go run ./tools/hashpw $adminPlain
if ($LASTEXITCODE -ne 0) { throw 'Hash admin gagal dibuat' }
"UPDATE users SET password_hash = :'admin_hash' WHERE email = 'admin@mentora.local' AND role = 'admin';" |
  docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -v "admin_hash=$adminHash" -U postgres -d mentora
Remove-Variable inputAdmin,adminPlain,adminHash
```

`hashpw` menerima password sebagai argumen proses. Gunakan sesi lokal tepercaya. Simpan password admin di pengelola kredensial yang sesuai.

### API, worker, dan Swagger

```powershell
docker compose logs --tail 50 api worker
docker compose stop api worker
docker compose up -d --wait api worker
curl.exe -i "http://localhost:8080/api/v1/health"
```

Untuk Go native, siapkan PostgreSQL dan Redis yang dapat dijangkau dari host serta jalankan migrasi terlebih dahulu. API native memakai `APP_PORT`, default `3000`. Jalankan perintah berikut di terminal terpisah, atau gunakan `-role=all` dalam satu proses.

```powershell
go run . -role=api
go run . -role=worker
```

Untuk membuka Swagger lokal, set `SWAGGER_ENABLED=true` di `.env`, kemudian jalankan `docker compose up -d --no-deps --wait api`. Buka `http://localhost:8080/swagger/index.html`. Saat nonaktif, URL UI memberikan 404.

## Menjalankan pengujian

```powershell
go mod tidy
go build ./...
go vet ./...
go vet -tags=integration ./...
go test -count=1 ./...
go test -coverprofile=coverage.out ./app/service/
go tool cover -func=coverage.out
```

### Fixture integrasi dan race detector

Pengujian integrasi membutuhkan jaringan Docker khusus tanpa port publik. Fixture meminta alias `mentora-it-postgres` dan `mentora-it-redis`, database induk `mentora_test`, role `mentora_test_runner`, serta marker pada kedua layanan. Setiap tes membuat database anak sendiri, menerapkan 001–010, lalu membersihkannya dengan `t.Cleanup`. Pengujian notifikasi memakai nomor database Redis yang berbeda untuk setiap pipeline.

Bila `.env.test` belum ada, jalankan blok persiapan berikut. Bila sudah ada, gunakan nilai yang ada dan periksa bahwa konfigurasi memang milik environment uji.

```powershell
if (-not (Test-Path -LiteralPath .env.test)) {
  $testDBPassword = [Guid]::NewGuid().ToString('N')
  $testJWT = [Guid]::NewGuid().ToString('N') + [Guid]::NewGuid().ToString('N')
  [IO.File]::WriteAllLines((Join-Path $PWD.Path '.env.test'), [string[]]@(
    'DB_NAME=mentora_test', 'DB_HOST=mentora-it-postgres', 'DB_PORT=5432',
    'DB_USER=mentora_test_runner', "DB_PASSWORD=$testDBPassword",
    'DB_SSLMODE=disable', 'REDIS_ADDR=mentora-it-redis:6379',
    "JWT_SECRET=$testJWT"
  ))
  Remove-Variable testDBPassword,testJWT
}
$net = 'mentora-it-' + [Guid]::NewGuid().ToString('N').Substring(0,8)
$testConfig = ConvertFrom-StringData (Get-Content -Raw .env.test)
docker network create $net
$env:POSTGRES_PASSWORD = $testConfig.DB_PASSWORD
try {
  docker run -d --rm --name "$net-pg" --network $net --network-alias mentora-it-postgres -e POSTGRES_USER=mentora_test_runner -e POSTGRES_DB=mentora_test -e POSTGRES_PASSWORD postgres:16-alpine
} finally {
  Remove-Item Env:POSTGRES_PASSWORD -ErrorAction SilentlyContinue
}
docker run -d --rm --name "$net-redis" --network $net --network-alias mentora-it-redis redis:7.4-alpine redis-server --databases 64 --appendonly yes
```

Setelah `pg_isready` berhasil melalui koneksi TCP di kontainer, pasang marker lingkungan. Jangan memasang marker pada server development atau produksi.

```powershell
docker exec "$net-pg" pg_isready -h 127.0.0.1 -U mentora_test_runner -d mentora_test
docker exec "$net-pg" psql -U mentora_test_runner -d mentora_test -v ON_ERROR_STOP=1 -c "COMMENT ON DATABASE mentora_test IS 'mentora disposable integration'"
docker exec "$net-redis" redis-cli SET mentora:integration:marker 'mentora disposable integration'
$mount = "type=bind,source=$($PWD.Path),target=/src,readonly"
docker run --rm --network $net --mount $mount -w /src golang:1.26 go test -tags=integration -race -count=1 -v ./tests/integration/
docker run --rm --mount $mount -w /src golang:1.26 go test -race -shuffle=on -count=5 ./...
docker run --rm --network $net --mount $mount -w /src golang:1.26 go test -tags=integration -race -shuffle=on -count=5 -timeout=40m ./tests/integration/
```

Dengan jaringan uji yang sama, jalankan loadtest kapasitas dan pengulangan race slot terakhir.

```powershell
docker run --rm --network $net --mount $mount -w /src golang:1.26 go test -tags=integration -count=1 -v ./tests/integration/ -run '^TestEnroll_Load50$'
docker run --rm --network $net --mount $mount -w /src golang:1.26 go test -tags=integration -race -count=5 -v ./tests/integration/ -run '^TestEnroll_LastSlotRace$'
docker stop "$net-redis" "$net-pg"
docker network rm $net
```

CLI `tools/loadtest` menawarkan `-base-url`, `-n`, `-category`, `-mentor`, dan `-password`. Karena tidak ada `-quota`, `TestEnroll_Load50` menyiapkan satu mentor kuota 10, membuat 50 akun berbeda, dan memanggil handler HTTP produksi dengan PostgreSQL uji. Login serentak dari satu IP tidak menjadi bagian skenario kapasitas tersebut.

## Troubleshooting

| Gejala | Pemeriksaan |
|---|---|
| Compose menolak konfigurasi | Jalankan `docker compose config --quiet` dan periksa variabel wajib pada `.env`. |
| Port 8080 sudah terpakai | Periksa layanan lokal yang menempati port dan hentikan hanya layanan yang Anda kelola. |
| `DB_DOWN` atau `REDIS_DOWN` | Periksa `docker compose ps` dan `docker compose logs --tail 50 postgres redis api`. |
| Swagger memberi 404 | Periksa `SWAGGER_ENABLED` dan buat ulang kontainer API agar environment baru dimuat. |
| Migrasi tidak berjalan ulang | Skrip init PostgreSQL hanya berjalan pada volume kosong. Ikuti prosedur upgrade untuk volume lama. |
| Race test Windows gagal karena GCC atau CGO | Jalankan melalui image Go Linux seperti contoh. |
| Fixture menolak koneksi | Periksa alias, marker, `DB_NAME`, dan jaringan Docker uji. Mulai ulang hanya Redis uji jika jatah 64 database sudah terpakai. |

## Referensi

- [Dokumentasi 25 endpoint](docs/API_DOCUMENTATION.md)
- [Laporan teknis backend](docs/TECHNICAL_REPORT.md)
- [Bukti mutation test M1–M5](tests/mutation/mutation_test.md)
- [Spesifikasi Swagger](docs/swagger.json)
