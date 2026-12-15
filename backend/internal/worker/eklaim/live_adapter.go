package eklaim

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/crypto"
)

// LiveAdapter communicates with the Kemenkes E-Klaim Web Service using
// AES-256-CBC + HMAC-SHA256 encryption via internal/crypto.
type LiveAdapter struct {
	baseURL    string
	secretKey  string
	kodeRS     string
	enableIDRG bool
	debugMode  bool
	appEnv     string
	client     *http.Client
}

// NewLiveAdapter creates a live E-Klaim WS adapter.
func NewLiveAdapter(baseURL, secretKey, kodeRS string, enableIDRG bool, client *http.Client) *LiveAdapter {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &LiveAdapter{
		baseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		secretKey:  strings.TrimSpace(secretKey),
		kodeRS:     strings.TrimSpace(kodeRS),
		enableIDRG: enableIDRG,
		client:     client,
	}
}

// SetDebugMode configures dev-only ?mode=debug plaintext transport.
// Hard Security Guard: strictly rejected and forced disabled when appEnv is production/prod.
func (a *LiveAdapter) SetDebugMode(enabled bool, appEnv string) error {
	a.appEnv = strings.ToLower(strings.TrimSpace(appEnv))
	if enabled && isProductionEnv(a.appEnv) {
		a.debugMode = false
		return ErrDebugModeForbiddenInProd
	}
	a.debugMode = enabled
	return nil
}

func isProductionEnv(env string) bool {
	e := strings.ToLower(strings.TrimSpace(env))
	return e == "production" || e == "prod"
}

type eklaimWSRequest struct {
	Metadata struct {
		Method string `json:"method"`
	} `json:"metadata"`
	Data struct {
		NomorSEP string `json:"nomor_sep"`
	} `json:"data"`
}

type eklaimWSResponse struct {
	Metadata struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
		ErrorNo string          `json:"error_no,omitempty"`
	} `json:"metadata"`
	Response *eklaimClaimResponse `json:"response"`
}

type eklaimClaimResponse struct {
	Data *eklaimClaimData `json:"data"`
}

type eklaimClaimData struct {
	NomorSEP           string             `json:"nomor_sep"`
	CoderNIK           string             `json:"coder_nik"`
	CoderNM            string             `json:"coder_nm"`
	KodeKoder          string             `json:"kode_koder"`
	KlaimStatusCD      string             `json:"klaim_status_cd"`
	KemenkesDCStat     string             `json:"kemenkes_dc_status_cd"`
	BPJSDCSentDttm     string             `json:"bpjs_dc_sent_dttm"`
	KemenkesDCSentDttm string             `json:"kemenkes_dc_sent_dttm"`
	TglKirim           string             `json:"tgl_kirim"`
	SentAt             string             `json:"sent_at"`
	Grouper            *eklaimGrouperData `json:"grouper"`
	IDRGDiagnoses      *string            `json:"diagnosa_inagrouper"`
	IDRGProcedures     *string            `json:"procedure_inagrouper"`
	INACBGDiagnoses    *string            `json:"diagnosa"`
	INACBGProcedures   *string            `json:"procedure"`

	// E-Klaim 5.10.x (Patch 20260112) non-PII clinical indicators.
	// Patient identity fields (nama_pasien, nik, no_rkm_medis, no_kartu, alamat, tgl_lahir, no_telp)
	// are intentionally NOT mapped and are discarded by json.Unmarshal.
	AlteplaseInd      json.RawMessage `json:"alteplase_ind"`
	KantongDarah      json.RawMessage `json:"kantong_darah"`
	DializerSingleUse json.RawMessage `json:"dializer_single_use"`
	UpgradeClassInd   json.RawMessage `json:"upgrade_class_ind"`
	UpgradeClassClass string          `json:"upgrade_class_class"`
	UpgradeClassPayor string          `json:"upgrade_class_payor"`
	KelasRawat        json.RawMessage `json:"kelas_rawat"`
	Ventilator        json.RawMessage `json:"ventilator"`
	APGAR             json.RawMessage `json:"apgar"`
	Persalinan        json.RawMessage `json:"persalinan"`
	TarifRS           json.RawMessage `json:"tarif_rs"`
	SITBNoReg         string          `json:"sitb_noreg"`
	NoRegisterSITB    string          `json:"no_register_sitb"`
	SITBValidated     json.RawMessage `json:"sitb_validated"`
	SITBStatus        string          `json:"sitb_status"`
	UsiaHari          json.RawMessage `json:"usia_hari"`
	AgeDays           json.RawMessage `json:"age_days"`
	UmurHari          json.RawMessage `json:"umur_hari"`
}

type eklaimGrouperData struct {
	ResponseINACBG *eklaimGrouperINACBG `json:"response_inacbg"`
	Response       *eklaimGrouperINACBG `json:"response"`
	ResponseIDRG   *eklaimIDRG          `json:"response_idrg"`
	IDRG           *eklaimIDRG          `json:"idrg"`
}

type eklaimGrouperINACBG struct {
	Status     string          `json:"status_cd"`
	Version    string          `json:"inacbg_version"`
	CBG        *eklaimCBG      `json:"cbg"`
	Tariff     json.RawMessage `json:"tariff"`
	BaseTariff json.RawMessage `json:"base_tariff"`
}

type eklaimCBG struct {
	Code        string          `json:"code"`
	Description string          `json:"description"`
	Tariff      json.RawMessage `json:"tariff"`
	BaseTariff  json.RawMessage `json:"base_tariff"`
	Severity    string          `json:"severity"`
}

type eklaimIDRGTopupOption struct {
	Code        string          `json:"code"`
	Description string          `json:"description"`
	Type        string          `json:"type"`
	CostWeight  json.RawMessage `json:"cost_weight"`
	Tariff      json.RawMessage `json:"tariff"`
}

type eklaimIDRGTopup struct {
	Code         string                  `json:"code"`
	Description  string                  `json:"description"`
	Type         string                  `json:"type"`
	Qty          json.RawMessage         `json:"qty"`
	CostWeight   json.RawMessage         `json:"cost_weight"`
	Tariff       json.RawMessage         `json:"tariff"`
	TopupOptions []eklaimIDRGTopupOption `json:"topup_options"`
}

type eklaimIDRG struct {
	Status        string `json:"status_cd"`
	LogicVersion  string `json:"logic_version"`
	ScriptVersion string `json:"script_version"`
	// E-Klaim 5.10.x response_idrg fields
	DRGCode         string            `json:"drg_code"`
	DRGDescription  string            `json:"drg_description"`
	TotalTarif      json.RawMessage   `json:"total_tarif"`
	CostWeight      json.RawMessage   `json:"cost_weight"`
	TotalCostWeight json.RawMessage   `json:"total_cost_weight"`
	KRISCostWeight  json.RawMessage   `json:"kris_cost_weight"`
	SubAcuteWeight  json.RawMessage   `json:"sub_acute_weight"`
	ChronicWeight   json.RawMessage   `json:"chronic_weight"`
	NBR             json.RawMessage   `json:"nbr"`
	MDCNumber       string            `json:"mdc_number"`
	MDCDescription  string            `json:"mdc_description"`
	Topup           []eklaimIDRGTopup `json:"topup"`
	// Legacy idrg / response_idrg fields
	Code     string          `json:"code"`
	Severity string          `json:"severity"`
	Tariff   json.RawMessage `json:"tariff"`
}

type eklaimVentilator struct {
	UseInd        json.RawMessage `json:"use_ind"`
	StartDttm     string          `json:"start_dttm"`
	StopDttm      string          `json:"stop_dttm"`
	DurationHours json.RawMessage `json:"duration_hours"`
}

type eklaimAPGARScore struct {
	Appearance  json.RawMessage `json:"appearance"`
	Pulse       json.RawMessage `json:"pulse"`
	Grimace     json.RawMessage `json:"grimace"`
	Activity    json.RawMessage `json:"activity"`
	Respiration json.RawMessage `json:"respiration"`
}

type eklaimAPGAR struct {
	Menit1 *eklaimAPGARScore `json:"menit_1"`
	Menit5 *eklaimAPGARScore `json:"menit_5"`
}

type eklaimDelivery struct {
	SHKSpesimenAmbil string `json:"shk_spesimen_ambil"`
	SHKLokasi        string `json:"shk_lokasi"`
	SHKAlasan        string `json:"shk_alasan"`
}

type eklaimPersalinan struct {
	UsiaKehamilan    json.RawMessage  `json:"usia_kehamilan"`
	Gravida          json.RawMessage  `json:"gravida"`
	Partus           json.RawMessage  `json:"partus"`
	Abortus          json.RawMessage  `json:"abortus"`
	OnsetKontraksi   string           `json:"onset_kontraksi"`
	Delivery         []eklaimDelivery `json:"delivery"`
	SHKSpesimenAmbil string           `json:"shk_spesimen_ambil"`
	SHKLokasi        string           `json:"shk_lokasi"`
	SHKAlasan        string           `json:"shk_alasan"`
}

type eklaimTarifRS struct {
	ProsedurNonBedah json.RawMessage `json:"prosedur_non_bedah"`
	ProsedurBedah    json.RawMessage `json:"prosedur_bedah"`
	Konsultasi       json.RawMessage `json:"konsultasi"`
	TenagaAhli       json.RawMessage `json:"tenaga_ahli"`
	Keperawatan      json.RawMessage `json:"keperawatan"`
	Penunjang        json.RawMessage `json:"penunjang"`
	Radiologi        json.RawMessage `json:"radiologi"`
	Laboratorium     json.RawMessage `json:"laboratorium"`
	PelayananDarah   json.RawMessage `json:"pelayanan_darah"`
	Rehabilitasi     json.RawMessage `json:"rehabilitasi"`
	Kamar            json.RawMessage `json:"kamar"`
	RawatIntensif    json.RawMessage `json:"rawat_intensif"`
	Obat             json.RawMessage `json:"obat"`
	ObatKronis       json.RawMessage `json:"obat_kronis"`
	ObatKemoterapi   json.RawMessage `json:"obat_kemoterapi"`
	Alkes            json.RawMessage `json:"alkes"`
	BMHP             json.RawMessage `json:"bmhp"`
	SewaAlat         json.RawMessage `json:"sewa_alat"`
}

func (a *LiveAdapter) GetClaimData(ctx context.Context, noSEP string) (*EKlaimGroupingResult, error) {
	var payload eklaimWSRequest
	payload.Metadata.Method = "get_claim_data"
	payload.Data.NomorSEP = strings.TrimSpace(noSEP)

	rawReq, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal eklaim request: %w", err)
	}

	useDebug := a.debugMode && !isProductionEnv(a.appEnv)
	endpoint := a.baseURL
	var reqBody []byte
	if useDebug {
		u, err := url.Parse(a.baseURL)
		if err != nil {
			return nil, fmt.Errorf("parse eklaim base url: %w", err)
		}
		q := u.Query()
		q.Set("mode", "debug")
		u.RawQuery = q.Encode()
		endpoint = u.String()
		reqBody = rawReq
	} else {
		encrypted, err := crypto.EncryptEKlaim(rawReq, a.secretKey)
		if err != nil {
			return nil, err
		}
		reqBody = []byte(encrypted)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("build eklaim http request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if a.kodeRS != "" {
		httpReq.Header.Set("X-Kode-RS", a.kodeRS)
	}

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("eklaim http post: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read eklaim response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, ClassifyHTTPStatusError(resp.StatusCode)
	}

	var plaintext []byte
	if useDebug {
		plaintext = respBody
	} else {
		plaintext, err = crypto.DecryptEKlaim(string(respBody), a.secretKey)
		if err != nil {
			return nil, err
		}
	}

	var env eklaimWSResponse
	if err := json.Unmarshal(plaintext, &env); err != nil {
		return nil, fmt.Errorf("decode eklaim response json: %w", err)
	}

	metaCode := parseMetaCode(env.Metadata.Code)
	if metaCode != 200 {
		return nil, ClassifyWSError(metaCode, env.Metadata.ErrorNo, env.Metadata.Message)
	}
	if env.Response == nil || env.Response.Data == nil {
		return nil, nil
	}

	d := env.Response.Data
	res := &EKlaimGroupingResult{
		NoSEP:     strings.TrimSpace(d.NomorSEP),
		KodeKoder: sanitizeCoderID(d.KodeKoder, d.CoderNIK, d.CoderNM),
		Coding: ClaimCoding{
			IDRGDiagnoses:    d.IDRGDiagnoses,
			IDRGProcedures:   d.IDRGProcedures,
			INACBGDiagnoses:  d.INACBGDiagnoses,
			INACBGProcedures: d.INACBGProcedures,
			Clinical:         parseClinicalIndicators(d),
		},
	}
	if res.NoSEP == "" {
		res.NoSEP = strings.TrimSpace(noSEP)
	} else if res.NoSEP != strings.TrimSpace(noSEP) {
		return nil, fmt.Errorf("E-Klaim returned a different SEP")
	}

	if d.Grouper != nil {
		var inaResp *eklaimGrouperINACBG
		if d.Grouper.ResponseINACBG != nil && d.Grouper.ResponseINACBG.CBG != nil {
			inaResp = d.Grouper.ResponseINACBG
		} else if d.Grouper.Response != nil && d.Grouper.Response.CBG != nil {
			inaResp = d.Grouper.Response
		}
		if inaResp != nil && inaResp.CBG != nil {
			cbg := inaResp.CBG
			if code := strings.TrimSpace(cbg.Code); code != "" {
				g := &GroupingSummary{
					Code:          code,
					Description:   cbg.Description,
					State:         GroupingAvailable,
					UpstreamState: inaResp.Status,
					Version:       inaResp.Version,
				}
				res.Coding.INACBG = g
				if InvalidINACBGCode(code) {
					g.State = GroupingUngroupable
				} else {
					g.Severity = firstNonEmpty(strings.TrimSpace(cbg.Severity), extractSeverityFromCode(code))
					tariff, err := parseFirstWholeIDR(cbg.Tariff, inaResp.Tariff, cbg.BaseTariff, inaResp.BaseTariff)
					if err != nil {
						return nil, fmt.Errorf("parse eklaim cbg tariff: %w", err)
					}
					if tariff > 0 {
						g.Tariff = &tariff
					}
					res.INACBGCode, res.KelompokKasus, res.SeverityINACBG, res.TarifINACBG = code, cbg.Description, g.Severity, tariff
				}
			}
		}
	}

	for _, candidate := range []struct{ value, source string }{
		{d.BPJSDCSentDttm, SendSourceBPJS},
		{d.KemenkesDCSentDttm, SendSourceKemenkes},
		{d.TglKirim, SendSourceTglKirim},
		{d.SentAt, SendSourceSentAt},
	} {
		if parsed, ok := parseEKlaimTimestamp(candidate.value); ok {
			res.TglKirimKlaim = &parsed
			res.SendDateSource = candidate.source
			break
		}
	}

	if a.enableIDRG && d.Grouper != nil {
		idrg := d.Grouper.ResponseIDRG
		if idrg == nil || firstNonEmpty(idrg.DRGCode, idrg.Code) == "" {
			idrg = d.Grouper.IDRG
		}
		if idrg != nil {
			if code := firstNonEmpty(idrg.DRGCode, idrg.Code); code != "" {
				topups, topupTotal := parseIDRGTopups(idrg.Topup)
				g := &GroupingSummary{
					Code:             code,
					Description:      idrg.DRGDescription,
					State:            GroupingAvailable,
					UpstreamState:    idrg.Status,
					Version:          firstNonEmpty(idrg.LogicVersion, idrg.ScriptVersion),
					CostWeight:       numericText(idrg.CostWeight),
					TotalCostWeight:  numericText(idrg.TotalCostWeight),
					MDCNumber:        strings.TrimSpace(idrg.MDCNumber),
					MDCDescription:   strings.TrimSpace(idrg.MDCDescription),
					KRISCostWeight:   numericText(idrg.KRISCostWeight),
					SubAcuteWeight:   numericText(idrg.SubAcuteWeight),
					ChronicWeight:    numericText(idrg.ChronicWeight),
					NBR:              numericText(idrg.NBR),
					Topups:           topups,
					TopupTotalTariff: topupTotal,
				}
				res.Coding.IDRG = g
				if InvalidIDRGCode(code) {
					g.State = GroupingUngroupable
					g.UngroupableReasonCode = code
				} else {
					res.IDRGFromEKlaim = true
					res.IDRGCode = &code
					if sev := firstNonEmpty(strings.TrimSpace(idrg.Severity), extractSeverityFromCode(code)); sev != "" {
						g.Severity, res.SeverityIDRG = sev, &sev
					}
					if tariff, err := parseFirstWholeIDR(idrg.TotalTarif, idrg.Tariff); err == nil && tariff > 0 {
						g.Tariff, res.TarifIDRGSimulasi = &tariff, &tariff
					}
				}
			}
		}
	}

	res.Coding.AuditFlags = EvaluateClinicalAuditFlags(*res)

	return res, nil
}

func parseIDRGTopups(raw []eklaimIDRGTopup) ([]IDRGTopupItem, *int64) {
	if len(raw) == 0 {
		return nil, nil
	}
	items := make([]IDRGTopupItem, 0, len(raw))
	var total int64
	hasTariff := false
	for _, r := range raw {
		code := strings.TrimSpace(r.Code)
		if code == "" && strings.TrimSpace(r.Description) == "" && strings.TrimSpace(r.Type) == "" {
			continue
		}
		item := IDRGTopupItem{
			Code:        code,
			Description: strings.TrimSpace(r.Description),
			Type:        strings.TrimSpace(r.Type),
			CostWeight:  numericText(r.CostWeight),
		}
		if qty, ok := parseOptionalInt(r.Qty); ok && qty > 0 {
			item.Qty = qty
		}
		if tariff, err := parseWholeIDR(r.Tariff); err == nil && hasRawValue(r.Tariff) {
			t := tariff
			item.Tariff = &t
			total += t
			hasTariff = true
		}
		if len(r.TopupOptions) > 0 {
			opts := make([]IDRGTopupOption, 0, len(r.TopupOptions))
			for _, ro := range r.TopupOptions {
				opt := IDRGTopupOption{
					Code:        strings.TrimSpace(ro.Code),
					Description: strings.TrimSpace(ro.Description),
					Type:        strings.TrimSpace(ro.Type),
					CostWeight:  numericText(ro.CostWeight),
				}
				if tariff, err := parseWholeIDR(ro.Tariff); err == nil && hasRawValue(ro.Tariff) {
					t := tariff
					opt.Tariff = &t
				}
				opts = append(opts, opt)
			}
			item.TopupOptions = opts
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil, nil
	}
	if hasTariff {
		return items, &total
	}
	return items, nil
}

func parseClinicalIndicators(d *eklaimClaimData) *ClinicalIndicators {
	if d == nil {
		return nil
	}
	ci := &ClinicalIndicators{
		AlteplaseInd:      parseOptionalIntPtr(d.AlteplaseInd),
		KantongDarah:      parseOptionalIntPtr(d.KantongDarah),
		DializerSingleUse: parseOptionalIntPtr(d.DializerSingleUse),
		UpgradeClassInd:   parseOptionalIntPtr(d.UpgradeClassInd),
		UpgradeClassClass: strings.TrimSpace(d.UpgradeClassClass),
		UpgradeClassPayor: strings.TrimSpace(d.UpgradeClassPayor),
		KelasRawat:        parseRawString(d.KelasRawat),
		Ventilator:        parseVentilator(d.Ventilator),
		APGAR:             parseAPGAR(d.APGAR),
		Persalinan:        parsePersalinan(d.Persalinan),
		TarifRS:           parseTarifRS(d.TarifRS),
		UmurHari:          firstOptionalIntPtr(d.UsiaHari, d.AgeDays, d.UmurHari),
	}

	if reg := firstNonEmpty(d.SITBNoReg, d.NoRegisterSITB); reg != "" && reg != "-" {
		ci.SITBNoRegisterPresent = true
	}
	ci.SITBValidated = parseSITBValidated(d.SITBValidated, d.SITBStatus)

	if ci.Empty() {
		return nil
	}
	return ci
}

func parseVentilator(raw json.RawMessage) *VentilatorSummary {
	if !isJSONObject(raw) {
		return nil
	}
	var v eklaimVentilator
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	useInd, hasUse := parseOptionalInt(v.UseInd)
	hours, hasHours := parseOptionalInt(v.DurationHours)
	if !hasHours {
		if start, ok1 := parseEKlaimTimestamp(v.StartDttm); ok1 {
			if stop, ok2 := parseEKlaimTimestamp(v.StopDttm); ok2 && stop.After(start) {
				hours = int(stop.Sub(start).Hours())
				hasHours = true
			}
		}
	}
	if !hasUse && !hasHours {
		return nil
	}
	return &VentilatorSummary{
		UseInd:        useInd,
		DurationHours: hours,
	}
}

func parseAPGAR(raw json.RawMessage) *APGARSummary {
	if !isJSONObject(raw) {
		return nil
	}
	var a eklaimAPGAR
	if json.Unmarshal(raw, &a) != nil {
		return nil
	}
	m1 := parseAPGARScore(a.Menit1)
	m5 := parseAPGARScore(a.Menit5)
	if m1 == nil && m5 == nil {
		return nil
	}
	return &APGARSummary{
		Menit1: m1,
		Menit5: m5,
	}
}

func parseAPGARScore(raw *eklaimAPGARScore) *APGARScore {
	if raw == nil {
		return nil
	}
	s := &APGARScore{
		Appearance:  parseOptionalIntPtr(raw.Appearance),
		Pulse:       parseOptionalIntPtr(raw.Pulse),
		Grimace:     parseOptionalIntPtr(raw.Grimace),
		Activity:    parseOptionalIntPtr(raw.Activity),
		Respiration: parseOptionalIntPtr(raw.Respiration),
	}
	if s.Appearance == nil && s.Pulse == nil && s.Grimace == nil && s.Activity == nil && s.Respiration == nil {
		return nil
	}
	return s
}

func parsePersalinan(raw json.RawMessage) *PersalinanSummary {
	if !isJSONObject(raw) {
		return nil
	}
	var p eklaimPersalinan
	if json.Unmarshal(raw, &p) != nil {
		return nil
	}
	shkAmbil := strings.TrimSpace(p.SHKSpesimenAmbil)
	shkLokasi := strings.TrimSpace(p.SHKLokasi)
	shkAlasan := strings.TrimSpace(p.SHKAlasan)
	for _, del := range p.Delivery {
		if shkAmbil == "" {
			shkAmbil = strings.TrimSpace(del.SHKSpesimenAmbil)
		}
		if shkLokasi == "" {
			shkLokasi = strings.TrimSpace(del.SHKLokasi)
		}
		if shkAlasan == "" {
			shkAlasan = strings.TrimSpace(del.SHKAlasan)
		}
	}
	out := &PersalinanSummary{
		UsiaKehamilan:    parseOptionalIntPtr(p.UsiaKehamilan),
		Gravida:          parseOptionalIntPtr(p.Gravida),
		Partus:           parseOptionalIntPtr(p.Partus),
		Abortus:          parseOptionalIntPtr(p.Abortus),
		OnsetKontraksi:   strings.TrimSpace(p.OnsetKontraksi),
		DeliveryCount:    len(p.Delivery),
		SHKSpesimenAmbil: shkAmbil,
		SHKLokasi:        shkLokasi,
		SHKAlasan:        shkAlasan,
	}
	if out.UsiaKehamilan == nil && out.Gravida == nil && out.Partus == nil && out.Abortus == nil &&
		out.OnsetKontraksi == "" && out.DeliveryCount == 0 && out.SHKSpesimenAmbil == "" &&
		out.SHKLokasi == "" && out.SHKAlasan == "" {
		return nil
	}
	return out
}

func parseTarifRS(raw json.RawMessage) *TarifRSBreakdown {
	if !isJSONObject(raw) {
		return nil
	}
	var t eklaimTarifRS
	if json.Unmarshal(raw, &t) != nil {
		return nil
	}
	parseIDR := func(r json.RawMessage) int64 {
		v, err := parseWholeIDR(r)
		if err != nil {
			return 0
		}
		return v
	}
	out := &TarifRSBreakdown{
		ProsedurNonBedah: parseIDR(t.ProsedurNonBedah),
		ProsedurBedah:    parseIDR(t.ProsedurBedah),
		Konsultasi:       parseIDR(t.Konsultasi),
		TenagaAhli:       parseIDR(t.TenagaAhli),
		Keperawatan:      parseIDR(t.Keperawatan),
		Penunjang:        parseIDR(t.Penunjang),
		Radiologi:        parseIDR(t.Radiologi),
		Laboratorium:     parseIDR(t.Laboratorium),
		PelayananDarah:   parseIDR(t.PelayananDarah),
		Rehabilitasi:     parseIDR(t.Rehabilitasi),
		Kamar:            parseIDR(t.Kamar),
		RawatIntensif:    parseIDR(t.RawatIntensif),
		Obat:             parseIDR(t.Obat),
		ObatKronis:       parseIDR(t.ObatKronis),
		ObatKemoterapi:   parseIDR(t.ObatKemoterapi),
		Alkes:            parseIDR(t.Alkes),
		BMHP:             parseIDR(t.BMHP),
		SewaAlat:         parseIDR(t.SewaAlat),
	}
	out.TotalTarifRS = out.ProsedurNonBedah + out.ProsedurBedah + out.Konsultasi + out.TenagaAhli +
		out.Keperawatan + out.Penunjang + out.Radiologi + out.Laboratorium +
		out.PelayananDarah + out.Rehabilitasi + out.Kamar + out.RawatIntensif +
		out.Obat + out.ObatKronis + out.ObatKemoterapi + out.Alkes + out.BMHP + out.SewaAlat
	if out.TotalTarifRS == 0 {
		return nil
	}
	return out
}

func parseSITBValidated(raw json.RawMessage, status string) bool {
	s := strings.ToLower(strings.Trim(strings.TrimSpace(string(raw)), `"`))
	switch s {
	case "1", "true", "valid", "validated":
		return true
	}
	st := strings.ToLower(strings.TrimSpace(status))
	return st == "1" || st == "valid" || st == "validated"
}

func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) >= 2 && trimmed[0] == '{'
}

func hasRawValue(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null" && s != `""`
}

func parseRawString(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == `""` {
		return ""
	}
	return strings.TrimSpace(strings.Trim(s, `"`))
}

func parseOptionalInt(raw json.RawMessage) (int, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == `""` {
		return 0, false
	}
	s = strings.TrimSpace(strings.Trim(s, `"`))
	if s == "" || s == "-" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

func parseOptionalIntPtr(raw json.RawMessage) *int {
	v, ok := parseOptionalInt(raw)
	if !ok {
		return nil
	}
	return &v
}

func firstOptionalIntPtr(raws ...json.RawMessage) *int {
	for _, r := range raws {
		if p := parseOptionalIntPtr(r); p != nil {
			return p
		}
	}
	return nil
}

func (a *LiveAdapter) GetClaimStatus(ctx context.Context, noSEP string) (*EKlaimClaimStatus, error) {
	sep := strings.TrimSpace(noSEP)
	var payload eklaimWSRequest
	payload.Metadata.Method = "get_claim_status"
	payload.Data.NomorSEP = sep

	rawReq, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal eklaim status request: %w", err)
	}

	useDebug := a.debugMode && !isProductionEnv(a.appEnv)
	endpoint := a.baseURL
	var reqBody []byte
	if useDebug {
		u, err := url.Parse(a.baseURL)
		if err != nil {
			return nil, fmt.Errorf("parse eklaim base url: %w", err)
		}
		q := u.Query()
		q.Set("mode", "debug")
		u.RawQuery = q.Encode()
		endpoint = u.String()
		reqBody = rawReq
	} else {
		encrypted, err := crypto.EncryptEKlaim(rawReq, a.secretKey)
		if err != nil {
			return nil, err
		}
		reqBody = []byte(encrypted)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("build eklaim status http request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if a.kodeRS != "" {
		httpReq.Header.Set("X-Kode-RS", a.kodeRS)
	}

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("eklaim status http post: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read eklaim status response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, ClassifyHTTPStatusError(resp.StatusCode)
	}

	var plaintext []byte
	if useDebug {
		plaintext = respBody
	} else {
		plaintext, err = crypto.DecryptEKlaim(string(respBody), a.secretKey)
		if err != nil {
			return nil, err
		}
	}

	var env struct {
		Metadata struct {
			Code    json.RawMessage `json:"code"`
			Message string          `json:"message"`
			ErrorNo string          `json:"error_no,omitempty"`
		} `json:"metadata"`
		Response *struct {
			Data *struct {
				KlaimStatusCD string `json:"klaim_status_cd"`
				Status        string `json:"status"`
			} `json:"data"`
			KlaimStatusCD string `json:"klaim_status_cd"`
			Status        string `json:"status"`
		} `json:"response"`
	}
	if err := json.Unmarshal(plaintext, &env); err != nil {
		return nil, fmt.Errorf("decode eklaim status json: %w", err)
	}

	metaCode := parseMetaCode(env.Metadata.Code)
	if metaCode != 200 {
		return nil, ClassifyWSError(metaCode, env.Metadata.ErrorNo, env.Metadata.Message)
	}
	status := ""
	statusCD := ""
	if env.Response != nil {
		statusCD = strings.TrimSpace(env.Response.KlaimStatusCD)
		status = strings.TrimSpace(env.Response.Status)
		if env.Response.Data != nil {
			statusCD = firstNonEmpty(env.Response.Data.KlaimStatusCD, statusCD)
			status = firstNonEmpty(env.Response.Data.Status, status)
		}
	}
	resolved := firstNonEmpty(status, statusCD)
	return &EKlaimClaimStatus{
		NoSEP:         sep,
		Status:        resolved,
		KlaimStatusCD: statusCD,
	}, nil
}

func (a *LiveAdapter) HealthCheck(ctx context.Context) error {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURL, nil)
	if err != nil {
		return fmt.Errorf("build eklaim health request: %w", err)
	}
	resp, err := a.client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("eklaim health check failed: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode >= 500 {
		return fmt.Errorf("eklaim health check returned status %d", resp.StatusCode)
	}
	return nil
}

func parseMetaCode(raw json.RawMessage) int {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

func parseWholeIDR(raw json.RawMessage) (int64, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == `""` {
		return 0, nil
	}
	s = strings.Trim(s, `"`)
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		s = s[:dot]
	}
	val, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, err
	}
	if val < 0 {
		val = 0
	}
	return val, nil
}

func numericText(raw json.RawMessage) string {
	var value json.Number
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return value.String()
}

func parseFirstWholeIDR(raws ...json.RawMessage) (int64, error) {
	for _, raw := range raws {
		s := strings.TrimSpace(string(raw))
		if s == "" || s == "null" || s == `""` {
			continue
		}
		val, err := parseWholeIDR(raw)
		if err != nil {
			return 0, err
		}
		if val > 0 {
			return val, nil
		}
	}
	return 0, nil
}

func extractSeverityFromCode(code string) string {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" || !strings.Contains(trimmed, "-") {
		return ""
	}
	parts := strings.Split(trimmed, "-")
	last := strings.ToUpper(strings.TrimSpace(parts[len(parts)-1]))
	switch last {
	case "0", "I", "II", "III":
		return last
	default:
		return ""
	}
}

func parseEKlaimTimestamp(s string) (time.Time, bool) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || trimmed == "-" || trimmed == "0000-00-00" || trimmed == "0000-00-00 00:00:00" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func sanitizeCoderID(kodeKoder, coderNIK, coderNM string) string {
	raw := ""
	for _, cand := range []string{kodeKoder, coderNIK, coderNM} {
		trimmed := strings.TrimSpace(cand)
		if trimmed != "" && trimmed != "-" {
			raw = trimmed
			break
		}
	}
	if raw == "" {
		return ""
	}
	if isNumericNIK16(raw) {
		sum := sha256.Sum256([]byte(raw))
		return "KDR-" + strings.ToUpper(hex.EncodeToString(sum[:4]))
	}
	normalized := strings.Join(strings.Fields(raw), " ")
	runes := []rune(normalized)
	if len(runes) > 32 {
		return string(runes[:32])
	}
	return normalized
}

func isNumericNIK16(s string) bool {
	if len(s) != 16 {
		return false
	}
	for i := 0; i < 16; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
