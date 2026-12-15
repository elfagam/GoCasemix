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
		"FRM006-UNGROUPABLE": `{
			"metadata": {"code": 200, "message": "Ok"},
			"response": {"data": {
				"nomor_sep": "FRM006-UNGROUPABLE",
				"diagnosa": "A16.2", "procedure": "",
				"diagnosa_inagrouper": "I50.0#D63.8", "procedure_inagrouper": "06.2#86.22+2",
				"grouper": {
					"response_inacbg": {"cbg":{"code":"X-0-13-X"},"status_cd":"normal"},
					"response_idrg": {"drg_code":"3600019","status_cd":"normal","total_tarif":"0",
					                  "logic_version":"fixture-5.10"}
				}
			}}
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
	if ri.SendDateSource != SendSourceBPJS || ri.TglKirimKlaim == nil || ri.TglKirimKlaim.Format("2006-01-02 15:04:05") != "2026-04-10 14:30:00" {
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
	if !ri.IDRGFromEKlaim || ri.SeverityIDRG != nil {
		t.Errorf("expected a sourced iDRG result with unknown severity, got %+v", ri)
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
	if rj.SendDateSource != SendSourceKemenkes || rj.TglKirimKlaim == nil || rj.TglKirimKlaim.Format("2006-01-02 15:04:05") != "2026-04-12 08:15:00" {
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

	failed, err := adapter.GetClaimData(ctx, "FRM006-UNGROUPABLE")
	if err != nil {
		t.Fatal(err)
	}
	if !failed.Coding.IDRG.Ungroupable() || !failed.Coding.INACBG.Ungroupable() || failed.IDRGFromEKlaim ||
		failed.IDRGCode != nil || failed.INACBGCode != "" || failed.TarifIDRGSimulasi != nil {
		t.Fatalf("business errors must be excluded despite transport OK: %+v", failed)
	}
	if failed.Coding.IDRGProcedures == nil || *failed.Coding.IDRGProcedures != "06.2#86.22+2" ||
		failed.Coding.INACBGDiagnoses == nil || *failed.Coding.INACBGDiagnoses != "A16.2" ||
		failed.Coding.INACBGProcedures == nil || *failed.Coding.INACBGProcedures != "" {
		t.Fatalf("procedure order, multiplicity, or explicit empty value lost: %+v", failed.Coding)
	}

	// Case 4: E2004 returns ErrClaimNotFound
	_, err = adapter.GetClaimData(ctx, "1801R0010426V000404")
	if !errors.Is(err, ErrClaimNotFound) {
		t.Errorf("expected ErrClaimNotFound on E2004, got %v", err)
	}
	if failed.Coding.IDRG.UngroupableReasonCode != "3600019" {
		t.Errorf("expected UngroupableReasonCode=3600019, got %q", failed.Coding.IDRG.UngroupableReasonCode)
	}
}

func TestLiveAdapter_ContentTypeAndDebugModeGuard(t *testing.T) {
	hexKey := strings.Repeat("1234567890abcdef", 4)

	var seenContentType string
	var seenQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenContentType = r.Header.Get("Content-Type")
		seenQuery = r.URL.RawQuery
		body, _ := io.ReadAll(r.Body)

		var req eklaimWSRequest
		if r.URL.Query().Get("mode") == "debug" {
			if err := json.Unmarshal(body, &req); err != nil {
				http.Error(w, "bad debug json", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"metadata":{"code":200,"message":"Ok"},"response":{"data":{"nomor_sep":"` + req.Data.NomorSEP + `","grouper":{"response_inacbg":{"cbg":{"code":"A-4-10-I","description":"Test","tariff":"1200000"}}}}}}`))
			return
		}

		plain, err := crypto.DecryptEKlaim(string(body), hexKey)
		if err != nil {
			http.Error(w, "bad crypto", http.StatusUnauthorized)
			return
		}
		_ = json.Unmarshal(plain, &req)
		enc, _ := crypto.EncryptEKlaim([]byte(`{"metadata":{"code":200,"message":"Ok"},"response":{"data":{"nomor_sep":"`+req.Data.NomorSEP+`"}}}`), hexKey)
		_, _ = w.Write([]byte(enc))
	}))
	defer srv.Close()

	// 1. Standard encrypted request uses application/x-www-form-urlencoded
	adapter := NewLiveAdapter(srv.URL, hexKey, "7371001", true, srv.Client())
	if _, err := adapter.GetClaimData(context.Background(), "SEP-HDR-01"); err != nil {
		t.Fatalf("encrypted GetClaimData failed: %v", err)
	}
	if seenContentType != "application/x-www-form-urlencoded" {
		t.Errorf("Content-Type = %q, want application/x-www-form-urlencoded", seenContentType)
	}
	if seenQuery != "" {
		t.Errorf("unexpected query on encrypted request: %q", seenQuery)
	}

	// 2. Hard Security Guard: SetDebugMode and NewProvider MUST reject production/prod
	if err := adapter.SetDebugMode(true, "production"); !errors.Is(err, ErrDebugModeForbiddenInProd) {
		t.Fatalf("expected ErrDebugModeForbiddenInProd for production, got %v", err)
	}
	if err := adapter.SetDebugMode(true, "prod"); !errors.Is(err, ErrDebugModeForbiddenInProd) {
		t.Fatalf("expected ErrDebugModeForbiddenInProd for prod, got %v", err)
	}
	if _, err := NewProvider(config.Config{
		AppEnv:            "production",
		EKlaimAdapterMode: "live",
		EKlaimBaseURL:     srv.URL,
		EKlaimSecretKey:   hexKey,
		EKlaimDebugMode:   true,
	}); !errors.Is(err, ErrDebugModeForbiddenInProd) {
		t.Fatalf("NewProvider should block EKlaimDebugMode in production, got %v", err)
	}

	// 3. Dev-only ?mode=debug plaintext JSON transport
	debugAdapter := NewLiveAdapter(srv.URL, "", "7371001", true, srv.Client())
	if err := debugAdapter.SetDebugMode(true, "development"); err != nil {
		t.Fatalf("SetDebugMode in development failed: %v", err)
	}
	res, err := debugAdapter.GetClaimData(context.Background(), "SEP-DBG-01")
	if err != nil {
		t.Fatalf("debug GetClaimData failed: %v", err)
	}
	if seenQuery != "mode=debug" {
		t.Errorf("expected query mode=debug, got %q", seenQuery)
	}
	if seenContentType != "application/x-www-form-urlencoded" {
		t.Errorf("debug Content-Type = %q, want application/x-www-form-urlencoded", seenContentType)
	}
	if res.INACBGCode != "A-4-10-I" || res.TarifINACBG != 1200000 {
		t.Errorf("unexpected debug result: %+v", res)
	}
}

func TestLiveAdapter_EKlaim510xFullPayloadAndZeroPII(t *testing.T) {
	hexKey := strings.Repeat("abcdef0123456789", 4)

	payload510x := `{
		"metadata": {"code": 200, "message": "Ok"},
		"response": {
			"data": {
				"nomor_sep": "1801R0010526V005100",
				"nama_pasien": "PASIEN RAHASIA JANGAN SIMPAN",
				"nik": "7371099999990001",
				"no_rkm_medis": "RM-998877",
				"no_kartu": "0001999888777",
				"tgl_lahir": "1990-05-15",
				"alamat": "Jl. Rahasia No. 1",
				"no_telp": "081234567890",
				"coder_nik": "7371010101900002",
				"kelas_rawat": "1",
				"alteplase_ind": "1",
				"kantong_darah": "2",
				"dializer_single_use": "1",
				"upgrade_class_ind": "1",
				"upgrade_class_class": "vip",
				"upgrade_class_payor": "peserta",
				"sitb_noreg": "SITB-2026-999111",
				"sitb_validated": "1",
				"usia_hari": "1",
				"ventilator": {
					"use_ind": "1",
					"start_dttm": "2026-05-01 08:00:00",
					"stop_dttm": "2026-05-02 14:00:00"
				},
				"apgar": {
					"menit_1": {"appearance": "1", "pulse": "2", "grimace": "1", "activity": "2", "respiration": "2"},
					"menit_5": {"appearance": "2", "pulse": "2", "grimace": "2", "activity": "2", "respiration": "2"}
				},
				"persalinan": {
					"usia_kehamilan": "38",
					"gravida": "2",
					"partus": "1",
					"abortus": "0",
					"onset_kontraksi": "spontan",
					"delivery": [
						{
							"delivery_sequence": "1",
							"delivery_dttm": "2026-05-01 06:30:00",
							"baby_name": "BY NY RAHASIA",
							"shk_spesimen_ambil": "ya",
							"shk_lokasi": "tumit",
							"shk_alasan": ""
						}
					]
				},
				"tarif_rs": {
					"prosedur_non_bedah": "100000",
					"prosedur_bedah": "200000",
					"konsultasi": "300000",
					"tenaga_ahli": "400000",
					"keperawatan": "500000",
					"penunjang": "600000",
					"radiologi": "700000",
					"laboratorium": "800000",
					"pelayanan_darah": "900000",
					"rehabilitasi": "1000000",
					"kamar": "1100000",
					"rawat_intensif": "1200000",
					"obat": "1300000",
					"obat_kronis": "1400000",
					"obat_kemoterapi": "1500000",
					"alkes": "1600000",
					"bmhp": "1700000",
					"sewa_alat": "1800000"
				},
				"grouper": {
					"response_inacbg": {
						"status_cd": "normal",
						"inacbg_version": "5.10.7",
						"cbg": {
							"code": "G-4-14-II",
							"description": "Stroke Iskemik Sedang",
							"tariff": "12500000"
						}
					},
					"response_idrg": {
						"status_cd": "normal",
						"logic_version": "5.10.7-20260112",
						"drg_code": "01022",
						"drg_description": "Cerebrovascular Disorders Moderate",
						"mdc_number": "01",
						"mdc_description": "Diseases and Disorders of the Nervous System",
						"cost_weight": "1.3250",
						"kris_cost_weight": "1.4100",
						"sub_acute_weight": "0.1500",
						"chronic_weight": "0.0500",
						"nbr": "5200000",
						"total_cost_weight": "1.6100",
						"total_tarif": "14200000",
						"topup": [
							{
								"code": "DD-01",
								"description": "Alteplase Thrombolysis",
								"type": "special_drug",
								"qty": "1",
								"cost_weight": "0.2000",
								"tariff": "4500000",
								"topup_options": [
									{
										"code": "DD-01-A",
										"description": "Alteplase 50mg",
										"type": "special_drug",
										"cost_weight": "0.2000",
										"tariff": "4500000"
									}
								]
							},
							{
								"code": "SP-02",
								"description": "Special Procedure",
								"type": "special_procedure",
								"qty": 2,
								"cost_weight": "0.0850",
								"tariff": 1250000
							}
						]
					}
				}
			}
		}
	}`

	srv := newEncryptedEKlaimTestServer(t, hexKey, func(_ string) string {
		return payload510x
	})
	defer srv.Close()

	adapter := NewLiveAdapter(srv.URL, hexKey, "7371001", true, srv.Client())
	res, err := adapter.GetClaimData(context.Background(), "1801R0010526V005100")
	if err != nil {
		t.Fatalf("GetClaimData 5.10.x failed: %v", err)
	}

	// Verify iDRG KRIS, weights, NBR, MDC, and Top-Ups
	idrg := res.Coding.IDRG
	if idrg == nil {
		t.Fatal("expected res.Coding.IDRG to be populated")
	}
	if idrg.MDCNumber != "01" || idrg.MDCDescription != "Diseases and Disorders of the Nervous System" {
		t.Errorf("unexpected MDC: %q / %q", idrg.MDCNumber, idrg.MDCDescription)
	}
	if idrg.CostWeight != "1.3250" || idrg.KRISCostWeight != "1.4100" || idrg.SubAcuteWeight != "0.1500" ||
		idrg.ChronicWeight != "0.0500" || idrg.NBR != "5200000" || idrg.TotalCostWeight != "1.6100" {
		t.Errorf("unexpected weights/NBR: %+v", idrg)
	}
	if len(idrg.Topups) != 2 {
		t.Fatalf("expected 2 topups, got %d", len(idrg.Topups))
	}
	if idrg.Topups[0].Code != "DD-01" || idrg.Topups[0].Tariff == nil || *idrg.Topups[0].Tariff != 4500000 || len(idrg.Topups[0].TopupOptions) != 1 {
		t.Errorf("unexpected topup[0]: %+v", idrg.Topups[0])
	}
	if idrg.Topups[1].Qty != 2 || idrg.Topups[1].Tariff == nil || *idrg.Topups[1].Tariff != 1250000 {
		t.Errorf("unexpected topup[1]: %+v", idrg.Topups[1])
	}
	if idrg.TopupTotalTariff == nil || *idrg.TopupTotalTariff != 5750000 {
		t.Errorf("expected TopupTotalTariff=5750000, got %v", idrg.TopupTotalTariff)
	}

	// Verify Zero-PII ClinicalIndicators
	ci := res.Coding.Clinical
	if ci == nil {
		t.Fatal("expected res.Coding.Clinical to be populated")
	}
	if ci.AlteplaseInd == nil || *ci.AlteplaseInd != 1 || ci.KantongDarah == nil || *ci.KantongDarah != 2 ||
		ci.DializerSingleUse == nil || *ci.DializerSingleUse != 1 {
		t.Errorf("unexpected scalar clinical indicators: %+v", ci)
	}
	if ci.UpgradeClassInd == nil || *ci.UpgradeClassInd != 1 || ci.UpgradeClassClass != "vip" ||
		ci.UpgradeClassPayor != "peserta" || ci.KelasRawat != "1" {
		t.Errorf("unexpected upgrade class indicators: %+v", ci)
	}
	if ci.Ventilator == nil || ci.Ventilator.UseInd != 1 || ci.Ventilator.DurationHours != 30 {
		t.Errorf("expected ventilator use_ind=1 duration_hours=30, got %+v", ci.Ventilator)
	}
	if ci.APGAR == nil || ci.APGAR.Menit1 == nil || ci.APGAR.Menit5 == nil || *ci.APGAR.Menit5.Appearance != 2 {
		t.Errorf("unexpected APGAR: %+v", ci.APGAR)
	}
	if ci.Persalinan == nil || ci.Persalinan.DeliveryCount != 1 || ci.Persalinan.SHKSpesimenAmbil != "ya" || ci.Persalinan.SHKLokasi != "tumit" {
		t.Errorf("unexpected Persalinan: %+v", ci.Persalinan)
	}
	if ci.TarifRS == nil || ci.TarifRS.TotalTarifRS != 17100000 || ci.TarifRS.SewaAlat != 1800000 {
		t.Errorf("expected 18-component TarifRS total 17100000, got %+v", ci.TarifRS)
	}
	if !ci.SITBNoRegisterPresent || !ci.SITBValidated {
		t.Errorf("expected SITBNoRegisterPresent=true and SITBValidated=true, got %+v", ci)
	}
	if ci.UmurHari == nil || *ci.UmurHari != 1 {
		t.Errorf("expected UmurHari=1, got %v", ci.UmurHari)
	}

	// Zero-PII serialization audit: NO patient PII, birth datetime, raw SITB noreg, or raw coder NIK in JSON!
	rawCodingJSON, err := json.Marshal(res.Coding)
	if err != nil {
		t.Fatalf("marshal ClaimCoding: %v", err)
	}
	serialized := string(rawCodingJSON)
	for _, forbidden := range []string{
		"PASIEN RAHASIA", "7371099999990001", "RM-998877", "0001999888777",
		"1990-05-15", "Jl. Rahasia", "081234567890", "7371010101900002",
		"2026-05-01 06:30:00", "2026-05-01 08:00:00", "BY NY RAHASIA", "SITB-2026-999111",
	} {
		if strings.Contains(serialized, forbidden) {
			t.Errorf("Zero-PII violation: serialized ClaimCoding contains %q", forbidden)
		}
	}

	// Non-destructive ClaimCoding.Empty() and Merge()
	var empty ClaimCoding
	if !empty.Empty() {
		t.Error("expected zero ClaimCoding to be Empty()")
	}
	merged := res.Coding.Merge(ClaimCoding{})
	if merged.Clinical == nil || merged.IDRG == nil {
		t.Error("expected Merge with empty ClaimCoding to preserve Clinical and IDRG")
	}
}

func TestClassifyWSErrorAndHTTPStatus(t *testing.T) {
	// Non-retryable E2001..E2066 (except E2004, E2029) & E2101
	for _, code := range []string{"E2001", "E2005", "E2010", "E2028", "E2030", "E2066", "E2101"} {
		err := ClassifyWSError(400, code, "deterministic error")
		if !errors.Is(err, ErrNonRetryableWS) {
			t.Errorf("code %s: expected ErrNonRetryableWS, got %v", code, err)
		}
		if IsRetryable(err) {
			t.Errorf("code %s: expected IsRetryable=false", code)
		}
	}

	// E2004 -> ErrClaimNotFound, non-retryable
	e2004 := ClassifyWSError(400, "E2004", "Klaim tidak ditemukan")
	if !errors.Is(e2004, ErrClaimNotFound) || IsRetryable(e2004) {
		t.Errorf("E2004 should wrap ErrClaimNotFound and be non-retryable: %+v", e2004)
	}

	// E2029 -> retryable transient
	e2029 := ClassifyWSError(400, "E2029", "Server sibuk")
	if errors.Is(e2029, ErrNonRetryableWS) || !IsRetryable(e2029) {
		t.Errorf("E2029 should be retryable: %+v", e2029)
	}

	// HTTP 429 & 5xx -> retryable; HTTP 400/403 -> non-retryable
	for _, status := range []int{429, 500, 502, 503, 504} {
		err := ClassifyHTTPStatusError(status)
		if !IsRetryable(err) || errors.Is(err, ErrNonRetryableWS) {
			t.Errorf("HTTP %d should be retryable: %+v", status, err)
		}
	}
	for _, status := range []int{400, 401, 403, 404} {
		err := ClassifyHTTPStatusError(status)
		if IsRetryable(err) || !errors.Is(err, ErrNonRetryableWS) {
			t.Errorf("HTTP %d should be non-retryable: %+v", status, err)
		}
	}
}

func TestLiveAdapter_GetClaimStatus(t *testing.T) {
	hexKey := strings.Repeat("0123456789abcdef", 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			http.Error(w, "bad content type", http.StatusBadRequest)
			return
		}
		body, _ := io.ReadAll(r.Body)
		plain, err := crypto.DecryptEKlaim(string(body), hexKey)
		if err != nil {
			http.Error(w, "bad crypto", http.StatusUnauthorized)
			return
		}
		var req eklaimWSRequest
		_ = json.Unmarshal(plain, &req)
		if req.Metadata.Method != "get_claim_status" {
			http.Error(w, "unexpected method", http.StatusBadRequest)
			return
		}
		enc, _ := crypto.EncryptEKlaim([]byte(`{"metadata":{"code":200,"message":"Ok"},"response":{"data":{"klaim_status_cd":"final","status":"final"}}}`), hexKey)
		_, _ = w.Write([]byte(enc))
	}))
	defer srv.Close()

	adapter := NewLiveAdapter(srv.URL, hexKey, "7371001", true, srv.Client())
	st, err := adapter.GetClaimStatus(context.Background(), "1801R0010526V005200")
	if err != nil {
		t.Fatalf("GetClaimStatus failed: %v", err)
	}
	if st.Status != "final" || st.KlaimStatusCD != "final" || st.NoSEP != "1801R0010526V005200" {
		t.Fatalf("unexpected GetClaimStatus result: %+v", st)
	}
}
