package simrs

import (
	"context"
	"fmt"
	"time"
)

// FetchEpisodesRequest defines incremental or date-range query options for SIMRS Khanza.
type FetchEpisodesRequest struct {
	UpdatedSince  *time.Time
	TglPulangFrom *time.Time
	TglPulangTo   *time.Time
	JenisRawat    string // optional: RI | RJ
	Cursor        string
	Limit         int
}

// Pagination carries opaque cursor pagination metadata.
type Pagination struct {
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
	Limit      int    `json:"limit"`
}

// SIMRSEpisode represents one SEP episode sourced from SIMRS Khanza Read-Only.
// Zero PII: strictly excludes nama_pasien, nik, no_rkm_medis, no_kartu, alamat, tgl_lahir.
type SIMRSEpisode struct {
	NoSEP                   string     `json:"no_sep"`
	TglPulang               time.Time  `json:"tgl_pulang"`
	JenisRawat              string     `json:"jenis_rawat"`
	SMFCode                 string     `json:"smf_code"`
	KelasRawat              string     `json:"kelas_rawat"`
	KodeDPJP                string     `json:"kode_dpjp"`
	BiayaRiilRS             int64      `json:"biaya_riil_rs"`
	LOSHari                 int16      `json:"los_hari"`
	IsResume24Jam           *bool      `json:"is_resume_24_jam,omitempty"`
	ResumeSignedAt          *time.Time `json:"resume_signed_at,omitempty"`
	IsReadmisi30Hari        bool       `json:"is_readmisi_30_hari"`
	HariSejakPulangTerakhir *int16     `json:"hari_sejak_pulang_terakhir,omitempty"`
	SIMRSUpdatedAt          time.Time  `json:"simrs_updated_at"`
}

// FetchEpisodesResponse is the paginated response envelope for SIMRSProvider.
type FetchEpisodesResponse struct {
	Data       []SIMRSEpisode `json:"data"`
	Pagination Pagination     `json:"pagination"`
}

// SIMRSProvider is the pluggable adapter contract for Worker A (http | mysql_ro | mock).
type SIMRSProvider interface {
	FetchEpisodes(ctx context.Context, req FetchEpisodesRequest) (FetchEpisodesResponse, error)
	FetchEpisodeBySEP(ctx context.Context, noSEP string) (*SIMRSEpisode, error)
	HealthCheck(ctx context.Context) error
}

// MockAdapter provides deterministic Zero-PII episodes for local dev and CI.
type MockAdapter struct{}

func NewMockAdapter() *MockAdapter {
	return &MockAdapter{}
}

func (m *MockAdapter) FetchEpisodes(_ context.Context, req FetchEpisodesRequest) (FetchEpisodesResponse, error) {
	limit := req.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	now := time.Now().UTC()
	resumeOK := true
	daysSince := int16(19)
	signed := now.Add(-4 * time.Hour)

	episodes := []SIMRSEpisode{
		{
			NoSEP:                   "1801R0010127V000101",
			TglPulang:               now.AddDate(0, 0, -2),
			JenisRawat:              "RI",
			SMFCode:                 "PENYAKIT_DALAM",
			KelasRawat:              "KELAS_2",
			KodeDPJP:                "DPJP-PD-04",
			BiayaRiilRS:             8450000,
			LOSHari:                 6,
			IsResume24Jam:           &resumeOK,
			ResumeSignedAt:          &signed,
			IsReadmisi30Hari:        true,
			HariSejakPulangTerakhir: &daysSince,
			SIMRSUpdatedAt:          now,
		},
		{
			NoSEP:            "1801R0010127V000102",
			TglPulang:        now.AddDate(0, 0, -1),
			JenisRawat:       "RJ",
			SMFCode:          "BEDAH",
			KelasRawat:       "NON_KELAS",
			KodeDPJP:         "DPJP-BD-02",
			BiayaRiilRS:      325000,
			LOSHari:          0,
			IsReadmisi30Hari: false,
			SIMRSUpdatedAt:   now,
		},
	}

	return FetchEpisodesResponse{
		Data:       episodes,
		Pagination: Pagination{HasMore: false, Limit: limit},
	}, nil
}

func (m *MockAdapter) FetchEpisodeBySEP(ctx context.Context, noSEP string) (*SIMRSEpisode, error) {
	resp, err := m.FetchEpisodes(ctx, FetchEpisodesRequest{Limit: 10})
	if err != nil {
		return nil, err
	}
	for i := range resp.Data {
		if resp.Data[i].NoSEP == noSEP {
			return &resp.Data[i], nil
		}
	}
	return nil, fmt.Errorf("mock SIMRS episode not found for no_sep=%s", noSEP)
}

func (m *MockAdapter) HealthCheck(_ context.Context) error {
	return nil
}
