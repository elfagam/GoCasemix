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
}

type eklaimGrouperData struct {
	ResponseINACBG *eklaimGrouperINACBG `json:"response_inacbg"`
	Response       *eklaimGrouperINACBG `json:"response"`
	ResponseIDRG   *eklaimIDRG          `json:"response_idrg"`
	IDRG           *eklaimIDRG          `json:"idrg"`
}

type eklaimGrouperINACBG struct {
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

type eklaimIDRG struct {
	// E-Klaim 5.10.7 response_idrg fields
	DRGCode        string          `json:"drg_code"`
	DRGDescription string          `json:"drg_description"`
	TotalTarif     json.RawMessage `json:"total_tarif"`
	CostWeight     json.RawMessage `json:"cost_weight"`
	MDCNumber      string          `json:"mdc_number"`
	// Legacy idrg / response_idrg fields
	Code     string          `json:"code"`
	Severity string          `json:"severity"`
	Tariff   json.RawMessage `json:"tariff"`
}

func (a *LiveAdapter) GetClaimData(ctx context.Context, noSEP string) (*EKlaimGroupingResult, error) {
	var payload eklaimWSRequest
	payload.Metadata.Method = "get_claim_data"
	payload.Data.NomorSEP = strings.TrimSpace(noSEP)

	rawReq, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal eklaim request: %w", err)
	}

	encrypted, err := crypto.EncryptEKlaim(rawReq, a.secretKey)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL, bytes.NewBufferString(encrypted))
	if err != nil {
		return nil, fmt.Errorf("build eklaim http request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "text/plain; charset=utf-8")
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
		return nil, fmt.Errorf("eklaim http status %d", resp.StatusCode)
	}

	plaintext, err := crypto.DecryptEKlaim(string(respBody), a.secretKey)
	if err != nil {
		return nil, err
	}

	var env eklaimWSResponse
	if err := json.Unmarshal(plaintext, &env); err != nil {
		return nil, fmt.Errorf("decode eklaim response json: %w", err)
	}

	metaCode := parseMetaCode(env.Metadata.Code)
	if metaCode == 400 && strings.EqualFold(strings.TrimSpace(env.Metadata.ErrorNo), "E2004") {
		return nil, fmt.Errorf("%w: sep=%s (%s)", ErrClaimNotFound, strings.TrimSpace(noSEP), env.Metadata.Message)
	}
	if metaCode != 200 {
		return nil, fmt.Errorf("eklaim ws error code=%d (%s): %s", metaCode, env.Metadata.ErrorNo, env.Metadata.Message)
	}
	if env.Response == nil || env.Response.Data == nil {
		return nil, nil
	}

	d := env.Response.Data
	res := &EKlaimGroupingResult{
		NoSEP:     strings.TrimSpace(d.NomorSEP),
		KodeKoder: sanitizeCoderID(d.KodeKoder, d.CoderNIK, d.CoderNM),
	}
	if res.NoSEP == "" {
		res.NoSEP = strings.TrimSpace(noSEP)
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
			res.INACBGCode = strings.TrimSpace(cbg.Code)
			res.KelompokKasus = strings.TrimSpace(cbg.Description)
			res.SeverityINACBG = firstNonEmpty(strings.TrimSpace(cbg.Severity), extractSeverityFromCode(res.INACBGCode))
			tarif, err := parseFirstWholeIDR(cbg.Tariff, inaResp.Tariff, cbg.BaseTariff, inaResp.BaseTariff)
			if err != nil {
				return nil, fmt.Errorf("parse eklaim cbg tariff for sep %s: %w", res.NoSEP, err)
			}
			res.TarifINACBG = tarif
		}
	}

	for _, ts := range []string{d.BPJSDCSentDttm, d.KemenkesDCSentDttm, d.TglKirim, d.SentAt} {
		if parsed, ok := parseEKlaimTimestamp(ts); ok {
			res.TglKirimKlaim = &parsed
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
				res.IDRGCode = &code
				if sev := firstNonEmpty(strings.TrimSpace(idrg.Severity), extractSeverityFromCode(code)); sev != "" {
					res.SeverityIDRG = &sev
				}
				if tarif, err := parseFirstWholeIDR(idrg.TotalTarif, idrg.Tariff); err == nil && tarif > 0 {
					res.TarifIDRGSimulasi = &tarif
				}
			}
		}
	}

	return res, nil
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
