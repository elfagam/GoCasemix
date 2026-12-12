package vklaim

import (
	"context"
	"time"
)

// VKlaimRecord represents BPJS V-Klaim claim monitoring status with PII stripped in-memory.
// Strictly excludes peserta (nama, noKartu, noMR).
type VKlaimRecord struct {
	NoSEP             string     `json:"no_sep"`
	StatusKlaim       string     `json:"status_klaim"`
	NilaiDisetujui    int64      `json:"nilai_disetujui"`
	TarifINACBG       int64      `json:"tarif_inacbg"`
	INACBGCode        string     `json:"ina_cbg_code,omitempty"`
	TglVerifikasiBPJS *time.Time `json:"tgl_verifikasi_bpjs,omitempty"`
}

// VKlaimProvider is the pluggable adapter contract for Worker C (live | mock).
type VKlaimProvider interface {
	FetchClaimMonitoring(ctx context.Context, tglPulang time.Time, jenisRawat string, statusKlaim string) ([]VKlaimRecord, error)
	HealthCheck(ctx context.Context) error
}

// MockAdapter simulates V-Klaim BPJS verification statuses without any PII.
type MockAdapter struct{}

func NewMockAdapter() *MockAdapter {
	return &MockAdapter{}
}

func (m *MockAdapter) FetchClaimMonitoring(_ context.Context, tglPulang time.Time, jenisRawat string, _ string) ([]VKlaimRecord, error) {
	if jenisRawat != "" && jenisRawat != "RI" {
		return nil, nil
	}
	verified := tglPulang.UTC()
	return []VKlaimRecord{
		{
			NoSEP:             "1801R0010127V000101",
			StatusKlaim:       "LAYAK",
			NilaiDisetujui:    7850000,
			TglVerifikasiBPJS: &verified,
		},
	}, nil
}

func (m *MockAdapter) HealthCheck(_ context.Context) error {
	return nil
}
