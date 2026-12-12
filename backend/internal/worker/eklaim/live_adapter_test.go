package eklaim

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rsas/gocasemix/backend/internal/config"
	"github.com/rsas/gocasemix/backend/internal/crypto"
)

func TestLiveAdapterGetClaimDataAndIDRG(t *testing.T) {
	hexKey := strings.Repeat("0123456789abcdef", 4) // 64 hex chars

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusOK)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		plainReq, err := crypto.DecryptEKlaim(string(body), hexKey)
		if err != nil {
			http.Error(w, "bad crypto", http.StatusUnauthorized)
			return
		}
		var req eklaimWSRequest
		if err := json.Unmarshal(plainReq, &req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if req.Metadata.Method != "get_claim_data" {
			http.Error(w, "unexpected method", http.StatusBadRequest)
			return
		}

		respJSON := `{
			"metadata": {"code": 200, "message": "Ok"},
			"response": {
				"data": {
					"nomor_sep": "` + req.Data.NomorSEP + `",
					"coder_nik": "KDR-09",
					"tgl_kirim": "2027-01-16 09:30:00",
					"grouper": {
						"response": {
							"cbg": {
								"code": "I-4-10-II",
								"description": "Infark Miokard Akut Sedang",
								"tariff": "9250000"
							}
						},
						"response_idrg": {
							"code": "IDRG-I410-II",
							"severity": "II",
							"tariff": "8900000"
						}
					}
				}
			}
		}`
		encResp, err := crypto.EncryptEKlaim([]byte(respJSON), hexKey)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte("----BEGIN ENCRYPTED DATA----\n" + encResp + "\n----END ENCRYPTED DATA----"))
	}))
	defer srv.Close()

	// 1. ENABLE_IDRG=false -> iDRG fields must remain nil
	adapterNoIDRG := NewLiveAdapter(srv.URL, hexKey, "7371001", false, srv.Client())
	if err := adapterNoIDRG.HealthCheck(context.Background()); err != nil {
		t.Fatalf("HealthCheck failed: %v", err)
	}
	res, err := adapterNoIDRG.GetClaimData(context.Background(), "1801R0010127V000901")
	if err != nil {
		t.Fatalf("GetClaimData (no iDRG) failed: %v", err)
	}
	if res.NoSEP != "1801R0010127V000901" || res.INACBGCode != "I-4-10-II" || res.SeverityINACBG != "II" || res.TarifINACBG != 9250000 {
		t.Errorf("unexpected INA-CBG result: %+v", res)
	}
	if res.KodeKoder != "KDR-09" || res.TglKirimKlaim == nil {
		t.Errorf("expected coder and tgl_kirim_klaim populated: %+v", res)
	}
	if res.IDRGCode != nil || res.SeverityIDRG != nil || res.TarifIDRGSimulasi != nil {
		t.Errorf("expected iDRG fields nil when enableIDRG=false, got: %+v", res)
	}

	// 2. ENABLE_IDRG=true -> iDRG fields populated
	adapterIDRG := NewLiveAdapter(srv.URL, hexKey, "7371001", true, srv.Client())
	res2, err := adapterIDRG.GetClaimData(context.Background(), "1801R0010127V000901")
	if err != nil {
		t.Fatalf("GetClaimData (with iDRG) failed: %v", err)
	}
	if res2.IDRGCode == nil || *res2.IDRGCode != "IDRG-I410-II" || res2.TarifIDRGSimulasi == nil || *res2.TarifIDRGSimulasi != 8900000 {
		t.Errorf("expected iDRG fields populated, got: %+v", res2)
	}

	// 3. Invalid key fails fast with crypto.ErrCryptoAuth
	badAdapter := NewLiveAdapter(srv.URL, "short-key", "", false, srv.Client())
	_, err = badAdapter.GetClaimData(context.Background(), "1801R0010127V000901")
	if !errors.Is(err, crypto.ErrCryptoAuth) {
		t.Errorf("expected crypto.ErrCryptoAuth, got %v", err)
	}
}

func TestNewProviderFactory(t *testing.T) {
	hexKey := strings.Repeat("aa", 32)
	p, err := NewProvider(config.Config{EKlaimAdapterMode: "mock", EnableIDRG: true})
	if err != nil {
		t.Fatalf("mock provider error: %v", err)
	}
	if _, ok := p.(*MockAdapter); !ok {
		t.Errorf("expected *MockAdapter, got %T", p)
	}

	p, err = NewProvider(config.Config{
		EKlaimAdapterMode: "live",
		EKlaimBaseURL:     "http://eklaim.local/ws.php",
		EKlaimSecretKey:   hexKey,
		EKLAIMKodeRS:      "7371001",
	})
	if err != nil {
		t.Fatalf("live provider error: %v", err)
	}
	if _, ok := p.(*LiveAdapter); !ok {
		t.Errorf("expected *LiveAdapter, got %T", p)
	}

	if _, err := NewProvider(config.Config{EKlaimAdapterMode: "unknown"}); err == nil {
		t.Error("expected error for unsupported EKLAIM_ADAPTER_MODE")
	}
}
