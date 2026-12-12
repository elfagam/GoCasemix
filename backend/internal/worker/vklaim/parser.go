package vklaim

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// rawMonitoringResponse mirrors the decrypted BPJS V-Klaim monitoring JSON.
// ZERO PII INVARIANT: The `peserta` object (nama, noKartu, noMR) is intentionally
// omitted from vklaimRawItem so encoding/json discards all patient PII in-memory.
type rawMonitoringResponse struct {
	Klaim []vklaimRawItem `json:"klaim"`
}

type vklaimRawItem struct {
	NoSEP         string         `json:"noSEP"`
	Status        string         `json:"status"`
	TglVerifikasi string         `json:"tglVerifikasi"`
	Biaya         vklaimRawBiaya `json:"biaya"`
}

type vklaimRawBiaya struct {
	BySetujui json.RawMessage `json:"bySetujui"`
}

// ParseMonitoringJSON parses decrypted V-Klaim JSON into Zero-PII VKlaimRecord slices.
// Any `peserta` fields (`nama`, `noKartu`, `noMR`) are discarded immediately in-memory.
func ParseMonitoringJSON(decryptedJSON string) ([]VKlaimRecord, error) {
	var env rawMonitoringResponse
	if err := json.Unmarshal([]byte(decryptedJSON), &env); err != nil {
		return nil, fmt.Errorf("unmarshal vklaim monitoring json: %w", err)
	}

	records := make([]VKlaimRecord, 0, len(env.Klaim))
	for _, item := range env.Klaim {
		noSEP := strings.TrimSpace(item.NoSEP)
		if noSEP == "" {
			continue
		}
		approved, err := parseWholeIDR(item.Biaya.BySetujui)
		if err != nil {
			return nil, fmt.Errorf("parse bySetujui for sep %s: %w", noSEP, err)
		}
		var tglVerif *time.Time
		if ts := strings.TrimSpace(item.TglVerifikasi); ts != "" {
			if parsed, err := time.Parse("2006-01-02", ts); err == nil {
				u := parsed.UTC()
				tglVerif = &u
			}
		}
		records = append(records, VKlaimRecord{
			NoSEP:             noSEP,
			StatusKlaim:       normalizeVKlaimStatus(item.Status),
			NilaiDisetujui:    approved,
			TglVerifikasiBPJS: tglVerif,
		})
	}
	return records, nil
}

func parseWholeIDR(raw json.RawMessage) (int64, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == `""` {
		return 0, nil
	}
	s = strings.Trim(s, `"`)
	// Strip decimal part if BPJS sends "7850000.00" without using float64 for money.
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

func normalizeVKlaimStatus(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "LAYAK", "DISETUJUI", "SELESAI":
		return "LAYAK"
	case "PENDING", "PROSES VERIFIKASI", "PENDING VERIFIKASI":
		return "PENDING"
	case "DISPUTE", "SENGKETA":
		return "DISPUTE"
	case "TIDAK_LAYAK", "TIDAK LAYAK", "DITOLAK":
		return "TIDAK_LAYAK"
	case "TERKIRIM", "PROSES KLAIM":
		return "TERKIRIM"
	default:
		return "TERKIRIM"
	}
}
