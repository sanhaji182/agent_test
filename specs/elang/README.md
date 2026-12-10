# Suite Pengujian E2E & API — E-Lang (`specs/elang`)

Suite ini dirancang langsung dari kode E-Lang (`/Volumes/Backup/php/elangnew`), dokumentasi alur (`docs-pribadi/modules/alur-role-workflow.md`), dan peta akun UAT lokal (`docs-pribadi/qa/akun-uat-lokal.md`) untuk pengujian **real browser (Google Chrome lokal)** & **real HTTP API (`net/http` + `gjson`)** dengan **4 Passive Guards anti-false-green**, pergantian sesi **multi-role estafet (`switch_auth`)**, serta pemeriksaan log harian CodeIgniter 4.

---

## 1. Checklist Keamanan & Prasyarat Wajib (Sebelum Menjalankan ke `http://localhost:8082`)

> **PERINGATAN:** Di E-Lang, bahkan membuka `GET /login` menjalankan `VisitorCounter::trackVisitor()` (menulis `visitor_counts`), dan `Simple_login::checklogin()` mencatat akses ke `pengguna_logs`.

Sebelum menjalankan suite ini ke E-Lang lokal (`http://localhost:8082`), **pastikan 4 hal ini terlebih dahulu**:

1. **Database menunjuk sandbox lokal (`elang_dev`)**:
   - Cek `/Volumes/Backup/php/elangnew/app/Config/Database.php`.
   - **JANGAN** jalankan test saat `Database::$default` masih menunjuk `10.15.36.191:6432` (dev online) atau `10.15.38.24` (produksi).
   - Pastikan blok lokal (`host.docker.internal:5434`, database `elang_dev`, user `sankhair`) aktif.
2. **Environment lokal aktif untuk lewati Cloudflare Turnstile**:
   - Pastikan `/Volumes/Backup/php/elangnew/.env` memakai `CI_ENVIRONMENT=development` (atau `testing`) dan patch lokal Turnstile terpasang (`AGENT.md` butir 16: `git apply docs-pribadi/plans/patch-lewati-captcha-lokal.patch`).
3. **Umur password akun UAT lokal (< 90 hari)**:
   - Di E-Lang, akun dengan `last_change_password` >= 90 hari otomatis dialihkan oleh `Simple_login::checklogin()` ke `/akun/akun/ganti_password`.
   - Pada snapshot `elang_dev` lokal, beberapa akun (`admin_raja`, `timmonev`, `kauppbjju`, `188233`, `kappbj`, `pp_balaikota`, `pp_jaksel`, `auditor`, `121212`) berumur >= 90 hari. Jalankan dulu SQL helper berikut **hanya pada DB lokal `elang_dev`**:
     `/Volumes/Backup/php/elangnew/docs-pribadi/plans/sql/reset-password-age-uat-lokal.sql`
4. **Verifikasi Safety Guardrail di `specs/elang/project.yaml`**:
   - `allowed_hosts`: hanya `["localhost", "127.0.0.1"]`.
   - `deny_hosts`: memblokir `10.15.36.191`, `10.15.38.24`, `10.15.34.217`, `10.15.34.189`, `10.15.34.159`, `elang-bppbj.jakarta.go.id`, dan `bppbj-dev5.jakarta.go.id`.

---

## 2. Profil Autentikasi (`auth_profiles` — 16 Profil / 13 Role Aktif + Variasi Wilayah & Pokja)

Password tidak disimpan dalam YAML. Atur melalui environment variable sebelum menjalankan CLI atau GoTest Studio:

```bash
export ELANG_PASS="password_uat_lokal"
export ELANG_PPK_TOKEN="BQ7JWM"                  # 6 karakter token satker PPK (satker 1.04.0.00.0.00.01.0000)
export ELANG_PPK_SATKER="1.04.0.00.0.00.01.0000" # opsional (default satker UAT)
export ELANG_AUDITOR_TOKEN="ZHLFJW"              # 6 karakter token audit (akun 121212 / id_pengguna_satker 183)
export ELANG_API_USER="timmonev"                 # user untuk /api/v1/login
export ELANG_API_PASS="$ELANG_PASS"
```

| Profile | Role (DB Level) | Username Default | Halaman Verifikasi | File Cache |
|---|---|---|---|---|
| `super_admin` | Super Admin (1) | `${ELANG_ADMIN_USER:-200090}` | `/dasbor` | `.auth/super_admin.json` |
| `admin` | Admin (2) | `${ELANG_ADMIN2_USER:-admin_raja}` | `/dasbor` | `.auth/admin.json` |
| `kabppbj` | Ka. BPPBJ (4) | `${ELANG_KABPPBJ_USER:-kabppbj}` | `/bppbj/pengadaan` | `.auth/kabppbj.json` |
| `tim_monev` | Tim Monev (6) | `${ELANG_TIMMONEV_USER:-timmonev}` | `/dasbor` | `.auth/tim_monev.json` |
| `ppk_satker` | PPK + Token Satker (10) | `${ELANG_PPK_USER:-120079}` | `/ppk/sirup_penyedia_baru` | `.auth/ppk_satker.json` |
| `kamanev` | Ka. Subbid M&E (15) | `${ELANG_KAMANEV_USER:-kamanev}` | `/evaluasi/pengadaan` | `.auth/kamanev.json` |
| `kauppbj` | Ka. UPPBJ Balaikota (16) | `${ELANG_KAUPPBJ_USER:-kauppbj}` | `/uppbj/pengadaan` | `.auth/kauppbj.json` |
| `kauppbj_jaksel` | Ka. UPPBJ Jaksel (16) | `${ELANG_KAUPPBJ_JS_USER:-kauppbjjs}` | `/uppbj/pengadaan` | `.auth/kauppbj_jaksel.json` |
| `katuuppbj` | Ka. TU UPPBJ Balaikota (17) | `${ELANG_KATUUPPBJ_USER:-katuuppbj}` | `/uppbj/pengadaan/tu` | `.auth/katuuppbj.json` |
| `katuuppbj_jaksel` | Ka. TU UPPBJ Jaksel (17) | `${ELANG_KATUUPPBJ_JS_USER:-katuuppbjjs}` | `/uppbj/pengadaan/tu` | `.auth/katuuppbj_jaksel.json` |
| `pokja` | Anggota Pokja BK 1 (19) | `${ELANG_POKJA_USER:-200000}` | `/pokja/pengadaan` | `.auth/pokja.json` |
| `pokja_tes` | Anggota Pokja Tes 2026 (19) | `${ELANG_POKJA_TES_USER:-200010}` | `/pokja/pengadaan` | `.auth/pokja_tes.json` |
| `support` | Support / Preset `lainnya` (20) | `${ELANG_SUPPORT_USER:-188233}` | `/dasbor` | `.auth/support.json` |
| `monev_uppbj` | Monev Ka. UPPBJ Jakpus (21) | `${ELANG_MONEV_UPPBJ_USER:-kappbj}` | `/dasbor` | `.auth/monev_uppbj.json` |
| `pp_balaikota` | Pejabat Pengadaan (22) | `${ELANG_PP_USER:-pp_balaikota}` | `/pp/pengadaan_nontender` | `.auth/pp_balaikota.json` |
| `auditor` | Auditor + Token Audit (23) | `${ELANG_AUDITOR_USER:-121212}` | `/auditor/pengadaan` | `.auth/auditor.json` |

---

## 3. Daftar Modul & Test Case (40 Skenario)

- **`public` (1)**: `elang_public_home_pages` *(rute publik aktif navbar: `/`, `/profil`, `/home/berita`, `/home/pusat_unduhan`, `/faq`, `/kontak` — tanpa `/panduan` yang nonaktif)*
- **`auth` (2)**: `elang_auth_unauthenticated_redirect`, `elang_auth_login_page_render`
- **`dasbor` (13 — seluruh 13 role aktif)**: `elang_dasbor_super_admin`, `elang_dasbor_admin_scope`, `elang_dasbor_ka_bppbj_scope`, `elang_dasbor_tim_monev_scope`, `elang_dasbor_ppk_scope`, `elang_dasbor_kasubbid_monev_scope`, `elang_dasbor_ka_uppbj_scope`, `elang_dasbor_ka_tu_uppbj_scope`, `elang_dasbor_pokja_scope`, `elang_dasbor_support_lainnya_scope`, `elang_dasbor_monev_uppbj_scope`, `elang_dasbor_pejabat_pengadaan_scope`, `elang_dasbor_auditor_scope`
- **`admin` (3)**: `elang_admin_dasbor_widget`, `elang_admin_alur_pengadaan`, `elang_e2e_dasbor_widget_simpan_verifikasi_reset` *(mutasi nyata + cek Ka. BPPBJ + self-reset via `switch_auth`)*
- **`ppk` (2)**: `elang_ppk_sirup_penyedia_2027`, `elang_ppk_daftar_pengadaan`
- **`workflow` (11)**: `elang_evaluasi_pengadaan_list`, `elang_bppbj_pengadaan_list`, `elang_uppbj_pengadaan_list`, `elang_uppbj_jaksel_pengadaan_list`, `elang_tu_uppbj_pengadaan_list` (`/uppbj/pengadaan/tu`), `elang_pokja_pengadaan_list`, `elang_pokja_tes_pengadaan_list`, `elang_pp_pengadaan_list` (`/pp/pengadaan_nontender`), `elang_auditor_pengadaan_list`, `elang_tim_monev_pengadaan_list` (`/timmonev/dasbor/monev`), `elang_monev_uppbj_pengadaan_list`
- **`alur_2027` (2)**: `elang_ep2027_estafet_multi_role` *(estafet PPK -> Ka. Subbid M&E -> Ka. BPPBJ EP3 -> Ka. UPPBJ EP11 -> Ka. TU UPPBJ -> Pokja EP11 -> Auditor EP13 via `switch_auth`)*, `elang_ep2027_isolasi_wilayah_pokja`
- **`alur_legacy` (2)**: `elang_legacy_tender_multi_role` *(TAHAP10 -> TAHAP11 -> TAHAP13.2)*, `elang_legacy_nontender_pp` *(TAHAP10.3 di `/pp/pengadaan_nontender/reviu/`)*
- **`api` (4)**: `elang_api_dasbor_unauth_401`, `elang_api_dasbor_super_admin_contract`, `elang_api_dasbor_scope_isolation_contract`, `elang_api_v1_jwt_services`

---

## 4. Cara Menjalankan (1-per-1, Bulk Auth, Estafet Multi-Role, atau Web Studio)

```bash
# Lihat semua skenario E-Lang yang terdaftar
./bin/gotest-agent list --project specs/elang

# Login & simpan cache sesi SELURUH 16 auth profile sekaligus
./bin/gotest-agent auth login --project specs/elang --all

# Atau login per profile tertentu (tonton browser dengan --headed)
./bin/gotest-agent auth login --project specs/elang --profile super_admin

# Jalankan 1 skenario dalam mode UAT (tonton Chrome klik satu per satu)
./bin/gotest-agent run --project specs/elang --case elang_e2e_dasbor_widget_simpan_verifikasi_reset --uat
./bin/gotest-agent run --project specs/elang --case elang_ep2027_estafet_multi_role --uat

# Jalankan per modul dalam mode headless
./bin/gotest-agent run --project specs/elang --module dasbor
./bin/gotest-agent run --project specs/elang --module alur_2027
./bin/gotest-agent run --project specs/elang --module alur_legacy
./bin/gotest-agent run --project specs/elang --module api

# Atau buka GoTest Studio (Web UI) untuk klik & pantau secara visual
./bin/gotest-agent ui --port 8090
```
