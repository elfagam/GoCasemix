# Master PRD Blueprint — Modul Manajemen User, Ganti/Reset Password, Sinkronisasi Role `SPI`, & Login Rate-Limit

- **Status**: READY_FOR_EXECUTION
- **Target Repo**: `/Users/elfagam/gocasemix`
- **DB Migration Required**: **NONE (Zero DDL)** — seluruh kolom (`employee_code`, `frm024_ref`, `last_access_review_at`, `created_at`, `updated_at`, `smf_code`, `kode_koder`, `is_active`, `last_login_at`) sudah tersedia pada tabel `users` dan `user_refresh_tokens` (`000001_init_schema.up.sql`), dan role `SPI` sudah dijamin oleh `cmd/bootstrap/main.go`.
- **Governance Invariants**: Zero PII (hanya akun sistem FRM-024/REG-024), Zero `password_hash` exposure pada semua respons API & audit log, Dual Repository Parity (`PostgresRepository` + `MemoryRepository`), Argon2id hashing, CSRF protection aktif.

---

## 1. Architecture & Security Invariants

1. **RBAC (`backend/internal/auth/rbac.go`)**:
   - Tambahkan `PermUsersManage Permission = "users:manage"` secara eksklusif pada `RoleAdminIT`.
   - Semua endpoint `/api/v1/users*` dilindungi `authMW` + `middleware.RequirePermission(auth.PermUsersManage)` (hanya `ADMIN_IT`).
   - Endpoint `POST /api/v1/auth/change-password` dilindungi `authMW` (semua user terautentikasi, termasuk `KETUA_SMF`, `KODER`, `SPI`, dll.).
2. **Password Policy (`backend/internal/auth/password.go`)**:
   - Tambah `ValidatePasswordPolicy(password string) error`: minimal **10 karakter**, mengandung minimal 1 huruf besar (`A-Z`), 1 huruf kecil (`a-z`), dan 1 angka (`0-9`).
   - Diterapkan pada: `POST /api/v1/users`, `POST /api/v1/users/{id}/reset-password`, dan `POST /api/v1/auth/change-password`.
3. **Session Revocation (`user_refresh_tokens`)**:
   - `RevokeAllUserRefreshTokens(ctx, userID)` menandai seluruh refresh token aktif (`revoked_at IS NULL`) milik `userID` menjadi `revoked_at = NOW()`.
   - Wajib dipanggil saat:
     - Admin melakukan reset password target user (`POST /api/v1/users/{id}/reset-password`).
     - Admin menonaktifkan user (`PATCH /api/v1/users/{id}` dengan `is_active: false`).
     - User mengganti password sendiri (`POST /api/v1/auth/change-password`) — cabut seluruh refresh token lama (atau cabut semua lalu terbitkan sesi baru agar perangkat lain otomatis logout).
4. **Anti-Lockout & Last-Admin Guard**:
   - `ADMIN_IT` dilarang menonaktifkan akun dirinya sendiri (`id == actor.UserID && is_active == false` -> `400 CANNOT_DEACTIVATE_SELF`).
   - `ADMIN_IT` dilarang menurunkan role dirinya sendiri (`role_code != ADMIN_IT`) atau menonaktifkan akun `ADMIN_IT` jika jumlah `ADMIN_IT` aktif tersisa `<= 1` (`409 LAST_ADMIN_PROTECTED`).
5. **Login Rate-Limiter (`backend/internal/middleware/ratelimit.go`)**:
   - Thread-safe (`sync.Mutex`) in-memory sliding/fixed-window limiter pada `POST /api/v1/auth/login`.
   - Key: `fmt.Sprintf("%s|%s", middleware.ClientIP(r), strings.ToLower(username))`.
   - Batas: **10 percobaan gagal per 15 menit** -> tolak dengan HTTP `429 TOO_MANY_REQUESTS`, header `Retry-After: <seconds>`, dan error code `RATE_LIMITED`.
   - Reset counter otomatis saat login berhasil; lakukan pembersihan entri kedaluwarsa secara malas (*lazy sweep*) agar memori tetap bounded.
6. **Immutable Audit Trail (`audit_logs`)**:
   - Catat aksi `USER_CREATE`, `USER_UPDATE`, `USER_DEACTIVATE`, `USER_RESET_PASSWORD`, dan `CHANGE_PASSWORD`.
   - **HARD INVARIANT**: Dilarang keras menyimpan `password`, `current_password`, `new_password`, atau `password_hash` di `before_state` / `after_state`.
7. **Sinkronisasi Role `SPI` pada Frontend**:
   - Selaraskan `RoleCode` (`frontend/src/types/casemix.ts`), `ROLE_LABELS` (`frontend/src/lib/format.ts`), serta `ALL_ROLES`, `ROUTE_ROLE_MATRIX`, dan `D10_RECONCILIATION_ROLES` (`frontend/src/stores/auth.ts`) agar menyertakan `'SPI'` konsisten dengan `backend/internal/auth/rbac.go` (akses baca: `ringkasan`, `pending-umur`, `koding-idrg`, `query-dpjp`, `biaya-rekonsiliasi` termasuk panel D10, dan `audit-sdm`; tanpa akses `users`).

---

## 2. Data Model & REST API Contract

### 2.1 Repository Types (`backend/internal/repository/repository.go`)
Perluas `UserRecord` (tetap `PasswordHash string json:"-"`):
- `ID int64`, `Username string`, `FullName string`, `EmployeeCode *string`, `PasswordHash string (json:"-")`, `RoleCode string`, `SMFCode *string`, `KodeKoder *string`, `IsActive bool`, `FRM024Ref *string`, `LastLoginAt *time.Time`, `LastAccessReviewAt *time.Time`, `CreatedAt time.Time`, `UpdatedAt time.Time`.

Tambahkan struct & method pada interface `Repository`:
- `UserFilter { Search string; RoleCode string; IsActive *bool }`
- `CreateUserInput { Username, FullName, PasswordHash, RoleCode string; EmployeeCode, SMFCode, KodeKoder, FRM024Ref *string; IsActive bool }`
- `UpdateUserInput { FullName *string; EmployeeCode **string; RoleCode *string; SMFCode **string; KodeKoder **string; IsActive *bool; FRM024Ref **string; LastAccessReviewAt **time.Time }` (atau struct eksplisit dengan field pointer/normalized values)
- Methods (dual parity `PostgresRepository` & `MemoryRepository`):
  - `ListUsers(ctx context.Context, filter UserFilter) ([]UserRecord, error)`
  - `CreateUser(ctx context.Context, input CreateUserInput) (*UserRecord, error)` (unique username -> `ErrConflict`)
  - `UpdateUser(ctx context.Context, id int64, input UpdateUserInput) (*UserRecord, error)`
  - `UpdateUserPassword(ctx context.Context, id int64, newHash string) error`
  - `CountActiveUsersByRole(ctx context.Context, roleCode string) (int, error)`
  - `RevokeAllUserRefreshTokens(ctx context.Context, userID int64) error`

### 2.2 REST Endpoints (`backend/internal/handler/users.go`, `auth.go`, `router.go`)

| Method & Path | Auth / RBAC | Ringkasan Perilaku & Status Code |
|---|---|---|
| `GET /api/v1/users` | `ADMIN_IT` (`PermUsersManage`) | Query `?search=&role_code=&is_active=`. Return `{ users: UserRecord[], summary: { total, active, inactive, role_counts } }`. Tidak pernah mengembalikan `password_hash`. |
| `POST /api/v1/users` | `ADMIN_IT` (`PermUsersManage`) | Validasi username (`^[a-zA-Z0-9._-]{3,64}$`), `full_name`, `role_code` valid (`auth.IsValidRole`), `KETUA_SMF` wajib `smf_code`, `ValidatePasswordPolicy`, Argon2id hash. Duplikat -> `409 CONFLICT`. Audit: `USER_CREATE`. Return `201 Created`. |
| `PATCH /api/v1/users/{id}` | `ADMIN_IT` (`PermUsersManage`) | Update `full_name`, `employee_code`, `role_code`, `smf_code`, `kode_koder`, `is_active`, `frm024_ref`, `last_access_review_at`. Validasi `KETUA_SMF` -> `smf_code` wajib; enforce Anti-Lockout & Last-Admin Guard. Jika `is_active` berubah ke `false` -> `RevokeAllUserRefreshTokens` + audit `USER_DEACTIVATE`, selain itu audit `USER_UPDATE`. Return `200 OK`. |
| `POST /api/v1/users/{id}/reset-password` | `ADMIN_IT` (`PermUsersManage`) | Body `{ new_password }`. Validasi `ValidatePasswordPolicy`, hash Argon2id, `UpdateUserPassword`, `RevokeAllUserRefreshTokens`, audit `USER_RESET_PASSWORD`. Return `200 OK`. |
| `POST /api/v1/auth/change-password` | Authenticated (All Roles) | Body `{ current_password, new_password }`. Verifikasi `current_password` via `auth.VerifyPassword` (salah -> `401 INVALID_CURRENT_PASSWORD`), validasi `ValidatePasswordPolicy(new_password)`, tolak jika sama dengan password lama (`400 SAME_PASSWORD`), update hash, cabut seluruh refresh token aktif (`RevokeAllUserRefreshTokens`), audit `CHANGE_PASSWORD`. Return `200 OK`. |

---

## 3. Executable Phased Plan

### Phase 1 — Backend: User Management, Password Policy, Session Revocation & Login Rate-Limit
- [x] **1.1 RBAC & Password Policy**: Tambah `PermUsersManage` untuk `RoleAdminIT` di `backend/internal/auth/rbac.go`; tambah `ValidatePasswordPolicy` di `backend/internal/auth/password.go` beserta unit test.
- [x] **1.2 Repository Dual Parity**: Perluas `UserRecord` dan implementasikan `ListUsers`, `CreateUser`, `UpdateUser`, `UpdateUserPassword`, `CountActiveUsersByRole`, `RevokeAllUserRefreshTokens` pada `backend/internal/repository/repository.go`, `postgres.go`, dan `memory.go` (pastikan `GetUserByUsername` & `GetUserByID` ikut scan kolom baru).
- [x] **1.3 Login Rate-Limiter**: Buat `backend/internal/middleware/ratelimit.go` (10 gagal / 15 menit per IP+username, `Retry-After`, reset saat sukses, lazy cleanup, thread-safe `sync.Mutex`) dan integrasikan ke `AuthHandler.Login` di `backend/internal/handler/auth.go`.
- [x] **1.4 User Management & Change Password Handlers**: Buat `backend/internal/handler/users.go` (`ListUsers`, `CreateUser`, `UpdateUser`, `ResetPassword`), tambah `ChangePassword` pada `backend/internal/handler/auth.go`, dan daftarkan seluruh route pada `backend/internal/handler/router.go`.
- [x] **1.5 Backend Tests**: Tambah unit & HTTP integration tests (`backend/internal/handler/users_test.go`, `backend/internal/middleware/ratelimit_test.go`) mencakup RBAC (`ADMIN_IT` 200 vs non-admin 403), `409` duplicate username, `KETUA_SMF` `smf_code` guard, Last-Admin guard, refresh token revocation pasca reset/change/deactivate, rate-limit `429` + reset on success, dan verifikasi nol `password_hash` pada JSON response. Jalankan `go test -race -count=1 ./...`.

### Phase 2 — Frontend: Manajemen User UI, Ganti Sandi Mandiri & Sinkronisasi Role `SPI`
- [x] **2.1 Types, Labels & RBAC Sync (`SPI` + `users`)**:
  - Update `RoleCode` (tambah `'SPI'`), `TabRouteName` (tambah `'users'`), dan kontrak DTO (`ManagedUser`, `UserListResponse`, `CreateUserPayload`, `UpdateUserPayload`, `ResetPasswordPayload`, `ChangePasswordPayload`) di `frontend/src/types/casemix.ts`.
  - Tambah `SPI: 'SPI (Pengawas Internal)'` di `ROLE_LABELS` (`frontend/src/lib/format.ts`).
  - Update `ALL_ROLES`, `ROUTE_ROLE_MATRIX` (termasuk `'SPI'` di tab analitik dan `users: ['ADMIN_IT']`), dan `D10_RECONCILIATION_ROLES` (tambah `'SPI'`) di `frontend/src/stores/auth.ts`.
- [x] **2.2 API Client (`frontend/src/lib/api.ts`)**: Tambah `fetchUsersApi`, `createUserApi`, `updateUserApi`, `resetUserPasswordApi`, dan `changePasswordApi`.
- [x] **2.3 Router & Shell Navigation**:
  - Tambah route `/manajemen-user` (`name: 'users'`, `ADMIN_IT` only) di `frontend/src/router/index.ts`.
  - Tambah menu navigasi **Manajemen User** di `frontend/src/layouts/AppShell.vue` (hanya tampil untuk `ADMIN_IT`) dan tombol **Ganti Sandi** di panel profil user `AppShell.vue` untuk semua user terautentikasi.
- [x] **2.4 Views & Modals**:
  - Buat `frontend/src/views/ManajemenUserView.vue`: KPI summary cards (`Total User`, `Aktif`, `Nonaktif`, `Jumlah Role`), filter bar (search username/nama, filter role, filter status), tabel user (`Username`, `Nama Lengkap & NIP`, `Role`, `SMF / Kode Koder`, `Ref FRM-024`, `Login Terakhir`, `Status`, aksi `Edit`, `Reset Sandi`, `Aktifkan/Nonaktifkan`), serta modal **Tambah User**, **Edit User** (SMF dropdown dari `appStore.smfOptions` wajib saat `role_code === 'KETUA_SMF'`, input `kode_koder` tampil saat `role_code === 'KODER'`), dan **Reset Sandi**.
  - Buat `frontend/src/components/ChangePasswordModal.vue` dengan validasi client-side policy (min 10 karakter, huruf besar, huruf kecil, angka, konfirmasi sandi) dan feedback sukses/error dari API.
- [x] **2.5 Frontend Verification**: Jalankan `npx vue-tsc --noEmit -p tsconfig.app.json && npm run build` (0 error).

### Phase 3 — Docker Rebuild, Live E2E Verification & Security Audit
- [x] **3.1 Container Rebuild**: Rebuild dan restart service `api` dan `frontend` via Docker Compose.
- [x] **3.2 Live API & RBAC E2E Verification**:
  - Login `admin_it` -> `GET /api/v1/users` returns `200 OK` dan payload tidak mengandung string `password_hash`.
  - Login `koder_01` -> `GET /api/v1/users` returns `403 FORBIDDEN`.
  - Uji `POST /api/v1/auth/change-password` validasi policy (`400` untuk sandi lemah) dan verifikasi `current_password` salah (`401`).
  - Uji `POST /api/v1/users` + `PATCH /api/v1/users/{id}` + `POST /api/v1/users/{id}/reset-password` (dan bersihkan/nonaktifkan user uji atau biarkan state bersih).
  - Uji rate limiter pada akun dummy/non-existent atau akun uji hingga `429 TOO_MANY_REQUESTS` + `Retry-After`.
  - Cek frontend route `/manajemen-user` returns `200 OK` via Nginx/SPA server.
- [x] **3.3 Security & Regression Audit**: Konfirmasi tidak ada kebocoran `password_hash`, audit log tercatat tanpa credential, dan seluruh test suite hijau.

---

## 4. Verification Commands (Hard Gate 3)

```bash
# Phase 1 — Backend
cd /Users/elfagam/gocasemix/backend && go test -race -count=1 ./...

# Phase 2 — Frontend
cd /Users/elfagam/gocasemix/frontend && npx vue-tsc --noEmit -p tsconfig.app.json && npm run build

# Phase 3 — Docker & Live Smoke
cd /Users/elfagam/gocasemix && docker compose up -d --build api frontend
```
