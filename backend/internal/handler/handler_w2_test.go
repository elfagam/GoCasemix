package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/auth"
	"github.com/rsas/gocasemix/backend/internal/config"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/worker"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
	"github.com/rsas/gocasemix/backend/internal/worker/vklaim"
)

func setupTestRouterWithIDRG(t *testing.T, enableIDRG bool) (http.Handler, *repository.MemoryRepository) {
	t.Helper()
	repo := repository.NewMemoryRepository()
	tm, err := auth.NewTokenManager("test-secret-key-at-least-32-characters-long", 15*time.Minute, 7*24*time.Hour, false)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}
	eng := worker.NewEngine(
		repo,
		simrs.NewMockAdapter(),
		eklaim.NewMockAdapter(enableIDRG),
		vklaim.NewMockAdapter(),
		worker.EngineOptions{
			EnableIDRG:       enableIDRG,
			MaxRetries:       2,
			BaseBackoff:      time.Millisecond,
			MVDebounceWindow: time.Millisecond,
		},
	)
	cfg := config.Config{
		AppEnv:             "test",
		EnableIDRG:         enableIDRG,
		CORSAllowedOrigins: []string{"http://localhost:5173"},
	}
	return NewRouter(RouterDeps{
		Config: cfg,
		Repo:   repo,
		Tokens: tm,
		Engine: eng,
	}), repo
}

func authedReq(method, path string, body string, cookies []*http.Cookie) *http.Request {
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	if ac := findCookie(cookies, auth.AccessTokenCookieName); ac != nil {
		r.AddCookie(ac)
	}
	if method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions {
		if csrf := findCookie(cookies, auth.CSRFCookieName); csrf != nil {
			r.AddCookie(csrf)
			r.Header.Set(auth.CSRFHeaderName, csrf.Value)
		}
	}
	return r
}

func TestHandler_Wave2DashboardsAndIDRGFlag(t *testing.T) {
	// 1. ENABLE_IDRG=false -> graceful fallback on D06 & fallback narrative
	routerFalse, _ := setupTestRouterWithIDRG(t, false)
	dirCookies := loginAs(t, routerFalse, "direksi", "CasemixRSAS2027!")

	for _, path := range []string{
		"/api/v1/dashboard/pending-aging",
		"/api/v1/dashboard/coding-idrg",
		"/api/v1/dashboard/dpjp-queries",
		"/api/v1/dashboard/watchlist",
	} {
		rec := httptest.NewRecorder()
		routerFalse.ServeHTTP(rec, authedReq(http.MethodGet, path, "", dirCookies))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d %s", path, rec.Code, rec.Body.String())
		}
	}

	// Verify D06 fallback when ENABLE_IDRG=false
	rec := httptest.NewRecorder()
	routerFalse.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/dashboard/coding-idrg", "", dirCookies))
	var codingResp struct {
		Data struct {
			EnableIDRG bool `json:"enable_idrg"`
			D06        struct {
				IDRGStatus          string   `json:"idrg_status"`
				SelisihTarifIDRG    *int64   `json:"selisih_tarif_idrg"`
				DampakPersentasePct *float64 `json:"dampak_persentase_pct"`
			} `json:"d06"`
			Narrative struct {
				Bullets []string `json:"bullets"`
			} `json:"narrative"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &codingResp); err != nil {
		t.Fatalf("unmarshal coding-idrg: %v", err)
	}
	if codingResp.Data.EnableIDRG {
		t.Fatal("expected enable_idrg=false")
	}
	if codingResp.Data.D06.IDRGStatus != "INACTIVE_FALLBACK" || codingResp.Data.D06.SelisihTarifIDRG != nil {
		t.Fatalf("expected INACTIVE_FALLBACK with nil selisih, got %+v", codingResp.Data.D06)
	}
	foundFallback := false
	for _, b := range codingResp.Data.Narrative.Bullets {
		if strings.Contains(b, "Simulasi iDRG belum aktif") {
			foundFallback = true
		}
	}
	if !foundFallback {
		t.Fatalf("expected fallback text in narrative bullets, got %+v", codingResp.Data.Narrative.Bullets)
	}

	// Verify Watchlist returns seeded critical/warning alerts
	rec = httptest.NewRecorder()
	routerFalse.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/dashboard/watchlist", "", dirCookies))
	var wlResp struct {
		Data struct {
			TotalCritical int `json:"total_critical"`
			TotalWarning  int `json:"total_warning"`
			Items         []struct {
				RuleCode string `json:"rule_code"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &wlResp); err != nil {
		t.Fatalf("unmarshal watchlist: %v", err)
	}
	if wlResp.Data.TotalCritical == 0 || len(wlResp.Data.Items) == 0 {
		t.Fatalf("expected seeded watchlist alerts, got %+v", wlResp.Data)
	}

	// 2. ENABLE_IDRG=true + POST /api/v1/idrg-parallel -> active D06 & D07 severity drop
	routerTrue, _ := setupTestRouterWithIDRG(t, true)
	koderCookies := loginAs(t, routerTrue, "koder_01", "CasemixRSAS2027!")

	// SEP 1801R0010127V000002 has SeverityINACBG="III", TarifINACBG=12_000_000
	parallelPayload := `{
		"no_sep": "1801R0010127V000002",
		"idrg_code": "IDRG-K112-II",
		"severity_idrg": "II",
		"tarif_idrg_simulasi": 10800000,
		"penyebab_beda": "S",
		"catatan": "Simulasi iDRG severity drop III->II"
	}`
	rec = httptest.NewRecorder()
	routerTrue.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/idrg-parallel", parallelPayload, koderCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /idrg-parallel failed: %d %s", rec.Code, rec.Body.String())
	}
	var parallelResp struct {
		Data struct {
			SelisihTarif   int64 `json:"selisih_tarif"`
			IsSeverityDrop bool  `json:"is_severity_drop"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &parallelResp); err != nil {
		t.Fatalf("unmarshal idrg-parallel: %v", err)
	}
	if parallelResp.Data.SelisihTarif != -1_200_000 || !parallelResp.Data.IsSeverityDrop {
		t.Fatalf("expected selisih=-1200000 & severity_drop=true, got %+v", parallelResp.Data)
	}

	// Query coding-idrg with ENABLE_IDRG=true
	rec = httptest.NewRecorder()
	routerTrue.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/dashboard/coding-idrg", "", koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /coding-idrg (true) failed: %d %s", rec.Code, rec.Body.String())
	}
	var activeResp struct {
		Data struct {
			EnableIDRG bool `json:"enable_idrg"`
			D06        struct {
				IDRGStatus          string   `json:"idrg_status"`
				ParalelCount        int64    `json:"paralel_count"`
				SelisihTarifIDRG    *int64   `json:"selisih_tarif_idrg"`
				DampakPersentasePct *float64 `json:"dampak_persentase_pct"`
			} `json:"d06"`
			D07 struct {
				TotalParalel      int64    `json:"total_paralel"`
				SeverityDropCount int64    `json:"severity_drop_count"`
				SeverityDropPct   *float64 `json:"severity_drop_pct"`
			} `json:"d07"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &activeResp); err != nil {
		t.Fatalf("unmarshal active coding-idrg: %v", err)
	}
	if !activeResp.Data.EnableIDRG || activeResp.Data.D06.IDRGStatus != "ACTIVE" || activeResp.Data.D06.ParalelCount != 1 {
		t.Fatalf("unexpected active D06: %+v", activeResp.Data.D06)
	}
	if activeResp.Data.D06.SelisihTarifIDRG == nil || *activeResp.Data.D06.SelisihTarifIDRG != -1_200_000 {
		t.Fatalf("expected D06 selisih=-1200000, got %v", activeResp.Data.D06.SelisihTarifIDRG)
	}
	if activeResp.Data.D07.SeverityDropCount != 1 || activeResp.Data.D07.SeverityDropPct == nil || *activeResp.Data.D07.SeverityDropPct != 100.0 {
		t.Fatalf("expected D07 drop=1 (100%%), got %+v", activeResp.Data.D07)
	}
}

func TestHandler_Wave2RBACAndKetuaSMFIsolation(t *testing.T) {
	router, _ := setupTestRouterWithIDRG(t, false)

	// KETUA_SMF (PENYAKIT_DALAM)
	ketuaCookies := loginAs(t, router, "ketua_pd", "CasemixRSAS2027!")

	// Allowed on own SMF (forced automatically)
	for _, path := range []string{
		"/api/v1/dashboard/pending-aging",
		"/api/v1/dashboard/coding-idrg",
		"/api/v1/dashboard/dpjp-queries",
		"/api/v1/dashboard/watchlist",
		"/api/v1/pendings",
		"/api/v1/disputes",
		"/api/v1/dpjp-queries",
		"/api/v1/coding-audits",
		"/api/v1/idrg-parallel",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, authedReq(http.MethodGet, path, "", ketuaCookies))
		if rec.Code != http.StatusOK {
			t.Fatalf("KETUA_SMF GET %s failed: %d %s", path, rec.Code, rec.Body.String())
		}
		var env struct {
			Meta struct {
				SMFScope string `json:"smf_scope"`
			} `json:"meta"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &env)
		if env.Meta.SMFScope != "PENYAKIT_DALAM" {
			t.Fatalf("GET %s expected smf_scope=PENYAKIT_DALAM, got %q", path, env.Meta.SMFScope)
		}
	}

	// Forbidden when requesting another SMF
	for _, path := range []string{
		"/api/v1/dashboard/pending-aging?smf_code=BEDAH",
		"/api/v1/dashboard/coding-idrg?smf_code=BEDAH",
		"/api/v1/dashboard/dpjp-queries?smf_code=BEDAH",
		"/api/v1/pendings?smf_code=BEDAH",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, authedReq(http.MethodGet, path, "", ketuaCookies))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for KETUA_SMF on %s, got %d", path, rec.Code)
		}
	}

	// KEUANGAN forbidden on coding-idrg, dpjp-queries, and operational writes
	keuCookies := loginAs(t, router, "keuangan", "CasemixRSAS2027!")
	for _, path := range []string{"/api/v1/dashboard/coding-idrg", "/api/v1/dashboard/dpjp-queries"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, authedReq(http.MethodGet, path, "", keuCookies))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for KEUANGAN on %s, got %d", path, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/pendings", `{}`, keuCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for KEUANGAN POST /pendings, got %d", rec.Code)
	}

	// KODER forbidden from POST /coding-audits (only KEPALA_PENJAMINAN & VERIFIKATOR)
	koderCookies := loginAs(t, router, "koder_01", "CasemixRSAS2027!")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/coding-audits", `{"tahun":2027,"bulan":1,"kode_koder":"KDR-01","smf_code":"BEDAH","sampel":10,"benar":10}`, koderCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for KODER POST /coding-audits, got %d", rec.Code)
	}
}

func TestHandler_Wave2OperationalCRUDAndAuditLogs(t *testing.T) {
	router, repo := setupTestRouterWithIDRG(t, true)
	verifCookies := loginAs(t, router, "verifikator", "CasemixRSAS2027!")
	auditBefore := repo.AuditLogsCount()

	// 1. POST /api/v1/pendings (MEDIS -> 5 business days tenggat_internal & 2 business days tenggat_telaah_dpjp)
	// 2027-01-08 (Fri) -> telaah 2027-01-12 (Tue), internal 2027-01-15 (Fri)
	pendingPayload := `{
		"no_sep": "1801R0010127V000001",
		"tgl_umpan_balik": "2027-01-08",
		"kategori": "MEDIS",
		"penyebab": "INDIKASI_RANAP",
		"unit_asal": "RAWAT_INAP",
		"pic_name": "dr. PD PIC"
	}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/pendings", pendingPayload, verifCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /pendings failed: %d %s", rec.Code, rec.Body.String())
	}
	var pendResp struct {
		Data repository.ClaimPendingRecord `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &pendResp); err != nil {
		t.Fatalf("unmarshal pending: %v", err)
	}
	if pendResp.Data.TenggatInternal != "2027-01-15" {
		t.Fatalf("expected tenggat_internal=2027-01-15, got %s", pendResp.Data.TenggatInternal)
	}
	if pendResp.Data.TenggatTelaahDPJP == nil || *pendResp.Data.TenggatTelaahDPJP != "2027-01-12" {
		t.Fatalf("expected tenggat_telaah_dpjp=2027-01-12, got %v", pendResp.Data.TenggatTelaahDPJP)
	}

	// PATCH /api/v1/pendings/{id}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, fmt.Sprintf("/api/v1/pendings/%d", pendResp.Data.ID), `{"tgl_selesai":"2027-01-14","hasil":"LAYAK_PENUH"}`, verifCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /pendings failed: %d %s", rec.Code, rec.Body.String())
	}

	// Reopening pending back to TERBUKA must clear tgl_selesai
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, fmt.Sprintf("/api/v1/pendings/%d", pendResp.Data.ID), `{"hasil":"TERBUKA"}`, verifCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /pendings reopen failed: %d %s", rec.Code, rec.Body.String())
	}
	var pendReopen struct {
		Data repository.ClaimPendingRecord `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pendReopen)
	if pendReopen.Data.TglSelesai != nil {
		t.Fatalf("expected tgl_selesai=nil when hasil reverted to TERBUKA, got %v", *pendReopen.Data.TglSelesai)
	}

	// 2. POST & PATCH /api/v1/disputes
	disputePayload := `{
		"no_sep": "1801R0010127V000002",
		"tgl_ajukan": "2027-01-10",
		"pokok_perbedaan": "Interpretasi komplikasi bedah",
		"smf_code": "BEDAH",
		"jumlah_kasus": 1,
		"nilai_diajukan": 12000000,
		"tingkat": "TKMKB_CABANG"
	}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/disputes", disputePayload, verifCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /disputes failed: %d %s", rec.Code, rec.Body.String())
	}
	var dispResp struct {
		Data repository.ClaimDisputeRecord `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &dispResp)

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, fmt.Sprintf("/api/v1/disputes/%d", dispResp.Data.ID), `{"status":"DISETUJUI_PENUH","nilai_disetujui":12000000,"tgl_keputusan":"2027-02-01"}`, verifCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /disputes failed: %d %s", rec.Code, rec.Body.String())
	}

	// Reopening dispute back to PROSES must clear tgl_keputusan
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, fmt.Sprintf("/api/v1/disputes/%d", dispResp.Data.ID), `{"status":"PROSES"}`, verifCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /disputes reopen failed: %d %s", rec.Code, rec.Body.String())
	}
	var dispReopen struct {
		Data repository.ClaimDisputeRecord `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &dispReopen)
	if dispReopen.Data.TglKeputusan != nil {
		t.Fatalf("expected tgl_keputusan=nil when status reverted to PROSES, got %v", *dispReopen.Data.TglKeputusan)
	}

	// 3. POST & PATCH /api/v1/dpjp-queries (auto-computes durasi_jam & tepat_waktu_48j)
	askTime := time.Date(2027, 1, 10, 8, 0, 0, 0, time.UTC)
	ansTime := askTime.Add(24 * time.Hour)
	qPayload := fmt.Sprintf(`{"no_sep":"1801R0010127V000001","waktu_query":"%s","isu":"Klarifikasi diagnosis sekunder"}`, askTime.Format(time.RFC3339))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/dpjp-queries", qPayload, verifCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /dpjp-queries failed: %d %s", rec.Code, rec.Body.String())
	}
	var qResp struct {
		Data repository.DPJPQueryRecord `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &qResp)

	patchQ := fmt.Sprintf(`{"waktu_jawab":"%s","kode_berubah":true}`, ansTime.Format(time.RFC3339))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, fmt.Sprintf("/api/v1/dpjp-queries/%d", qResp.Data.ID), patchQ, verifCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /dpjp-queries failed: %d %s", rec.Code, rec.Body.String())
	}
	var qPatched struct {
		Data repository.DPJPQueryRecord `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &qPatched)
	if qPatched.Data.DurasiJam == nil || *qPatched.Data.DurasiJam != 24.0 || qPatched.Data.TepatWaktu48j == nil || !*qPatched.Data.TepatWaktu48j {
		t.Fatalf("expected durasi_jam=24.0 & tepat_waktu_48j=true, got %+v", qPatched.Data)
	}

	// 4. POST /api/v1/coding-audits (requires smf_code per C1)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/coding-audits", `{"tahun":2027,"bulan":2,"kode_koder":"KDR-03","sampel":30,"benar":28}`, verifCookies))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when smf_code missing on coding-audits, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/coding-audits", `{"tahun":2027,"bulan":2,"kode_koder":"KDR-03","smf_code":"ANAK","sampel":30,"benar":28,"salah_berdampak_tarif":1}`, verifCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /coding-audits failed: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Verify all 9 mutations recorded immutable audit_logs
	auditDelta := repo.AuditLogsCount() - auditBefore
	if auditDelta != 9 {
		t.Fatalf("expected 9 audit_logs entries for CRUD mutations, got %d", auditDelta)
	}
}
