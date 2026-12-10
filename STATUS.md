# MaternalCare — Status Deployment

Terakhir diperbarui: 2026-12-10

## Ringkasan

| Komponen | Lokasi | Status |
|---|---|---|
| Go Fiber API | `https://api.maulana-gandawijaya.my.id` | **Live** |
| PostgreSQL | Docker container `maternalcare-db` | **Berjalan** |
| Next.js Web | `https://maternalcare.maulana-gandawijaya.my.id` | **Live** |
| Cloudflare Tunnel | `cloudflared-9router` ingress rules | **Live** |
| Flutter Mobile | `D:\source\flutter\maternalcare_v1.0` | Siap build |

## Akses publik

```
https://maternalcare.maulana-gandawijaya.my.id   Web dashboard
https://api.maulana-gandawijaya.my.id            REST API
```

HTTPS disediakan oleh Cloudflare (edge TLS). Tidak perlu certbot.

## Verifikasi (semua lolos)

Diuji melalui domain publik HTTPS:

```
web /                     200     api /health                200
web /auth/login           200     api /pasien (tanpa token)  401
web /auth/register        200     POST /auth/login           JWT
web /dashboard            200     GET /pasien (token)        200
web /pasien               200     GET /dashboard/stats       200
web /monitoring           200     GET /auth/me               200
web /laporan              200
web /profile              200
```

Keamanan teruji: tanpa token → 401, token palsu → 401, health publik → 200.

## Akun default

Satu akun `admin` sudah di-seed di database. Kata sandi awalnya dicatat
terpisah oleh pemilik deployment dan **tidak disimpan di repo ini**.

> Segera ganti kata sandi setelah login pertama.

## Endpoint API

| Method | Path | Auth |
|---|---|---|
| GET | `/health` | publik |
| POST | `/api/v1/auth/login` | publik |
| POST | `/api/v1/auth/register` | publik |
| GET | `/api/v1/auth/me` | Bearer |
| GET | `/api/v1/dashboard/stats` | Bearer |
| GET/POST | `/api/v1/pasien` | Bearer |
| GET/PUT/DELETE | `/api/v1/pasien/:id` | Bearer |
| GET/POST | `/api/v1/pasien/:id/monitoring` | Bearer |

## Yang masih perlu tindakan manual

### Rotasi kredensial (disarankan)

Kredensial deployment pernah masuk ke commit Git publik sebelum history
di-rewrite. File sudah dihapus dari repo dan history, tetapi nilainya
sempat terlihat publik. Pemilik deployment memutuskan untuk tidak
merotasi — catat sebagai risiko yang diterima.

Nginx kini memakai `default_server` sehingga akses lewat IP langsung
tidak lagi meneruskan `Host` sembarang ke aplikasi (mitigasi bypass
Host header).

## Mobile

```bash
cd D:\source\flutter\maternalcare_v1.0
flutter pub get
flutter run                                    # produksi (default)
flutter run --dart-define=API_BASE_URL=http://10.0.2.2:8090/api/v1   # lokal
```

## Deploy ulang

```bash
# API + Web
cd D:/source/next/maternalcare && npm run build
cd D:/source/golang/maternalcareapi
VPS_PASSWORD=<rahasia> python scripts/deploy.py
```

Kredensial hanya dibaca dari environment variable; tidak ada yang tersimpan di repo.
