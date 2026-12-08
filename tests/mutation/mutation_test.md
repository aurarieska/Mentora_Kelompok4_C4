# Mutation test Mentora

Pengujian dijalankan dengan Go 1.26 di kontainer Linux. Tes bertag `integration` memakai PostgreSQL 16 dan Redis 7.4 terisolasi, termasuk migrasi 001–010. Setiap mutasi diuji sendiri melalui `go test -overlay` pada runner Linux. Perintah baseline dan pemulihan menggunakan argumen yang sama tanpa `-overlay`. File pengganti dan JSON overlay dihapus setelah setiap kasus. Checksum file workspace diverifikasi sama sebelum dan sesudah pengujian.

| Mutasi | File dan fungsi | Asli | Mutasi sementara | Test | Sebelum | Aktif | Sesudah |
|---|---|---|---|---|---|---|---|
| M1 | `app/service/mentor_rules.go` · `ValidateQuotaChange` | `newQuota < enrolled` | `newQuota <= enrolled` | `TestValidateQuotaChange` | PASS | FAIL | PASS |
| M2 | `app/service/mentor_rules.go` · `FallbackOrder` | `cmp.Compare(a.ID, b.ID)` | `cmp.Compare(b.ID, a.ID)` | `TestFallbackOrder` | PASS | FAIL | PASS |
| M3 | `app/repository/mentor_repository.go` · `TryIncrement` | `AND enrolled_count < quota` | Predikat kuota dihapus | `TestEnroll_LastSlotRace` | PASS | FAIL | PASS |
| M4 | `app/repository/mentor_repository.go` · `UpdateQuota` | `AND version = $3` | `AND $3::int IS NOT NULL`, agar parameter tetap terikat tanpa membandingkan versi | `TestUpdateQuota_VersionConflict` | PASS | FAIL | PASS |
| M5 | `app/repository/notification_repository.go` · `Claim` | `ON CONFLICT (outbox_id, user_id) DO NOTHING` | Klausa konflik dihapus | `TestNotification_ClaimedOnceEach` | PASS | FAIL | PASS |

## Perintah dan bukti aktual

Perintah berikut dijalankan dari root workspace dalam runner test. Untuk baseline dan sesudah pemulihan, hilangkan `-overlay` beserta path-nya.

```sh
go test -overlay /tmp/mentora-M1.json -race ./app/service/ -run '^TestValidateQuotaChange$' -count=1 -v
go test -overlay /tmp/mentora-M2.json -race ./app/service/ -run '^TestFallbackOrder$' -count=1 -v
go test -overlay /tmp/mentora-M3.json -tags=integration -race ./tests/integration/ -run '^TestEnroll_LastSlotRace$' -count=1 -v
go test -overlay /tmp/mentora-M4.json -tags=integration -race ./tests/integration/ -run '^TestUpdateQuota_VersionConflict$' -count=1 -v
go test -overlay /tmp/mentora-M5.json -tags=integration -race ./tests/integration/ -run '^TestNotification_ClaimedOnceEach$' -count=1 -v
```

- **M1**. `ValidateQuotaChange(6, 6) = kuota tidak boleh kurang dari jumlah peserta saat ini, want <nil>`. Tes mendeteksi penolakan kuota yang sama dengan jumlah peserta.
- **M2**. `FallbackOrder ids = [6 5 3 2], want [6 3 5 2]`. Pada kasus semua mentor penuh, hasil mutasi `[3 2]` dengan ekspektasi `[2 3]`. Tes mendeteksi urutan ID seri yang terbalik.
- **M3**. `HTTP status = 500 (INTERNAL_ERROR), want 409 (CATEGORY_FULL)`. CHECK kuota database dipertahankan. Pada kode asli dan setelah pemulihan, hasilnya `201=1 409 CATEGORY_FULL=9 enrolled_count=1 enrollments=1 outbox=1`.
- **M4**. `HTTP status = 200 (), want 409 (VERSION_CONFLICT)`. Request kedua dengan versi usang diterima saat pembandingan versi ditiadakan.
- **M5**. `HandleSend replay 2: duplicate record`. Tanpa klausa konflik, replay kedua mengembalikan galat; kode asli menerima replay dan menyimpan satu notifikasi serta satu pengiriman untuk tiap penerima.

Kelima tes mendeteksi perubahan perilaku yang ditargetkan. Tes yang sama kembali lulus setelah overlay dilepas.

## Verifikasi ulang pada final audit

Kelima mutasi dijalankan satu per satu di runner Linux melalui Go overlay. Kode asli dan kode sesudah overlay dilepas lulus pada setiap skenario. SHA-256 berkas target workspace diperiksa sebelum dan sesudah pengujian. PostgreSQL mempertahankan seluruh constraint selama mutasi integrasi.

| Mutasi | Assertion yang gagal selama overlay aktif |
|---|---|
| M1 | `ValidateQuotaChange(6, 6)` semestinya mengembalikan `nil`. |
| M2 | Urutan seri berubah menjadi `[6 5 3 2]` dari `[6 3 5 2]`. |
| M3 | HTTP `500 INTERNAL_ERROR` diterima ketika kontrak mengharuskan `409 CATEGORY_FULL`. |
| M4 | HTTP `200` diterima untuk versi usang ketika kontrak mengharuskan `409 VERSION_CONFLICT`. |
| M5 | Pengulangan pengiriman menghasilkan `duplicate record` pada replay kedua. |

Setelah M3 dipulihkan, satu request mendapat HTTP 201 dan sembilan mendapat `409 CATEGORY_FULL`. PostgreSQL menyimpan jumlah peserta, enrollment, dan outbox masing-masing satu baris untuk skenario itu.
