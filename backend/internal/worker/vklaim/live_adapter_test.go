package vklaim

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/config"
	"github.com/rsas/gocasemix/backend/internal/crypto"
)

func TestLiveAdapterFetchClaimMonitoringZeroPII(t *testing.T) {
	const (
		consID    = "12345"
		secretKey = "bpjs-secret-key-test"
		userKey   = "bpjs-user-key-test"
	)
	fixedNow := time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)
	expectedTS := strconv.FormatInt(fixedNow.Unix(), 10)
	expectedSig := crypto.GenerateVKlaimSignature(consID, secretKey, expectedTS)

	var seenPaths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Header.Get("X-cons-id") != consID ||
			r.Header.Get("X-timestamp") != expectedTS ||
			r.Header.Get("X-signature") != expectedSig ||
			r.Header.Get("user_key") != userKey {
			http.Error(w, "invalid bpjs headers", http.StatusUnauthorized)
			return
		}
		seenPaths = append(seenPaths, r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/1/Status/1":
			// Status 1: empty (code 201) should not fail Status 2 or 3
			_ = json.NewEncoder(w).Encode(map[string]any{
				"metaData": map[string]string{"code": "201", "message": "Data tidak ditemukan"},
				"response": nil,
			})
		case "/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/1/Status/2":
			// Status 2 may contain pending and ineligible claims.
			plain := `{
				"klaim": [
					{
						"noSEP": "1801R0010127V000502",
						"status": "2#Klaim Pending",
						"tglVerifikasi": "2027-01-16",
						"biaya": {"bySetujui": "0"},
						"peserta": {"nama": "PII SHOULD BE STRIPPED", "noKartu": "000999", "noMR": "RM-1"}
					},
					{
						"noSEP": "1801R0010127V000503",
						"status": "4#Klaim Tidak Layak",
						"tglVerifikasi": "2027-01-16",
						"biaya": {"bySetujui": "0"}
					},
					{
						"noSEP": "1801R0010127V000501",
						"status": "PENDING",
						"tglVerifikasi": "2027-01-15",
						"biaya": {"bySetujui": "0"}
					}
				]
			}`
			enc, err := crypto.EncryptVKlaimPayload(plain, consID, secretKey, expectedTS)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"metaData": map[string]string{"code": "200", "message": "Sukses"},
				"response": enc,
			})
		case "/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/1/Status/3":
			// Payload intentionally includes peserta PII to verify Zero-PII stripping.
			plain := `{
				"klaim": [
					{
						"noSEP": "1801R0010127V000501",
						"status": "3#Klaim",
						"tglVerifikasi": "2027-01-16",
						"biaya": {"bySetujui": "7850000.00"},
						"peserta": {
							"nama": "BUDI SANTOSO",
							"noKartu": "0001234567890",
							"noMR": "RM-998877"
						}
					}
				]
			}`
			enc, err := crypto.EncryptVKlaimPayload(plain, consID, secretKey, expectedTS)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"metaData": map[string]string{"code": "200", "message": "Sukses"},
				"response": enc,
			})
		case "/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/2/Status/1",
			"/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/2/Status/2",
			"/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/2/Status/3":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"metaData": map[string]string{"code": "201", "message": "Data tidak ditemukan"},
				"response": nil,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	adapter := NewLiveAdapter(srv.URL, consID, secretKey, userKey, srv.Client())
	adapter.nowFn = func() time.Time { return fixedNow }

	if err := adapter.HealthCheck(context.Background()); err != nil {
		t.Fatalf("HealthCheck failed: %v", err)
	}

	recs, err := adapter.FetchClaimMonitoring(context.Background(), fixedNow, "RI", "")
	if err != nil {
		t.Fatalf("FetchClaimMonitoring RI failed: %v", err)
	}
	if len(recs) != 3 {
		t.Fatalf("expected 3 deduplicated records across Status/1..3, got %d: %+v", len(recs), recs)
	}
	bySEP := map[string]VKlaimRecord{}
	for _, r := range recs {
		bySEP[r.NoSEP] = r
	}
	r501, ok := bySEP["1801R0010127V000501"]
	if !ok || r501.StatusKlaim != "LAYAK" || r501.NilaiDisetujui != 7850000 {
		t.Errorf("expected deduplicated SEP 501 with Status 3 LAYAK, got: %+v", r501)
	}
	if r501.TglVerifikasiBPJS == nil || r501.TglVerifikasiBPJS.Format("2006-01-02") != "2027-01-16" {
		t.Errorf("unexpected tgl_verifikasi_bpjs: %v", r501.TglVerifikasiBPJS)
	}
	r502, ok := bySEP["1801R0010127V000502"]
	if !ok || r502.StatusKlaim != "PENDING" {
		t.Errorf("expected SEP 502 with PENDING, got: %+v", r502)
	}
	r503, ok := bySEP["1801R0010127V000503"]
	if !ok || r503.StatusKlaim != "TIDAK_LAYAK" {
		t.Errorf("expected SEP 503 with TIDAK_LAYAK, got: %+v", r503)
	}

	// Code 201 across all 3 RJ statuses returns empty slice without error
	rjRecs, err := adapter.FetchClaimMonitoring(context.Background(), fixedNow, "RJ", "")
	if err != nil {
		t.Fatalf("FetchClaimMonitoring RJ (code 201) should not fail, got: %v", err)
	}
	if len(rjRecs) != 0 {
		t.Errorf("expected 0 RJ records, got %d", len(rjRecs))
	}
	srv.Close()
	wantPaths := []string{
		"/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/1/Status/1",
		"/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/1/Status/2",
		"/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/1/Status/3",
		"/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/2/Status/1",
		"/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/2/Status/2",
		"/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/2/Status/3",
	}
	if !slices.Equal(seenPaths, wantPaths) {
		t.Errorf("unexpected monitoring paths: %v", seenPaths)
	}
}

func TestNewProviderFactory(t *testing.T) {
	p, err := NewProvider(config.Config{VKlaimAdapterMode: "mock"})
	if err != nil {
		t.Fatalf("mock provider error: %v", err)
	}
	if _, ok := p.(*MockAdapter); !ok {
		t.Errorf("expected *MockAdapter, got %T", p)
	}

	p, err = NewProvider(config.Config{
		VKlaimAdapterMode: "live",
		VKlaimBaseURL:     "https://apijkn.bpjs-kesehatan.go.id/vclaim-rest",
		VKlaimConsID:      "12345",
		VKlaimSecretKey:   "secret",
		VKlaimUserKey:     "userkey",
	})
	if err != nil {
		t.Fatalf("live provider error: %v", err)
	}
	if _, ok := p.(*LiveAdapter); !ok {
		t.Errorf("expected *LiveAdapter, got %T", p)
	}

	if _, err := NewProvider(config.Config{VKlaimAdapterMode: "bad"}); err == nil {
		t.Error("expected error for unsupported VKLAIM_ADAPTER_MODE")
	}
}

func TestParseMonitoringJSONTariffCodeAndStatuses(t *testing.T) {
	payload := `{
		"klaim": [
			{
				"noSEP": "1801R0010526V000001",
				"status": "1#Proses Verifikasi",
				"tglVerifikasi": "",
				"Inacbg": {"kode": "A-4-10-II", "nama": "INFEKSI"},
				"biaya": {"byPengajuan": "4500000", "bySetujui": "0", "byTarifGruper": "4600000.00"}
			},
			{
				"noSEP": "1801R0010526V000002",
				"status": "2#Pending Verifikasi",
				"tglVerifikasi": "2026-05-20",
				"Inacbg": {"kode": "K-1-12-I"},
				"biaya": {"byPengajuan": "3200000", "bySetujui": "0", "byTarifGruper": "0"}
			},
			{
				"noSEP": "1801R0010526V000003",
				"status": "3#Klaim",
				"tglVerifikasi": "2026-05-21",
				"Inacbg": {"kode": "Q-5-44-0"},
				"biaya": {"byPengajuan": "250000", "bySetujui": "250000", "byTarifGruper": "250000"}
			},
			{
				"noSEP": "1801R0010526V000004",
				"status": "4#Klaim Tidak Layak",
				"tglVerifikasi": "2026-05-22",
				"Inacbg": {"kode": "Q-5-44-0"},
				"biaya": {"byPengajuan": "195000", "bySetujui": "0", "byTarifGruper": null}
			},
			{
				"noSEP": "1801R0010526V000005",
				"status": "Proses Verifikasi",
				"biaya": {"byPengajuan": "1200000", "bySetujui": "0"}
			}
		]
	}`

	recs, err := ParseMonitoringJSON(payload)
	if err != nil {
		t.Fatalf("ParseMonitoringJSON failed: %v", err)
	}
	if len(recs) != 5 {
		t.Fatalf("expected 5 records, got %d", len(recs))
	}

	// Status 1 -> TERKIRIM, prefers byTarifGruper over byPengajuan
	if recs[0].StatusKlaim != "TERKIRIM" || recs[0].TarifINACBG != 4600000 || recs[0].INACBGCode != "A-4-10-II" || recs[0].NilaiDisetujui != 0 {
		t.Errorf("unexpected record 0: %+v", recs[0])
	}
	// Status 2 -> PENDING, falls back to byPengajuan when byTarifGruper == 0
	if recs[1].StatusKlaim != "PENDING" || recs[1].TarifINACBG != 3200000 || recs[1].INACBGCode != "K-1-12-I" {
		t.Errorf("unexpected record 1: %+v", recs[1])
	}
	// Status 3 -> LAYAK
	if recs[2].StatusKlaim != "LAYAK" || recs[2].TarifINACBG != 250000 || recs[2].NilaiDisetujui != 250000 || recs[2].INACBGCode != "Q-5-44-0" {
		t.Errorf("unexpected record 2: %+v", recs[2])
	}
	// Status 4 -> TIDAK_LAYAK, falls back to byPengajuan when byTarifGruper is null
	if recs[3].StatusKlaim != "TIDAK_LAYAK" || recs[3].TarifINACBG != 195000 || recs[3].NilaiDisetujui != 0 {
		t.Errorf("unexpected record 3: %+v", recs[3])
	}
	// Plain text "Proses Verifikasi" -> TERKIRIM
	if recs[4].StatusKlaim != "TERKIRIM" || recs[4].TarifINACBG != 1200000 {
		t.Errorf("unexpected record 4: %+v", recs[4])
	}
}
