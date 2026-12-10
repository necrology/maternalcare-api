# MaternalCare — Status Deployment

Terakhir diperbarui: 2026-12-10

## Ringkasan

| Komponen | Lokasi | Status |
|---|---|---|
| Go Fiber API | VPS `127.0.0.1:8090` (systemd `maternalcare-api`) | **Berjalan** |
| PostgreSQL | Docker container `maternalcare-db`, `127.0.0.1:55432` | **Berjalan** |
| Next.js Web | VPS `127.0.0.1:3010` (systemd `maternalcare-web`) | **Berjalan** |
| Nginx | Port 80, routing by Host header | **Berjalan** |
| Flutter Mobile | `D:\source\flutter\maternalcare_v1.0` | Siap build |

## Verifikasi (semua lolos)

```
web /                  200      api /health               200
web /auth/login        200      api /pasien (tanpa token) 401
web /auth/register     200      POST /auth/login          JWT
web /dashboard         200      GET /pasien (token)       200
web /pasien            200      GET /dashboard/stats      200
web /monitoring        200      POST /pasien              201
web /laporan           200      POST /pasien/:id/monitoring 201
web /profile           200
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

### 1. DNS Cloudflare (wajib)

Tambahkan dua A record di zona `maulana-gandawijaya.my.id` yang menunjuk
ke IP publik server VPS:

```
api.maulana-gandawijaya.my.id             A   <IP_VPS>   (Proxy: ON)
maternalcare.maulana-gandawijaya.my.id    A   <IP_VPS>   (Proxy: ON)
```

Saat ini kedua record belum ada (`NXDOMAIN`).

### 2. Sertifikat HTTPS

Setelah DNS aktif, jalankan di server:

```bash
certbot --nginx -d maternalcare.maulana-gandawijaya.my.id \
               -d api.maulana-gandawijaya.my.id
```

Nginx sudah dikonfigurasi untuk kedua host; certbot hanya menambahkan TLS.

### 3. Rotasi kredensial (PENTING)

Kredensial deployment pernah masuk ke commit Git publik sebelum history
di-rewrite. Walau file sudah dihapus, **anggap nilainya sudah bocor**:

- Ganti password root server
- Ganti password database
- Ganti `JWT_SECRET` di environment API, lalu restart service
- Cabut & buat ulang GitHub token yang dipakai push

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
