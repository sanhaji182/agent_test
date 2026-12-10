# Template Spec E-Lang (`elang.example`)

> **PERINGATAN KEAMANAN:**
> Jangan menjalankan template ini terhadap `http://localhost:8082` sebelum konfigurasi database E-Lang dipindahkan ke **DB sandbox lokal** (mis. `elang_test` di `sankhair-postgres-local:5434`), karena konfigurasi dev saat ini menunjuk DB dev online (`10.15.36.191:6432`).

## Cara Pakai Saat Sandbox Lokal Siap
1. Salin folder ini menjadi `specs/elang/` (atau sesuaikan selector dengan modul E-Lang).
2. Set kredensial uji sandbox di environment:
   ```bash
   export ELANG_USER="username_sandbox"
   export ELANG_PASS="password_sandbox"
   export ELANG_SATKER_ID="id_satker_sandbox"
   ```
3. Login 1x & simpan session cookie ke `.auth/operator_satker.json`:
   ```bash
   ./bin/gotest-agent auth login --project specs/elang --profile operator_satker --headed
   ```
4. Jalankan 1 halaman seperti tester QA / UAT:
   ```bash
   ./bin/gotest-agent run --project specs/elang --case elang_dashboard_smoke --uat
   ```
