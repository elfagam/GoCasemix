package simrs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/config"
)

func TestHTTPAdapterFetchEpisodesPaginationAndAuth(t *testing.T) {
	now := time.Date(2027, 1, 15, 10, 0, 0, 0, time.UTC)
	since := now.Add(-24 * time.Hour)

	var seenAuth []string
	var seenCursors []string
	var seenUpdatedSince string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case "/api/v1/casemix/episodes":
			seenAuth = append(seenAuth, r.Header.Get("Authorization"))
			cursor := r.URL.Query().Get("cursor")
			seenCursors = append(seenCursors, cursor)
			seenUpdatedSince = r.URL.Query().Get("updated_since")

			w.Header().Set("Content-Type", "application/json")
			if cursor == "" {
				_ = json.NewEncoder(w).Encode(FetchEpisodesResponse{
					Data: []SIMRSEpisode{
						{
							NoSEP:          "1801R0010127V000201",
							TglPulang:      now.AddDate(0, 0, -1),
							JenisRawat:     "RI",
							SMFCode:        "PENYAKIT_DALAM",
							KelasRawat:     "KELAS_2",
							KodeDPJP:       "DPJP-01",
							BiayaRiilRS:    5200000,
							LOSHari:        4,
							SIMRSUpdatedAt: now,
						},
					},
					Pagination: Pagination{
						NextCursor: "cursor-page-2",
						HasMore:    true,
						Limit:      1,
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(FetchEpisodesResponse{
				Data: []SIMRSEpisode{
					{
						NoSEP:          "1801R0010127V000202",
						TglPulang:      now,
						JenisRawat:     "RJ",
						SMFCode:        "BEDAH",
						KelasRawat:     "NON_KELAS",
						KodeDPJP:       "DPJP-02",
						BiayaRiilRS:    350000,
						LOSHari:        0,
						SIMRSUpdatedAt: now,
					},
				},
				Pagination: Pagination{
					HasMore: false,
					Limit:   1,
				},
			})
		case "/api/v1/casemix/episodes/1801R0010127V000201":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(SIMRSEpisode{
				NoSEP:          "1801R0010127V000201",
				JenisRawat:     "RI",
				BiayaRiilRS:    5200000,
				SIMRSUpdatedAt: now,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	adapter := NewHTTPAdapter(srv.URL+"/", "secret-bearer-token", srv.Client())

	if err := adapter.HealthCheck(context.Background()); err != nil {
		t.Fatalf("HealthCheck failed: %v", err)
	}

	page1, err := adapter.FetchEpisodes(context.Background(), FetchEpisodesRequest{
		UpdatedSince: &since,
		Limit:        1,
	})
	if err != nil {
		t.Fatalf("page1 FetchEpisodes failed: %v", err)
	}
	if !page1.Pagination.HasMore || page1.Pagination.NextCursor != "cursor-page-2" || len(page1.Data) != 1 {
		t.Fatalf("unexpected page1 response: %+v", page1)
	}

	page2, err := adapter.FetchEpisodes(context.Background(), FetchEpisodesRequest{
		UpdatedSince: &since,
		Cursor:       page1.Pagination.NextCursor,
		Limit:        1,
	})
	if err != nil {
		t.Fatalf("page2 FetchEpisodes failed: %v", err)
	}
	if page2.Pagination.HasMore || len(page2.Data) != 1 || page2.Data[0].NoSEP != "1801R0010127V000202" {
		t.Fatalf("unexpected page2 response: %+v", page2)
	}

	if len(seenAuth) != 2 || seenAuth[0] != "Bearer secret-bearer-token" || seenAuth[1] != "Bearer secret-bearer-token" {
		t.Errorf("Authorization headers = %v, want Bearer secret-bearer-token", seenAuth)
	}
	if seenUpdatedSince != since.UTC().Format(time.RFC3339) {
		t.Errorf("updated_since = %q, want %q", seenUpdatedSince, since.UTC().Format(time.RFC3339))
	}
	if len(seenCursors) != 2 || seenCursors[0] != "" || seenCursors[1] != "cursor-page-2" {
		t.Errorf("cursors = %v", seenCursors)
	}

	single, err := adapter.FetchEpisodeBySEP(context.Background(), "1801R0010127V000201")
	if err != nil {
		t.Fatalf("FetchEpisodeBySEP failed: %v", err)
	}
	if single.NoSEP != "1801R0010127V000201" || single.BiayaRiilRS != 5200000 {
		t.Errorf("unexpected single episode: %+v", single)
	}
}

func TestMySQLROQueryZeroPIIInvariant(t *testing.T) {
	upper := strings.ToUpper(zeroPIIEpisodesBaseQuery)
	if strings.Contains(upper, "WITH ") {
		t.Errorf("SQL query must use derived tables (MySQL 5.7 compatible), not CTE WITH syntax")
	}
	for _, want := range []string{
		"AS KI_AGG",
		"WHERE BILLING.NO_RAWAT = PAGE.NO_RAWAT",
		"LEFT JOIN (",
		"LEFT JOIN SPESIALIS S_BPJS",
		"FROM BRIDGING_SEP BS_RI",
	} {
		if !strings.Contains(upper, want) {
			t.Errorf("expected derived table clause %q in SQL query", want)
		}
	}

	// Verify outer SELECT never projects patient identity columns.
	parts := strings.SplitN(zeroPIIEpisodesBaseQuery, "FROM (", 2)
	if len(parts) != 2 {
		t.Fatalf("expected outer SELECT ... FROM (...) derived table structure")
	}
	outerSelect := strings.ToLower(parts[0])
	for _, forbidden := range []string{"no_rkm_medis", "nm_pasien", "no_ktp", "no_peserta", "alamat", "tgl_lahir"} {
		if strings.Contains(outerSelect, forbidden) {
			t.Errorf("outer SELECT must not project PII column %q", forbidden)
		}
	}
}

func TestNewProviderFactory(t *testing.T) {
	p, err := NewProvider(config.Config{SIMRSAdapterMode: "mock"})
	if err != nil {
		t.Fatalf("mock provider error: %v", err)
	}
	if _, ok := p.(*MockAdapter); !ok {
		t.Errorf("expected *MockAdapter, got %T", p)
	}

	p, err = NewProvider(config.Config{SIMRSAdapterMode: "http", SIMRSAPIBaseURL: "http://simrs.local"})
	if err != nil {
		t.Fatalf("http provider error: %v", err)
	}
	if _, ok := p.(*HTTPAdapter); !ok {
		t.Errorf("expected *HTTPAdapter, got %T", p)
	}

	p, err = NewProvider(config.Config{SIMRSAdapterMode: "mysql_ro", SIMRSMySQLRODSN: "ro:pw@tcp(127.0.0.1:3306)/sik?parseTime=true"})
	if err != nil {
		t.Fatalf("mysql_ro provider error: %v", err)
	}
	mysqlProv, ok := p.(*MySQLROAdapter)
	if !ok {
		t.Errorf("expected *MySQLROAdapter, got %T", p)
	} else {
		_ = mysqlProv.Close()
	}

	if _, err := NewProvider(config.Config{SIMRSAdapterMode: "invalid"}); err == nil {
		t.Error("expected error for unsupported SIMRS_ADAPTER_MODE")
	}
}
