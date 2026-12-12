package vklaim

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/1":
			// Payload intentionally includes peserta PII to verify Zero-PII stripping.
			plain := `{
				"klaim": [
					{
						"noSEP": "1801R0010127V000501",
						"status": "LAYAK",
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
		case "/Monitoring/Klaim/Tanggal/2027-01-15/JnsPelayanan/2":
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
	if len(recs) != 1 {
		t.Fatalf("expected 1 record, got %d", len(recs))
	}
	if recs[0].NoSEP != "1801R0010127V000501" || recs[0].StatusKlaim != "LAYAK" || recs[0].NilaiDisetujui != 7850000 {
		t.Errorf("unexpected record: %+v", recs[0])
	}
	if recs[0].TglVerifikasiBPJS == nil || recs[0].TglVerifikasiBPJS.Format("2006-01-02") != "2027-01-16" {
		t.Errorf("unexpected tgl_verifikasi_bpjs: %v", recs[0].TglVerifikasiBPJS)
	}

	// Code 201 returns empty slice without error
	rjRecs, err := adapter.FetchClaimMonitoring(context.Background(), fixedNow, "RJ", "")
	if err != nil {
		t.Fatalf("FetchClaimMonitoring RJ (code 201) should not fail, got: %v", err)
	}
	if len(rjRecs) != 0 {
		t.Errorf("expected 0 RJ records, got %d", len(rjRecs))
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
