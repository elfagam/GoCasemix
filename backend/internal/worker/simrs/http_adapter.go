package simrs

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
)

// HTTPAdapter fetches Zero-PII episodes from a SIMRS Khanza read-only HTTP API.
type HTTPAdapter struct {
	baseURL string
	token   string
	client  *http.Client
}

// NewHTTPAdapter creates a SIMRS HTTP adapter with safe default HTTP timeouts.
func NewHTTPAdapter(baseURL, token string, client *http.Client) *HTTPAdapter {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &HTTPAdapter{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		token:   strings.TrimSpace(token),
		client:  client,
	}
}

func (a *HTTPAdapter) FetchEpisodes(ctx context.Context, req FetchEpisodesRequest) (FetchEpisodesResponse, error) {
	u, err := url.Parse(a.baseURL + "/api/v1/casemix/episodes")
	if err != nil {
		return FetchEpisodesResponse{}, fmt.Errorf("parse simrs episodes url: %w", err)
	}

	q := u.Query()
	if req.UpdatedSince != nil && !req.UpdatedSince.IsZero() {
		q.Set("updated_since", req.UpdatedSince.UTC().Format(time.RFC3339))
	}
	if req.TglPulangFrom != nil && !req.TglPulangFrom.IsZero() {
		q.Set("tgl_pulang_from", req.TglPulangFrom.UTC().Format("2006-01-02"))
	}
	if req.TglPulangTo != nil && !req.TglPulangTo.IsZero() {
		q.Set("tgl_pulang_to", req.TglPulangTo.UTC().Format("2006-01-02"))
	}
	if strings.TrimSpace(req.JenisRawat) != "" {
		q.Set("jenis_rawat", strings.TrimSpace(req.JenisRawat))
	}
	if strings.TrimSpace(req.Cursor) != "" {
		q.Set("cursor", strings.TrimSpace(req.Cursor))
	}
	limit := req.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q.Set("limit", strconv.Itoa(limit))
	u.RawQuery = q.Encode()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return FetchEpisodesResponse{}, fmt.Errorf("build simrs request: %w", err)
	}
	a.applyHeaders(httpReq)

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return FetchEpisodesResponse{}, fmt.Errorf("simrs http fetch episodes: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return FetchEpisodesResponse{}, fmt.Errorf("read simrs response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return FetchEpisodesResponse{}, fmt.Errorf("simrs http status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var out FetchEpisodesResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return FetchEpisodesResponse{}, fmt.Errorf("decode simrs episodes json: %w", err)
	}
	if out.Pagination.Limit == 0 {
		out.Pagination.Limit = limit
	}
	return out, nil
}

func (a *HTTPAdapter) FetchEpisodeBySEP(ctx context.Context, noSEP string) (*SIMRSEpisode, error) {
	endpoint := a.baseURL + "/api/v1/casemix/episodes/" + url.PathEscape(strings.TrimSpace(noSEP))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build simrs episode request: %w", err)
	}
	a.applyHeaders(httpReq)

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("simrs http fetch episode by sep: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("read simrs episode response: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("simrs episode not found for no_sep=%s", noSEP)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("simrs http status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	// Support both {"data": {...}} envelope and bare SIMRSEpisode JSON.
	var envelope struct {
		Data *SIMRSEpisode `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err == nil && envelope.Data != nil && envelope.Data.NoSEP != "" {
		return envelope.Data, nil
	}

	var ep SIMRSEpisode
	if err := json.Unmarshal(body, &ep); err != nil {
		return nil, fmt.Errorf("decode simrs episode json: %w", err)
	}
	if ep.NoSEP == "" {
		return nil, fmt.Errorf("simrs episode payload missing no_sep")
	}
	return &ep, nil
}

func (a *HTTPAdapter) HealthCheck(ctx context.Context) error {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURL+"/health", nil)
	if err != nil {
		return fmt.Errorf("build simrs health request: %w", err)
	}
	a.applyHeaders(httpReq)

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("simrs health check failed: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("simrs health check returned status %d", resp.StatusCode)
	}
	return nil
}

func (a *HTTPAdapter) applyHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/json")
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
}
