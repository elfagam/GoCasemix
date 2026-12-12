package vklaim

import (
	"context"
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

// LiveAdapter queries BPJS V-Klaim REST Monitoring API with HMAC-SHA256 headers,
// decrypts AES-256-CBC + LZ-String payloads, and strips all patient PII in-memory.
type LiveAdapter struct {
	baseURL   string
	consID    string
	secretKey string
	userKey   string
	client    *http.Client
	nowFn     func() time.Time
}

// NewLiveAdapter creates a live BPJS V-Klaim monitoring adapter.
func NewLiveAdapter(baseURL, consID, secretKey, userKey string, client *http.Client) *LiveAdapter {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &LiveAdapter{
		baseURL:   strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		consID:    strings.TrimSpace(consID),
		secretKey: strings.TrimSpace(secretKey),
		userKey:   strings.TrimSpace(userKey),
		client:    client,
		nowFn:     func() time.Time { return time.Now().UTC() },
	}
}

type vklaimEnvelope struct {
	MetaData struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
	} `json:"metaData"`
	Response json.RawMessage `json:"response"`
}

func (a *LiveAdapter) FetchClaimMonitoring(ctx context.Context, tglPulang time.Time, jenisRawat string, statusKlaim string) ([]VKlaimRecord, error) {
	tgl := tglPulang.UTC().Format("2006-01-02")
	jns := mapJenisPelayanan(jenisRawat)

	endpoint := fmt.Sprintf("%s/Monitoring/Klaim/Tanggal/%s/JnsPelayanan/%s", a.baseURL, tgl, jns)
	if st := strings.TrimSpace(statusKlaim); st != "" {
		endpoint += "/Status/" + url.PathEscape(st)
	}

	ts := strconv.FormatInt(a.nowFn().UTC().Unix(), 10)
	sig := crypto.GenerateVKlaimSignature(a.consID, a.secretKey, ts)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build vklaim request: %w", err)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("X-cons-id", a.consID)
	httpReq.Header.Set("X-timestamp", ts)
	httpReq.Header.Set("X-signature", sig)
	httpReq.Header.Set("user_key", a.userKey)

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("vklaim http get: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("read vklaim response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("vklaim http status %d", resp.StatusCode)
	}

	var env vklaimEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("decode vklaim envelope: %w", err)
	}

	code := strings.Trim(strings.TrimSpace(string(env.MetaData.Code)), `"`)
	// BPJS returns code 201 when no monitoring records exist for that date/service type.
	if code == "201" {
		return nil, nil
	}
	if code != "200" {
		return nil, fmt.Errorf("vklaim api error code=%s: %s", code, env.MetaData.Message)
	}

	rawResp := strings.TrimSpace(string(env.Response))
	if rawResp == "" || rawResp == "null" || rawResp == `""` {
		return nil, nil
	}

	var encryptedB64 string
	if err := json.Unmarshal(env.Response, &encryptedB64); err != nil {
		return nil, fmt.Errorf("decode vklaim encrypted response string: %w", err)
	}
	if strings.TrimSpace(encryptedB64) == "" {
		return nil, nil
	}

	decryptedJSON, err := crypto.DecryptVKlaimResponse(encryptedB64, a.consID, a.secretKey, ts)
	if err != nil {
		return nil, err
	}

	return ParseMonitoringJSON(decryptedJSON)
}

func (a *LiveAdapter) HealthCheck(ctx context.Context) error {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURL, nil)
	if err != nil {
		return fmt.Errorf("build vklaim health request: %w", err)
	}
	resp, err := a.client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("vklaim health check failed: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode >= 500 {
		return fmt.Errorf("vklaim health check returned status %d", resp.StatusCode)
	}
	return nil
}

func mapJenisPelayanan(jenisRawat string) string {
	switch strings.ToUpper(strings.TrimSpace(jenisRawat)) {
	case "RJ", "2":
		return "2"
	default:
		return "1"
	}
}
