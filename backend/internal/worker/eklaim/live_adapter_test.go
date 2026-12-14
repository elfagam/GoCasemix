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

func newEncryptedEKlaimTestServer(t *testing.T, hexKey string, responder func(noSEP string) string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		respJSON := responder(req.Data.NomorSEP)
		encResp, err := crypto.EncryptEKlaim([]byte(respJSON), hexKey)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte("----BEGIN ENCRYPTED DATA----\n" + encResp + "\n----END ENCRYPTED DATA----"))
	}))
}

func TestLiveAdapter_EKlaim5107Fixtures(t *testing.T) {
	hexKey := strings.Repeat("fedcba9876543210", 4)

	fixtures := map[string]string{
		// 1. RI claim with E-Klaim 5.10.7 response_inacbg + response_idrg + 16-digit NIK
		"1801R0010426V000101": `{
			"metadata": {"code": 200, "message": "Ok"},
			"response": {
				"data": {
					"nomor_sep": "1801R0010426V000101",
					"coder_nik": "7371010101900001",
					"coder_nm": "Koder Rawat Inap",
					"bpjs_dc_sent_dttm": "2026-04-10 14:30:00",
					"kemenkes_dc_sent_dttm": "2026-04-10 14:31:00",
					"grouper": {
						"response_inacbg": {
							"cbg": {
								"code": "I-4-10-II",
								"description": "Infark Miokard Akut Sedang",
								"base_tariff": "8900000",
								"tariff": "9450000"
							}
						},
						"response_idrg": {
							"drg_code": "04102",
							"drg_description": "Acute Myocardial Infarction Moderate",
							"total_tarif": "9100000",
							"cost_weight": "1.2450",
							"mdc_number": "05"
						}
					}
				}
			}
		}`,
		// 2. RJ claim with severity '0', bpjs_dc_sent_dttm="-", fallback to kemenkes_dc_sent_dttm, base_tariff fallback
		"1801R0010426V000102": `{
			"metadata": {"code": 200, "message": "Ok"},
			"response": {
				"data": {
					"nomor_sep": "1801R0010426V000102",
					"kode_koder": "KDR-RJ-02",
					"bpjs_dc_sent_dttm": "-",
					"kemenkes_dc_sent_dttm": "2026-04-12 08:15:00",
					"grouper": {
						"response_inacbg": {
							"cbg": {
								"code": "Q-5-44-0",
								"description": "Penyakit Kronis Kecil Lain-lain"
							},
							"base_tariff": "195000"
						}
					}
				}
			}
		}`,
		// 3. Ungrouped claim with "-" and "0000-00-00 00:00:00" timestamps and coder_nm fallback
		"1801R0010426V000103": `{
			"metadata": {"code": 200, "message": "Ok"},
			"response": {
				"data": {
					"nomor_sep": "1801R0010426V000103",
					"coder_nik": "-",
					"coder_nm": "  Koder   Poli  Utama  ",
					"bpjs_dc_sent_dttm": "-",
					"kemenkes_dc_sent_dttm": "0000-00-00 00:00:00",
					"grouper": {}
				}
			}
		}`,
		// 4. E2004 Claim not found
		"1801R0010426V000404": `{
			"metadata": {"code": 400, "message": "Klaim tidak ditemukan", "error_no": "E2004"}
		}`,
	}

	srv := newEncryptedEKlaimTestServer(t, hexKey, func(noSEP string) string {
		return fixtures[noSEP]
	})
	defer srv.Close()

	adapter := NewLiveAdapter(srv.URL, hexKey, "7371001", true, srv.Client())
	ctx := context.Background()

	// Case 1: RI + response_inacbg + response_idrg + 16-digit NIK hashing
	ri, err := adapter.GetClaimData(ctx, "1801R0010426V000101")
	if err != nil {
		t.Fatalf("RI GetClaimData failed: %v", err)
	}
	if ri.INACBGCode != "I-4-10-II" || ri.SeverityINACBG != "II" || ri.TarifINACBG != 9450000 {
		t.Errorf("unexpected RI INA-CBG: %+v", ri)
	}
	if ri.TglKirimKlaim == nil || ri.TglKirimKlaim.Format("2006-01-02 15:04:05") != "2026-04-10 14:30:00" {
		t.Errorf("expected bpjs_dc_sent_dttm 2026-04-10 14:30:00, got %v", ri.TglKirimKlaim)
	}
	if !strings.HasPrefix(ri.KodeKoder, "KDR-") || len(ri.KodeKoder) != 12 || ri.KodeKoder == "7371010101900001" {
		t.Errorf("expected Zero-PII hashed coder ID KDR-<8HEX>, got %q", ri.KodeKoder)
	}
	// Verify deterministic hashing
	riRepeat, err := adapter.GetClaimData(ctx, "1801R0010426V000101")
	if err != nil || riRepeat.KodeKoder != ri.KodeKoder {
		t.Errorf("expected deterministic NIK hash, got %q vs %q (err=%v)", riRepeat.KodeKoder, ri.KodeKoder, err)
	}
	if ri.IDRGCode == nil || *ri.IDRGCode != "04102" {
		t.Errorf("expected response_idrg drg_code 04102, got %v", ri.IDRGCode)
	}
	if ri.TarifIDRGSimulasi == nil || *ri.TarifIDRGSimulasi != 9100000 {
		t.Errorf("expected response_idrg total_tarif 9100000, got %v", ri.TarifIDRGSimulasi)
	}

	// Case 2: RJ severity '0' + kemenkes_dc_sent_dttm fallback + base_tariff fallback
	rj, err := adapter.GetClaimData(ctx, "1801R0010426V000102")
	if err != nil {
		t.Fatalf("RJ GetClaimData failed: %v", err)
	}
	if rj.INACBGCode != "Q-5-44-0" || rj.SeverityINACBG != "0" || rj.TarifINACBG != 195000 {
		t.Errorf("unexpected RJ INA-CBG: %+v", rj)
	}
	if rj.KodeKoder != "KDR-RJ-02" {
		t.Errorf("expected non-NIK kode_koder preserved, got %q", rj.KodeKoder)
	}
	if rj.TglKirimKlaim == nil || rj.TglKirimKlaim.Format("2006-01-02 15:04:05") != "2026-04-12 08:15:00" {
		t.Errorf("expected kemenkes_dc_sent_dttm fallback, got %v", rj.TglKirimKlaim)
	}

	// Case 3: Ungrouped claim with "-" and zero-date timestamps + coder_nm fallback
	ug, err := adapter.GetClaimData(ctx, "1801R0010426V000103")
	if err != nil {
		t.Fatalf("Ungrouped GetClaimData failed: %v", err)
	}
	if ug.SeverityINACBG != "" || ug.TarifINACBG != 0 || ug.TglKirimKlaim != nil {
		t.Errorf("expected empty severity/tarif/tgl_kirim for ungrouped claim, got %+v", ug)
	}
	if ug.KodeKoder != "Koder Poli Utama" {
		t.Errorf("expected normalized coder_nm fallback, got %q", ug.KodeKoder)
	}

	// Case 4: E2004 returns ErrClaimNotFound
	_, err = adapter.GetClaimData(ctx, "1801R0010426V000404")
	if !errors.Is(err, ErrClaimNotFound) {
		t.Errorf("expected ErrClaimNotFound on E2004, got %v", err)
	}
}
