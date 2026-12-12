package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
	"github.com/rsas/gocasemix/backend/internal/worker/vklaim"
)

func TestD04DetailsFollowAgingFilterAndUseVKlaimEvidence(t *testing.T) {
	router, repo := setupTestRouterWithIDRG(t, false)
	may := time.Date(2099, 5, 7, 0, 0, 0, 0, time.UTC)
	for _, episode := range []simrs.SIMRSEpisode{
		{NoSEP: "TEST-RECORDED-TIDAK-LAYAK", TglPulang: may, JenisRawat: "RJ", SMFCode: "D04TEST"},
		{NoSEP: "TEST-RECORDED-LAYAK", TglPulang: may, JenisRawat: "RJ", SMFCode: "D04TEST"},
		{NoSEP: "TEST-UNMATCHED", TglPulang: may, JenisRawat: "RJ", SMFCode: "D04TEST"},
		{NoSEP: "TEST-SENT", TglPulang: may, JenisRawat: "RJ", SMFCode: "D04TEST"},
		{NoSEP: "TEST-JUNE", TglPulang: may.AddDate(0, 1, 0), JenisRawat: "RJ", SMFCode: "D04TEST"},
		{NoSEP: "TEST-PREVIOUS-YEAR", TglPulang: may.AddDate(-1, 0, 0), JenisRawat: "RJ", SMFCode: "D04TEST"},
		{NoSEP: "TEST-INPATIENT", TglPulang: may, JenisRawat: "RI", SMFCode: "D04TEST"},
		{NoSEP: "TEST-OTHER-SMF", TglPulang: may, JenisRawat: "RJ", SMFCode: "OTHER"},
	} {
		if err := repo.UpsertClaimFromSIMRS(t.Context(), episode); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.UpdateClaimFromVKlaim(t.Context(), vklaim.VKlaimRecord{
		NoSEP: "TEST-RECORDED-TIDAK-LAYAK", StatusKlaim: "TIDAK_LAYAK", TarifINACBG: 250000,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateClaimFromVKlaim(t.Context(), vklaim.VKlaimRecord{
		NoSEP: "TEST-RECORDED-LAYAK", StatusKlaim: "LAYAK", NilaiDisetujui: 450000, TarifINACBG: 450000, INACBGCode: "Q-5-44-0",
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateClaimFromEKlaim(t.Context(), eklaim.EKlaimGroupingResult{
		NoSEP: "TEST-SENT", TglKirimKlaim: &may,
	}, false); err != nil {
		t.Fatal(err)
	}

	auditor := loginAs(t, router, "spi", "CasemixRSAS2027!")
	koder := loginAs(t, router, "koder_01", "CasemixRSAS2027!")
	const endpoint = "/api/v1/dashboard/pending-aging"
	const filter = "?tahun=2099&bulan=5&jenis_rawat=RJ&smf_code=D04TEST"
	for _, check := range []struct {
		path      string
		noSEP     string
		cookies   []*http.Cookie
		status    int
		wantItems int
	}{
		{endpoint + "/claims" + filter, "", nil, http.StatusUnauthorized, 0},
		{endpoint + "/claims" + filter, "", koder, http.StatusForbidden, 0},
		{endpoint + "/claims" + filter + "&bpjs=invalid", "", auditor, http.StatusBadRequest, 0},
		{endpoint + "/claims" + filter + "&page=0", "", auditor, http.StatusBadRequest, 0},
		// Verified LAYAK / TIDAK_LAYAK claims must NOT appear in D04 aging even when tgl_kirim_klaim IS NULL (P0-1).
		{endpoint + "/claims" + filter + "&bpjs=RECORDED", "", auditor, http.StatusOK, 0},
		{endpoint + "/claims" + filter + "&bpjs=UNMATCHED", "TEST-UNMATCHED", auditor, http.StatusOK, 1},
	} {
		req := authedReq(http.MethodGet, check.path, "", check.cookies)
		req.Header.Set("X-Claim-SEP", check.noSEP)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != check.status {
			t.Fatalf("%s returned %d, want %d: %s", check.path, res.Code, check.status, res.Body.String())
		}
		if res.Code != http.StatusOK {
			continue
		}
		var response struct{ Data repository.D04DetailPage }
		if err := json.Unmarshal(res.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if res.Header().Get("Cache-Control") != "no-store" || len(response.Data.Items) != check.wantItems {
			t.Fatalf("unexpected D04 detail response for %s: %+v", check.path, response.Data)
		}
		if response.Data.Recorded != 0 || response.Data.Unmatched != 1 {
			t.Fatalf("expected recorded=0 unmatched=1 (only BELUM_KIRIM), got %+v", response.Data)
		}
		if check.wantItems == 1 {
			item := response.Data.Items[0]
			if item.NoSEP != check.noSEP || item.VKlaimSyncedAt != nil || item.StatusKlaim != "BELUM_KIRIM" {
				t.Fatalf("unexpected unmatched claim: %+v", response.Data)
			}
		}
	}

	res := httptest.NewRecorder()
	router.ServeHTTP(res, authedReq(http.MethodGet, endpoint+filter, "", auditor))
	var summary struct {
		Data struct{ D04 metrics.D04Result }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if res.Code != http.StatusOK || summary.Data.D04.TotalUnsentCount != 1 {
		t.Fatalf("unexpected D04 summary (want TotalUnsentCount=1): %s", res.Body.String())
	}
}

func TestGetMasterListsEndpoint(t *testing.T) {
	router, _ := setupTestRouterWithIDRG(t, false)

	// Unauthenticated -> 401
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/master-lists?category=SMF", nil))
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated master-lists, got %d", res.Code)
	}

	// Authenticated -> 200 with all 23 canonical SMF items via ?category=SMF and ?list_type=SMF
	cookies := loginAs(t, router, "direksi", "CasemixRSAS2027!")
	for _, path := range []string{
		"/api/v1/master-lists?category=SMF",
		"/api/v1/master-lists?list_type=smf",
		"/api/v1/master-lists",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, authedReq(http.MethodGet, path, "", cookies))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s returned %d: %s", path, rec.Code, rec.Body.String())
		}
		var env struct {
			Data []repository.MasterListRecord `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		if len(env.Data) < 23 {
			t.Fatalf("%s returned %d items, want >= 23", path, len(env.Data))
		}
		foundOrtho := false
		foundBTKV := false
		for _, item := range env.Data {
			if item.Code == "ORTHOPEDI" {
				foundOrtho = true
			}
			if item.Code == "BTKV" {
				foundBTKV = true
			}
		}
		if !foundOrtho || !foundBTKV {
			t.Fatalf("%s missing expected canonical SMFs (ORTHOPEDI=%v, BTKV=%v)", path, foundOrtho, foundBTKV)
		}
	}
}

func TestVKlaimTariffFallbackInMemoryRepository(t *testing.T) {
	repo := repository.NewMemoryRepository()
	may := time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC)
	if err := repo.UpsertClaimFromSIMRS(t.Context(), simrs.SIMRSEpisode{
		NoSEP: "SEP-FALLBACK-1", TglPulang: may, JenisRawat: "RI", SMFCode: "BEDAH", BiayaRiilRS: 5000000,
	}); err != nil {
		t.Fatal(err)
	}
	// Simulate V-Klaim update with TarifINACBG=0 but NilaiDisetujui=4200000 (defensive fallback)
	if err := repo.UpdateClaimFromVKlaim(t.Context(), vklaim.VKlaimRecord{
		NoSEP: "SEP-FALLBACK-1", StatusKlaim: "LAYAK", NilaiDisetujui: 4200000, TarifINACBG: 0, INACBGCode: "K-1-12-I",
	}); err != nil {
		t.Fatal(err)
	}

	bulan := 5
	filter := repository.DashboardFilter{Tahun: 2026, Bulan: &bulan, SMFCode: "BEDAH"}
	d01, err := repo.QueryD01Input(t.Context(), filter)
	if err != nil {
		t.Fatal(err)
	}
	if d01.TotalTarifDiajukan != 4200000 || d01.TotalNilaiDisetujui != 4200000 {
		t.Fatalf("expected D01 fallback tarif=4200000, got %+v", d01)
	}

	d02, err := repo.QueryD02Rows(t.Context(), filter)
	if err != nil || len(d02) != 1 || d02[0].Nominal != 4200000 {
		t.Fatalf("expected D02 fallback nominal=4200000, got %+v (err=%v)", d02, err)
	}

	d09, err := repo.QueryD09Rows(t.Context(), filter)
	if err != nil || len(d09) != 1 || d09[0].SumTarifINACBG != 4200000 {
		t.Fatalf("expected D09 fallback tarif=4200000, got %+v (err=%v)", d09, err)
	}

	lookup, err := repo.LookupClaimBySEP(t.Context(), "SEP-FALLBACK-1")
	if err != nil || lookup.INACBGCode != "K-1-12-I" {
		t.Fatalf("expected INACBGCode=K-1-12-I, got %+v (err=%v)", lookup, err)
	}
}
