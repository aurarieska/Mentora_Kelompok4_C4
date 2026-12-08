# Dokumentasi API Mentora

Base URL Docker adalah `http://localhost:8080`. Base path API adalah `/api/v1`. Swagger berada pada root `/swagger/`. Spesifikasi yang digenerasi mencakup auth dan health sesuai cakupan anotasi Push 9. Dokumen ini mencakup 25 endpoint, termasuk semua route bisnis.

## Konvensi API

- Gunakan `Content-Type: application/json` untuk body dan `Accept: application/json` untuk respons JSON. Daftar mentor kategori juga mendukung `text/csv`.
- Rute privat memakai `Authorization: Bearer <access-token>`. Login dan refresh menerbitkan JWT HS256 dengan masa berlaku default 15 menit serta refresh token dengan masa berlaku default 7 hari. Server menyimpan hash refresh token.
- Respons sukses JSON memakai `success`, `data`, dan bila relevan `message` atau `meta`. Respons HTTP 204 tidak membawa body. Galat memakai `success:false`, `code`, `message`, `request_id`, dan `fields` untuk validasi 422. Header `WWW-Authenticate` membedakan token invalid dan kedaluwarsa. Header `X-Request-ID` berguna untuk penelusuran. Body yang melampaui 1 MiB menghasilkan 413 `PAYLOAD_TOO_LARGE`.
- Admin mengelola kategori dan mentor serta membaca enrollment global. Mentor mengelola kuota sendiri dan membaca mentee serta notifikasi sendiri. Peserta membaca katalog, memilih mentor, dan membaca enrollment serta notifikasi sendiri.
- Cursor adalah token kelanjutan. Kirim ulang tanpa diubah dengan filter dan urutan yang sama. `meta.next_cursor: null` berarti halaman terakhir. Respons CSV membawa kelanjutan melalui `X-Next-Cursor`.
- Contoh body dan respons menggunakan nilai ilustratif. Ganti ID dengan nilai yang dikembalikan API, dan gunakan token dengan role sesuai tabel.

```powershell
$base = 'http://localhost:8080'
$categoryId = 1
$mentorId = 7
$accessToken = '<access-token-peserta>'
$mentorToken = '<access-token-mentor>'
$adminToken = '<access-token-admin>'
$refreshToken = '<refresh-token>'
$passwordDemo = Read-Host 'Password akun uji'
```

## Ringkasan 25 endpoint

| No | Method | Endpoint | Role atau permission | Deskripsi | Status sukses |
|---:|---|---|---|---|---:|
| 1 | GET | `/api/v1/health` | Publik | Status PostgreSQL dan Redis | 200 |
| 2 | POST | `/api/v1/auth/register` | Publik | Registrasi peserta | 201 |
| 3 | POST | `/api/v1/auth/login` | Publik | Terbitkan pasangan token | 200 |
| 4 | POST | `/api/v1/auth/refresh` | Publik | Rotasi refresh token | 200 |
| 5 | POST | `/api/v1/auth/logout` | Akun terautentikasi | Cabut refresh token milik sendiri | 204 |
| 6 | GET | `/api/v1/auth/me` | Akun terautentikasi | Profil pengguna login | 200 |
| 7 | GET | `/api/v1/categories` | mentor:read | Daftar kategori | 200 |
| 8 | GET | `/api/v1/categories/:id` | mentor:read | Detail kategori | 200 |
| 9 | POST | `/api/v1/categories` | category:manage | Tambah kategori lomba | 201 |
| 10 | PUT | `/api/v1/categories/:id` | category:manage | Perbarui kategori | 200 |
| 11 | DELETE | `/api/v1/categories/:id` | category:manage | Hapus kategori | 204 |
| 12 | GET | `/api/v1/categories/:id/mentors` | mentor:read | Temukan mentor aktif pada kategori | 200 |
| 13 | GET | `/api/v1/mentors/me` | quota:update-own | Profil mentor sendiri | 200 |
| 14 | GET | `/api/v1/mentors/:id` | mentor:read | Detail mentor aktif | 200 |
| 15 | PATCH | `/api/v1/mentors/:id/quota` | quota:update-own | Ubah kuota dengan optimistic locking | 200 |
| 16 | GET | `/api/v1/mentors/:id/mentees` | enrollment:read-mentees | Daftar peserta bimbingan sendiri | 200 |
| 17 | POST | `/api/v1/admin/mentors` | mentor:manage | Buat akun pengguna dan mentor | 201 |
| 18 | GET | `/api/v1/admin/mentors` | mentor:manage | Daftar mentor untuk admin | 200 |
| 19 | PATCH | `/api/v1/admin/mentors/:id` | mentor:manage | Perbarui atribut nonkuota | 200 |
| 20 | DELETE | `/api/v1/admin/mentors/:id` | mentor:manage | Hapus mentor dan akun terkait | 204 |
| 21 | POST | `/api/v1/enrollments` | enrollment:create | Pilih mentor pada kategori | 201 |
| 22 | GET | `/api/v1/enrollments/mine` | enrollment:read-own | Daftar enrollment sendiri | 200 |
| 23 | GET | `/api/v1/admin/enrollments` | enrollment:read-all | Daftar enrollment untuk admin | 200 |
| 24 | GET | `/api/v1/notifications/mine` | notification:read-own | Daftar notifikasi sendiri | 200 |
| 25 | GET | `/swagger/*` | Publik | Swagger UI dan spesifikasi OpenAPI 2 | 200 |

## Health

### 01. Status PostgreSQL dan Redis

| Aspek | Kontrak |
|---|---|
| Method dan URL | `GET /api/v1/health` |
| Autentikasi | Tidak diperlukan. |
| Role dan permission | Semua pemanggil |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | Tidak ada. |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json` |
| Status sukses | **200** |

PostgreSQL diperiksa sebelum Redis. Kegagalan PostgreSQL menghentikan pemeriksaan Redis.

Request body tidak diperlukan.

```powershell
curl.exe -i -X GET "$base/api/v1/health" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "data": {
    "db": "ok",
    "redis": "ok"
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 503 | `DB_DOWN` |
| 503 | `REDIS_DOWN` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 503.

```json
{
  "success": false,
  "code": "DB_DOWN",
  "message": "database tidak dapat dihubungi",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestHealth_Integration dan Compose`. [Route](../route/route.go), [handler](../app/service/health_service.go).

## Autentikasi

### 02. Registrasi peserta

| Aspek | Kontrak |
|---|---|
| Method dan URL | `POST /api/v1/auth/register` |
| Autentikasi | Tidak diperlukan. |
| Role dan permission | Semua pemanggil |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | Tidak ada. |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Content-Type: application/json` |
| Status sukses | **201** |

Nama 3–100 karakter, email valid maksimal 100, password minimal 8 karakter dengan huruf besar, huruf kecil dan angka, maksimal 72 byte. Email dinormalisasi. Field role diabaikan, role tersimpan peserta.

Contoh body JSON. Nilai dalam tanda sudut perlu diganti.

```json
{
  "name": "Peserta Demo",
  "email": "peserta@example.test",
  "password": "<password>"
}
```

```powershell
$body = @{ name='Peserta Demo'; email='peserta@example.test'; password=$passwordDemo } | ConvertTo-Json -Compress
$body | curl.exe -i -X POST "$base/api/v1/auth/register" -H "Accept: application/json" -H "Content-Type: application/json" --data-binary "@-"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "message": "registrasi berhasil",
  "data": {
    "id": 12,
    "name": "Peserta Demo",
    "email": "peserta@example.test",
    "role": "peserta",
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 409 | `EMAIL_TAKEN` |
| 422 | `VALIDATION_FAILED` |
| 400 | `INVALID_JSON` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 409.

```json
{
  "success": false,
  "code": "EMAIL_TAKEN",
  "message": "email sudah terdaftar",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestRegister_IgnoresRoleField dan TestRegister_DuplicateEmail`. [Route](../route/route.go), [handler](../app/service/auth_service.go).

### 03. Terbitkan pasangan token

| Aspek | Kontrak |
|---|---|
| Method dan URL | `POST /api/v1/auth/login` |
| Autentikasi | Tidak diperlukan. |
| Role dan permission | Semua pemanggil |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | Tidak ada. |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Content-Type: application/json` |
| Status sukses | **200** |

Email valid maksimal 100 dan password wajib. Lima percobaan per IP per menit. Respons 429 memuat Retry-After. Akun hilang, nonaktif, dan password salah memakai pesan yang sama.

Contoh body JSON. Nilai dalam tanda sudut perlu diganti.

```json
{
  "email": "peserta@example.test",
  "password": "<password>"
}
```

```powershell
$body = @{ email='peserta@example.test'; password=$passwordDemo } | ConvertTo-Json -Compress
$body | curl.exe -i -X POST "$base/api/v1/auth/login" -H "Accept: application/json" -H "Content-Type: application/json" --data-binary "@-"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "message": "login berhasil",
  "data": {
    "access_token": "<access-token>",
    "refresh_token": "<refresh-token>",
    "token_type": "Bearer",
    "expires_in": 900
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `INVALID_CREDENTIALS` |
| 429 | `TOO_MANY_REQUESTS` |
| 422 | `VALIDATION_FAILED` |
| 400 | `INVALID_JSON` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 401.

```json
{
  "success": false,
  "code": "INVALID_CREDENTIALS",
  "message": "email atau kata sandi salah",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestLogin_RateLimit, TestLogin_WrongPassword_SameTiming dan Compose`. [Route](../route/route.go), [handler](../app/service/auth_service.go).

### 04. Rotasi refresh token

| Aspek | Kontrak |
|---|---|
| Method dan URL | `POST /api/v1/auth/refresh` |
| Autentikasi | Tidak diperlukan. |
| Role dan permission | Semua pemanggil |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | Tidak ada. |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Content-Type: application/json` |
| Status sukses | **200** |

Refresh token wajib. Token aktif lama dicabut dan pasangan baru diterbitkan. Gunakan token baru pada permintaan berikutnya.

Contoh body JSON. Nilai dalam tanda sudut perlu diganti.

```json
{
  "refresh_token": "<refresh-token>"
}
```

```powershell
$body = @{ refresh_token=$refreshToken } | ConvertTo-Json -Compress
$body | curl.exe -i -X POST "$base/api/v1/auth/refresh" -H "Accept: application/json" -H "Content-Type: application/json" --data-binary "@-"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "message": "token diperbarui",
  "data": {
    "access_token": "<access-token>",
    "refresh_token": "<refresh-token>",
    "token_type": "Bearer",
    "expires_in": 900
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `INVALID_REFRESH_TOKEN` |
| 422 | `VALIDATION_FAILED` |
| 400 | `INVALID_JSON` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 401.

```json
{
  "success": false,
  "code": "INVALID_REFRESH_TOKEN",
  "message": "refresh token tidak valid atau kedaluwarsa",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestRefresh_Rotation`. [Route](../route/route.go), [handler](../app/service/auth_service.go).

### 05. Cabut refresh token milik sendiri

| Aspek | Kontrak |
|---|---|
| Method dan URL | `POST /api/v1/auth/logout` |
| Autentikasi | Bearer token wajib untuk admin, mentor, peserta. |
| Role dan permission | Admin, mentor, peserta |
| Kepemilikan | Refresh token harus milik subjek JWT. |
| Parameter path | Tidak ada. |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Content-Type: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **204** |

Refresh token wajib dan harus milik subjek access token. Access token tetap berlaku sampai masa berlakunya berakhir.

Contoh body JSON. Nilai dalam tanda sudut perlu diganti.

```json
{
  "refresh_token": "<refresh-token>"
}
```

```powershell
$body = @{ refresh_token=$refreshToken } | ConvertTo-Json -Compress
$body | curl.exe -i -X POST "$base/api/v1/auth/logout" -H "Authorization: Bearer $accessToken" -H "Accept: application/json" -H "Content-Type: application/json" --data-binary "@-"
```

Contoh respons sukses ilustratif.

HTTP 204 tanpa body.

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 401 | `INVALID_REFRESH_TOKEN` |
| 422 | `VALIDATION_FAILED` |
| 400 | `INVALID_JSON` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 401.

```json
{
  "success": false,
  "code": "INVALID_REFRESH_TOKEN",
  "message": "refresh token tidak valid atau sudah dicabut",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestLogout_RevokesToken`. [Route](../route/route.go), [handler](../app/service/auth_service.go).

### 06. Profil pengguna login

| Aspek | Kontrak |
|---|---|
| Method dan URL | `GET /api/v1/auth/me` |
| Autentikasi | Bearer token wajib untuk admin, mentor, peserta. |
| Role dan permission | Admin, mentor, peserta |
| Kepemilikan | Data terbatas pada subjek JWT. |
| Parameter path | Tidak ada. |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

Profil dibaca dari subjek JWT. Hash password dikecualikan dari JSON.

Request body tidak diperlukan.

```powershell
curl.exe -i -X GET "$base/api/v1/auth/me" -H "Authorization: Bearer $accessToken" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "data": {
    "id": 12,
    "name": "Peserta Demo",
    "email": "peserta@example.test",
    "role": "peserta",
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 401.

```json
{
  "success": false,
  "code": "UNAUTHORIZED",
  "message": "pengguna tidak ditemukan",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestAudit_ReadEndpointsAndSwagger/auth-me`. [Route](../route/route.go), [handler](../app/service/auth_service.go).

## Kategori

### 07. Daftar kategori

| Aspek | Kontrak |
|---|---|
| Method dan URL | `GET /api/v1/categories` |
| Autentikasi | Bearer token wajib untuk admin, peserta. |
| Role dan permission | Admin, peserta dengan `mentor:read` |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | Tidak ada. |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

Daftar JSON tanpa cursor.

Request body tidak diperlukan.

```powershell
curl.exe -i -X GET "$base/api/v1/categories" -H "Authorization: Bearer $accessToken" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "data": [
    {
      "id": 1,
      "name": "Robotika",
      "description": "Kategori lomba",
      "created_at": "2026-01-01T00:00:00Z",
      "updated_at": "2026-01-01T00:00:00Z"
    }
  ]
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 401.

```json
{
  "success": false,
  "code": "UNAUTHORIZED",
  "message": "token autentikasi tidak ditemukan",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestCategory_CRUDAndRBAC dan Compose`. [Route](../route/route.go), [handler](../app/service/category_service.go).

### 08. Detail kategori

| Aspek | Kontrak |
|---|---|
| Method dan URL | `GET /api/v1/categories/:id` |
| Autentikasi | Bearer token wajib untuk admin, peserta. |
| Role dan permission | Admin, peserta dengan `mentor:read` |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | ID kategori positif |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

ID tidak valid atau baris tidak ditemukan menghasilkan 404.

Request body tidak diperlukan.

```powershell
curl.exe -i -X GET "$base/api/v1/categories/$categoryId" -H "Authorization: Bearer $accessToken" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "data": {
    "id": 1,
    "name": "Robotika",
    "description": "Kategori lomba",
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 404 | `CATEGORY_NOT_FOUND` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 404.

```json
{
  "success": false,
  "code": "CATEGORY_NOT_FOUND",
  "message": "kategori tidak ditemukan",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestAudit_ReadEndpointsAndSwagger/category-detail`. [Route](../route/route.go), [handler](../app/service/category_service.go).

### 09. Tambah kategori lomba

| Aspek | Kontrak |
|---|---|
| Method dan URL | `POST /api/v1/categories` |
| Autentikasi | Bearer token wajib untuk admin. |
| Role dan permission | Admin dengan `category:manage` |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | Tidak ada. |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Content-Type: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **201** |

Nama wajib 3–100 karakter dan unik tanpa membedakan huruf besar dan kecil. Deskripsi opsional maksimal 1.000 karakter.

Contoh body JSON. Nilai dalam tanda sudut perlu diganti.

```json
{
  "name": "Robotika",
  "description": "Kategori lomba"
}
```

```powershell
$body = @{ name='Robotika'; description='Kategori lomba' } | ConvertTo-Json -Compress
$body | curl.exe -i -X POST "$base/api/v1/categories" -H "Authorization: Bearer $adminToken" -H "Accept: application/json" -H "Content-Type: application/json" --data-binary "@-"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "message": "kategori dibuat",
  "data": {
    "id": 1,
    "name": "Robotika",
    "description": "Kategori lomba",
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 409 | `CATEGORY_NAME_TAKEN` |
| 422 | `VALIDATION_FAILED` |
| 400 | `INVALID_JSON` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 409.

```json
{
  "success": false,
  "code": "CATEGORY_NAME_TAKEN",
  "message": "nama kategori sudah dipakai",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestCategory_CRUDAndRBAC dan Compose`. [Route](../route/route.go), [handler](../app/service/category_service.go).

### 10. Perbarui kategori

| Aspek | Kontrak |
|---|---|
| Method dan URL | `PUT /api/v1/categories/:id` |
| Autentikasi | Bearer token wajib untuk admin. |
| Role dan permission | Admin dengan `category:manage` |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | ID kategori positif |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Content-Type: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

Nama wajib 3–100 karakter. Deskripsi maksimal 1.000 karakter dan menjadi string kosong bila dihilangkan.

Contoh body JSON. Nilai dalam tanda sudut perlu diganti.

```json
{
  "name": "Robotika",
  "description": "Kategori lomba"
}
```

```powershell
$body = @{ name='Robotika'; description='Kategori lomba' } | ConvertTo-Json -Compress
$body | curl.exe -i -X PUT "$base/api/v1/categories/$categoryId" -H "Authorization: Bearer $adminToken" -H "Accept: application/json" -H "Content-Type: application/json" --data-binary "@-"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "message": "kategori diperbarui",
  "data": {
    "id": 1,
    "name": "Robotika",
    "description": "Kategori lomba",
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 404 | `CATEGORY_NOT_FOUND` |
| 409 | `CATEGORY_NAME_TAKEN` |
| 422 | `VALIDATION_FAILED` |
| 400 | `INVALID_JSON` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 404.

```json
{
  "success": false,
  "code": "CATEGORY_NOT_FOUND",
  "message": "kategori tidak ditemukan",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestCategory_CRUDAndRBAC`. [Route](../route/route.go), [handler](../app/service/category_service.go).

### 11. Hapus kategori

| Aspek | Kontrak |
|---|---|
| Method dan URL | `DELETE /api/v1/categories/:id` |
| Autentikasi | Bearer token wajib untuk admin. |
| Role dan permission | Admin dengan `category:manage` |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | ID kategori positif |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **204** |

Relasi yang masih menggunakan kategori mencegah penghapusan.

Request body tidak diperlukan.

```powershell
curl.exe -i -X DELETE "$base/api/v1/categories/$categoryId" -H "Authorization: Bearer $adminToken" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

HTTP 204 tanpa body.

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 409 | `CATEGORY_IN_USE` |
| 404 | `CATEGORY_NOT_FOUND` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 409.

```json
{
  "success": false,
  "code": "CATEGORY_IN_USE",
  "message": "kategori masih dipakai oleh mentor atau pendaftaran",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestCategory_CRUDAndRBAC`. [Route](../route/route.go), [handler](../app/service/category_service.go).

### 12. Temukan mentor aktif pada kategori

| Aspek | Kontrak |
|---|---|
| Method dan URL | `GET /api/v1/categories/:id/mentors` |
| Autentikasi | Bearer token wajib untuk admin, peserta. |
| Role dan permission | Admin, peserta dengan `mentor:read` |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | ID kategori positif |
| Parameter query | limit (10 default, maksimum 100), cursor |
| Header request | `Accept: application/json atau text/csv`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

JSON atau CSV melalui Accept. Urutan created_at DESC, id DESC. CSV menyertakan filename dan X-Next-Cursor jika ada, serta memberi awalan apostrof pada sel yang diawali =, +, -, atau @.

Request body tidak diperlukan.

```powershell
curl.exe -i -X GET "$base/api/v1/categories/$categoryId/mentors?limit=2" -H "Authorization: Bearer $accessToken" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "data": [
    {
      "id": 7,
      "name": "Mentor Demo",
      "bio": "Pembimbing",
      "quota": 10,
      "enrolled_count": 1,
      "remaining_quota": 9
    }
  ],
  "meta": {
    "limit": 10,
    "next_cursor": null,
    "has_more": false
  }
}
```

Varian CSV mengembalikan HTTP 200, `Content-Type: text/csv; charset=utf-8`, dan `Content-Disposition: attachment; filename=mentors-category-1.csv` untuk kategori 1.

```powershell
curl.exe -i "$base/api/v1/categories/$categoryId/mentors?limit=2" -H "Authorization: Bearer $accessToken" -H "Accept: text/csv"
```

```csv
id,name,bio,quota,enrolled_count,remaining_quota
7,Mentor Demo,Pembimbing,10,1,9
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 404 | `CATEGORY_NOT_FOUND` |
| 406 | `NOT_ACCEPTABLE` |
| 400 | `INVALID_JSON` |
| 422 | `VALIDATION_FAILED` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 404.

```json
{
  "success": false,
  "code": "CATEGORY_NOT_FOUND",
  "message": "kategori tidak ditemukan",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestListByCategory_Cursor, TestListByCategory_CSV, TestListByCategory_CSVInjectionPrevented dan Compose`. [Route](../route/route.go), [handler](../app/service/mentor_list_service.go).

## Mentor

### 13. Profil mentor sendiri

| Aspek | Kontrak |
|---|---|
| Method dan URL | `GET /api/v1/mentors/me` |
| Autentikasi | Bearer token wajib untuk mentor. |
| Role dan permission | Mentor dengan `quota:update-own` |
| Kepemilikan | Profil atau data mentor harus milik pengguna yang login. |
| Parameter path | Tidak ada. |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

Identitas berasal dari JWT. Non-mentor mendapat 404 sesuai Push 4. Untuk mentor, permission quota:update-own tetap diperiksa.

Request body tidak diperlukan.

```powershell
curl.exe -i -X GET "$base/api/v1/mentors/me" -H "Authorization: Bearer $mentorToken" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "data": {
    "id": 7,
    "name": "Mentor Demo",
    "category_id": 1,
    "bio": "Pembimbing",
    "quota": 10,
    "enrolled_count": 1,
    "remaining_quota": 9,
    "user_id": 10,
    "email": "mentor@example.test",
    "version": 1,
    "is_active": true
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 404 | `MENTOR_NOT_FOUND` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 404.

```json
{
  "success": false,
  "code": "MENTOR_NOT_FOUND",
  "message": "mentor tidak ditemukan",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestAudit_ReadEndpointsAndSwagger/mentor-me dan Compose`. [Route](../route/route.go), [handler](../app/service/mentor_service.go).

### 14. Detail mentor aktif

| Aspek | Kontrak |
|---|---|
| Method dan URL | `GET /api/v1/mentors/:id` |
| Autentikasi | Bearer token wajib untuk admin, peserta. |
| Role dan permission | Admin, peserta dengan `mentor:read` |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | ID mentor positif |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

Mentor nonaktif dianggap tidak ditemukan. Tidak perlu menjadi pemilik, tetapi permission mentor:read wajib.

Request body tidak diperlukan.

```powershell
curl.exe -i -X GET "$base/api/v1/mentors/$mentorId" -H "Authorization: Bearer $accessToken" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "data": {
    "id": 7,
    "name": "Mentor Demo",
    "category_id": 1,
    "bio": "Pembimbing",
    "quota": 10,
    "enrolled_count": 1,
    "remaining_quota": 9
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 404 | `MENTOR_NOT_FOUND` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 404.

```json
{
  "success": false,
  "code": "MENTOR_NOT_FOUND",
  "message": "mentor tidak ditemukan",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestAudit_ReadEndpointsAndSwagger/mentor-detail`. [Route](../route/route.go), [handler](../app/service/mentor_service.go).

### 15. Ubah kuota dengan optimistic locking

| Aspek | Kontrak |
|---|---|
| Method dan URL | `PATCH /api/v1/mentors/:id/quota` |
| Autentikasi | Bearer token wajib untuk mentor. |
| Role dan permission | Mentor dengan `quota:update-own` |
| Kepemilikan | Profil atau data mentor harus milik pengguna yang login. |
| Parameter path | ID mentor positif |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Content-Type: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

Hanya pemilik. Kuota bilangan bulat 1–10 dan minimal sebanyak peserta sekarang. Version wajib berupa integer positif. Versi lama gagal, sedangkan kuota yang sama tetap menaikkan versi.

Contoh body JSON. Nilai dalam tanda sudut perlu diganti.

```json
{
  "quota": 8,
  "version": 1
}
```

```powershell
$body = @{ quota=8; version=1 } | ConvertTo-Json -Compress
$body | curl.exe -i -X PATCH "$base/api/v1/mentors/$mentorId/quota" -H "Authorization: Bearer $mentorToken" -H "Accept: application/json" -H "Content-Type: application/json" --data-binary "@-"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "message": "kuota berhasil diperbarui",
  "data": {
    "id": 7,
    "quota": 8,
    "enrolled_count": 1,
    "version": 2
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 409 | `VERSION_CONFLICT` |
| 409 | `QUOTA_BELOW_CURRENT` |
| 403 | `NOT_OWNER` |
| 404 | `MENTOR_NOT_FOUND` |
| 422 | `VALIDATION_FAILED` |
| 400 | `INVALID_JSON` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 409.

```json
{
  "success": false,
  "code": "VERSION_CONFLICT",
  "message": "data kuota sudah berubah, muat ulang lalu coba lagi",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestUpdateQuota_* dan Compose`. [Route](../route/route.go), [handler](../app/service/mentor_service.go).

### 16. Daftar peserta bimbingan sendiri

| Aspek | Kontrak |
|---|---|
| Method dan URL | `GET /api/v1/mentors/:id/mentees` |
| Autentikasi | Bearer token wajib untuk mentor. |
| Role dan permission | Mentor dengan `enrollment:read-mentees` |
| Kepemilikan | Profil atau data mentor harus milik pengguna yang login. |
| Parameter path | ID mentor positif |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

Hanya pemilik. Data mencakup peserta yang akhirnya ditempatkan pada mentor itu, termasuk hasil pengalihan.

Request body tidak diperlukan.

```powershell
curl.exe -i -X GET "$base/api/v1/mentors/$mentorId/mentees" -H "Authorization: Bearer $mentorToken" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "data": [
    {
      "enrollment_id": 5,
      "participant_id": 12,
      "name": "Peserta Demo",
      "email": "peserta@example.test",
      "category_id": 1,
      "redirected": false,
      "enrolled_at": "2026-01-01T00:00:00Z"
    }
  ]
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 403 | `NOT_OWNER` |
| 404 | `MENTOR_NOT_FOUND` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 403.

```json
{
  "success": false,
  "code": "NOT_OWNER",
  "message": "anda bukan pemilik mentor ini",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestAudit_ReadEndpointsAndSwagger/mentees`. [Route](../route/route.go), [handler](../app/service/mentor_mentees_service.go).

## Admin Mentor

### 17. Buat akun pengguna dan mentor

| Aspek | Kontrak |
|---|---|
| Method dan URL | `POST /api/v1/admin/mentors` |
| Autentikasi | Bearer token wajib untuk admin. |
| Role dan permission | Admin dengan `mentor:manage` |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | Tidak ada. |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Content-Type: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **201** |

Nama 3–100, email valid maksimal 100, category_id positif, bio opsional maksimal 500, password mengikuti aturan registrasi. Satu transaksi membuat role mentor dan kuota 10, peserta 0, versi 1.

Contoh body JSON. Nilai dalam tanda sudut perlu diganti.

```json
{
  "name": "Mentor Demo",
  "email": "mentor@example.test",
  "password": "<password>",
  "category_id": 1,
  "bio": "Pembimbing"
}
```

```powershell
$body = @{ name='Mentor Demo'; email='mentor@example.test'; password=$passwordDemo; category_id=$categoryId; bio='Pembimbing' } | ConvertTo-Json -Compress
$body | curl.exe -i -X POST "$base/api/v1/admin/mentors" -H "Authorization: Bearer $adminToken" -H "Accept: application/json" -H "Content-Type: application/json" --data-binary "@-"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "message": "mentor dibuat",
  "data": {
    "id": 7,
    "name": "Mentor Demo",
    "category_id": 1,
    "bio": "Pembimbing",
    "quota": 10,
    "enrolled_count": 0,
    "remaining_quota": 10,
    "user_id": 10,
    "email": "mentor@example.test",
    "version": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 404 | `CATEGORY_NOT_FOUND` |
| 409 | `EMAIL_TAKEN` |
| 422 | `VALIDATION_FAILED` |
| 400 | `INVALID_JSON` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 404.

```json
{
  "success": false,
  "code": "CATEGORY_NOT_FOUND",
  "message": "kategori tidak ditemukan",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestCreateMentor_OneTransaction, component admin dan Compose`. [Route](../route/route.go), [handler](../app/service/admin_mentor_service.go).

### 18. Daftar mentor untuk admin

| Aspek | Kontrak |
|---|---|
| Method dan URL | `GET /api/v1/admin/mentors` |
| Autentikasi | Bearer token wajib untuk admin. |
| Role dan permission | Admin dengan `mentor:manage` |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | Tidak ada. |
| Parameter query | category_id positif opsional, limit default 10 maksimum 100, cursor, sort=created_at\|name |
| Header request | `Accept: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

Mentor aktif dan nonaktif ditampilkan. Urutan default created_at DESC dan id DESC. Pilihan name memakai name ASC kemudian id ASC. Cursor dipakai kembali dengan filter dan sort yang sama.

Request body tidak diperlukan.

```powershell
curl.exe -i -X GET "$base/api/v1/admin/mentors?limit=2&sort=name" -H "Authorization: Bearer $adminToken" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "data": {
    "items": [
      {
        "id": 7,
        "name": "Mentor Demo",
        "category_id": 1,
        "bio": "Pembimbing",
        "quota": 10,
        "enrolled_count": 1,
        "remaining_quota": 9,
        "user_id": 10,
        "email": "mentor@example.test",
        "version": 1,
        "is_active": true,
        "created_at": "2026-01-01T00:00:00Z",
        "updated_at": "2026-01-01T00:00:00Z"
      }
    ]
  },
  "meta": {
    "limit": 10,
    "next_cursor": null,
    "has_more": false
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 400 | `INVALID_JSON` |
| 422 | `VALIDATION_FAILED` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 400.

```json
{
  "success": false,
  "code": "INVALID_JSON",
  "message": "cursor tidak valid",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestAudit_ReadEndpointsAndSwagger/admin-mentor-list`. [Route](../route/route.go), [handler](../app/service/admin_mentor_service.go).

### 19. Perbarui atribut nonkuota

| Aspek | Kontrak |
|---|---|
| Method dan URL | `PATCH /api/v1/admin/mentors/:id` |
| Autentikasi | Bearer token wajib untuk admin. |
| Role dan permission | Admin dengan `mentor:manage` |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | ID mentor positif |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Content-Type: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

Field opsional name 3–100, bio maksimal 500, category_id positif, is_active boolean. Perubahan kategori wajib lulus guard atomik enrolled_count=0. Field kuota, role, peserta, dan versi diabaikan.

Contoh body JSON. Nilai dalam tanda sudut perlu diganti.

```json
{
  "name": "Mentor Demo",
  "bio": "Pembimbing",
  "is_active": false
}
```

```powershell
$body = @{ name='Mentor Demo'; bio='Pembimbing'; is_active=$false } | ConvertTo-Json -Compress
$body | curl.exe -i -X PATCH "$base/api/v1/admin/mentors/$mentorId" -H "Authorization: Bearer $adminToken" -H "Accept: application/json" -H "Content-Type: application/json" --data-binary "@-"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "message": "mentor diperbarui",
  "data": {
    "id": 7,
    "name": "Mentor Demo",
    "category_id": 1,
    "bio": "Pembimbing",
    "quota": 10,
    "enrolled_count": 1,
    "remaining_quota": 9,
    "user_id": 10,
    "email": "mentor@example.test",
    "version": 1,
    "is_active": false,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 409 | `MENTOR_HAS_MENTEES` |
| 404 | `MENTOR_NOT_FOUND` |
| 404 | `CATEGORY_NOT_FOUND` |
| 422 | `VALIDATION_FAILED` |
| 400 | `INVALID_JSON` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 409.

```json
{
  "success": false,
  "code": "MENTOR_HAS_MENTEES",
  "message": "kategori mentor tidak dapat diubah karena sudah memiliki peserta",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestPatchMentor_ChangeCategory_HasMentees dan TestAudit_CategoryChangeCannotRaceEnrollment`. [Route](../route/route.go), [handler](../app/service/admin_mentor_service.go).

### 20. Hapus mentor dan akun terkait

| Aspek | Kontrak |
|---|---|
| Method dan URL | `DELETE /api/v1/admin/mentors/:id` |
| Autentikasi | Bearer token wajib untuk admin. |
| Role dan permission | Admin dengan `mentor:manage` |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | ID mentor positif |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **204** |

Mentor tanpa enrollment dihapus sebelum akun pengguna, dalam transaksi yang sama.

Request body tidak diperlukan.

```powershell
curl.exe -i -X DELETE "$base/api/v1/admin/mentors/$mentorId" -H "Authorization: Bearer $adminToken" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

HTTP 204 tanpa body.

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 409 | `MENTOR_HAS_ENROLLMENTS` |
| 404 | `MENTOR_NOT_FOUND` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 409.

```json
{
  "success": false,
  "code": "MENTOR_HAS_ENROLLMENTS",
  "message": "mentor tidak dapat dihapus karena sudah memiliki pendaftaran",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestDeleteMentor_HasEnrollments dan TestCategory_CRUDAndRBAC`. [Route](../route/route.go), [handler](../app/service/admin_mentor_service.go).

## Enrollment

### 21. Pilih mentor pada kategori

| Aspek | Kontrak |
|---|---|
| Method dan URL | `POST /api/v1/enrollments` |
| Autentikasi | Bearer token wajib untuk peserta. |
| Role dan permission | Peserta dengan `enrollment:create` |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | Tidak ada. |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Content-Type: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **201** |

Kedua ID integer positif. Periksa kategori, duplikat, mentor aktif, dan kecocokan pilihan. Coba slot pilihan, kemudian fallback menurut sisa terbanyak dan ID terkecil. Commit enrollment, counter, dan outbox secara atomik. Versi kuota tetap.

Contoh body JSON. Nilai dalam tanda sudut perlu diganti.

```json
{
  "category_id": 1,
  "mentor_id": 7
}
```

```powershell
$body = @{ category_id=$categoryId; mentor_id=$mentorId } | ConvertTo-Json -Compress
$body | curl.exe -i -X POST "$base/api/v1/enrollments" -H "Authorization: Bearer $accessToken" -H "Accept: application/json" -H "Content-Type: application/json" --data-binary "@-"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "message": "Pendaftaran mentor berhasil",
  "data": {
    "enrollment_id": 5,
    "category_id": 1,
    "requested_mentor_id": 7,
    "mentor": {
      "id": 7,
      "name": "Mentor Demo",
      "remaining_quota": 9
    },
    "redirected": false,
    "created_at": "2026-01-01T00:00:00Z"
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 409 | `CATEGORY_FULL` |
| 409 | `NO_MENTOR_AVAILABLE` |
| 409 | `ALREADY_ENROLLED_IN_CATEGORY` |
| 404 | `CATEGORY_NOT_FOUND` |
| 404 | `MENTOR_NOT_FOUND` |
| 422 | `VALIDATION_FAILED` |
| 400 | `INVALID_JSON` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 409.

```json
{
  "success": false,
  "code": "CATEGORY_FULL",
  "message": "semua mentor pada kategori ini sudah penuh",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestEnroll_* dan Compose`. [Route](../route/route.go), [handler](../app/service/enrollment_service.go).

### 22. Daftar enrollment sendiri

| Aspek | Kontrak |
|---|---|
| Method dan URL | `GET /api/v1/enrollments/mine` |
| Autentikasi | Bearer token wajib untuk peserta. |
| Role dan permission | Peserta dengan `enrollment:read-own` |
| Kepemilikan | Data terbatas pada subjek JWT. |
| Parameter path | Tidak ada. |
| Parameter query | Tidak ada. |
| Header request | `Accept: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

Peserta dibatasi pada subjek JWT. Tidak ada cursor untuk route ini.

Request body tidak diperlukan.

```powershell
curl.exe -i -X GET "$base/api/v1/enrollments/mine" -H "Authorization: Bearer $accessToken" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "data": [
    {
      "id": 5,
      "category_id": 1,
      "category_name": "Robotika",
      "mentor_id": 7,
      "mentor_name": "Mentor Demo",
      "requested_mentor_id": 7,
      "redirected": false,
      "created_at": "2026-01-01T00:00:00Z"
    }
  ]
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 401.

```json
{
  "success": false,
  "code": "UNAUTHORIZED",
  "message": "token autentikasi tidak ditemukan",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestAudit_ReadEndpointsAndSwagger/enrollment-mine`. [Route](../route/route.go), [handler](../app/service/enrollment_service.go).

### 23. Daftar enrollment untuk admin

| Aspek | Kontrak |
|---|---|
| Method dan URL | `GET /api/v1/admin/enrollments` |
| Autentikasi | Bearer token wajib untuk admin. |
| Role dan permission | Admin dengan `enrollment:read-all` |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | Tidak ada. |
| Parameter query | category_id positif, mentor_id positif, limit default 10 maksimum 100, cursor |
| Header request | `Accept: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

Filter opsional dan cursor created_at/id. Respons mencantumkan peserta, kategori, mentor, dan flag redirected.

Request body tidak diperlukan.

```powershell
curl.exe -i -X GET "$base/api/v1/admin/enrollments?category_id=$categoryId&mentor_id=$mentorId&limit=2" -H "Authorization: Bearer $adminToken" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "data": [
    {
      "id": 5,
      "category_id": 1,
      "category_name": "Robotika",
      "mentor_id": 7,
      "mentor_name": "Mentor Demo",
      "requested_mentor_id": 7,
      "redirected": false,
      "created_at": "2026-01-01T00:00:00Z",
      "participant_id": 12,
      "participant_name": "Peserta Demo",
      "participant_email": "peserta@example.test"
    }
  ],
  "meta": {
    "limit": 10,
    "next_cursor": null,
    "has_more": false
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 400 | `INVALID_JSON` |
| 422 | `VALIDATION_FAILED` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 400.

```json
{
  "success": false,
  "code": "INVALID_JSON",
  "message": "cursor tidak valid",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestAudit_ReadEndpointsAndSwagger/admin-enrollment-list`. [Route](../route/route.go), [handler](../app/service/enrollment_service.go).

## Notifikasi

### 24. Daftar notifikasi sendiri

| Aspek | Kontrak |
|---|---|
| Method dan URL | `GET /api/v1/notifications/mine` |
| Autentikasi | Bearer token wajib untuk mentor, peserta. |
| Role dan permission | Mentor, peserta dengan `notification:read-own` |
| Kepemilikan | Data terbatas pada subjek JWT. |
| Parameter path | Tidak ada. |
| Parameter query | limit default 20 maksimum 20, cursor |
| Header request | `Accept: application/json`, `Authorization: Bearer <access-token>` |
| Status sukses | **200** |

Hanya notifikasi bagi subjek JWT. Urutan created_at DESC, id DESC. Payload read_at tetap null pada skema aktif dan tidak ada endpoint tandai dibaca.

Request body tidak diperlukan.

```powershell
curl.exe -i -X GET "$base/api/v1/notifications/mine?limit=2" -H "Authorization: Bearer $accessToken" -H "Accept: application/json"
```

Contoh respons sukses ilustratif.

```json
{
  "success": true,
  "data": [
    {
      "id": 3,
      "user_id": 12,
      "enrollment_id": 5,
      "event_type": "enrollment.created",
      "title": "Pendaftaran mentor berhasil",
      "body": "Anda terdaftar pada mentor Mentor Demo untuk kategori Robotika.",
      "read_at": null,
      "created_at": "2026-01-01T00:00:00Z"
    }
  ],
  "meta": {
    "limit": 20,
    "next_cursor": null,
    "has_more": false
  }
}
```

| HTTP | Kode galat relevan |
|---:|---|
| 401 | `UNAUTHORIZED` |
| 401 | `TOKEN_EXPIRED` |
| 403 | `FORBIDDEN` |
| 400 | `INVALID_JSON` |
| 422 | `VALIDATION_FAILED` |
| 500 | `INTERNAL_ERROR` |

Contoh respons galat ilustratif dengan HTTP 400.

```json
{
  "success": false,
  "code": "INVALID_JSON",
  "message": "cursor tidak valid",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestNotification_* dan Compose`. [Route](../route/route.go), [handler](../app/service/notification_service.go).

## Swagger

### 25. Swagger UI dan spesifikasi OpenAPI 2

| Aspek | Kontrak |
|---|---|
| Method dan URL | `GET /swagger/*` |
| Autentikasi | Tidak diperlukan. |
| Role dan permission | Semua pemanggil |
| Kepemilikan | Tidak ada pembatasan kepemilikan tambahan. |
| Parameter path | Sufiks Swagger, misalnya `index.html` atau `doc.json`. |
| Parameter query | Tidak ada. |
| Header request | `Accept: text/html` |
| Status sukses | **200** |

SWAGGER_ENABLED=true mendaftarkan wildcard. Coba /swagger/index.html untuk UI dan /swagger/doc.json untuk spesifikasi. Rute dilayani pada root, tanpa /api/v1.

Request body tidak diperlukan.

```powershell
curl.exe -i -X GET "$base/swagger/index.html" -H "Accept: text/html"
```

Contoh respons sukses ilustratif.

```html
<!DOCTYPE html>
<html lang="en">…</html>
```

Cuplikan HTML. Spesifikasi JSON tersedia di `/swagger/doc.json`.

| HTTP | Kode galat relevan |
|---:|---|
| 404 | `NOT_FOUND` |

Contoh respons galat ilustratif dengan HTTP 404.

```json
{
  "success": false,
  "code": "NOT_FOUND",
  "message": "Cannot GET /swagger/index.html",
  "request_id": "<request-id>"
}
```

Verifikasi **PASS** pada `TestAudit_ReadEndpointsAndSwagger/swagger dan Compose`. [Route](../route/route.go), [spesifikasi Swagger](swagger.json).
