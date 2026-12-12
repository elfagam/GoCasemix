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
	NoSEP         string          `json:"noSEP"`
	Status        string          `json:"status"`
	TglVerifikasi string          `json:"tglVerifikasi"`
	Inacbg        vklaimRawINACBG `json:"Inacbg"`
	Biaya         vklaimRawBiaya  `json:"biaya"`
}

type vklaimRawINACBG struct {
	Kode string `json:"kode"`
}

type vklaimRawBiaya struct {
	ByPengajuan   json.RawMessage `json:"byPengajuan"`
	BySetujui     json.RawMessage `json:"bySetujui"`
	ByTarifGruper json.RawMessage `json:"byTarifGruper"`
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
		gruper, err := parseWholeIDR(item.Biaya.ByTarifGruper)
		if err != nil {
			return nil, fmt.Errorf("parse byTarifGruper for sep %s: %w", noSEP, err)
		}
		pengajuan, err := parseWholeIDR(item.Biaya.ByPengajuan)
		if err != nil {
			return nil, fmt.Errorf("parse byPengajuan for sep %s: %w", noSEP, err)
		}
		tarifINACBG := gruper
		if tarifINACBG <= 0 {
			tarifINACBG = pengajuan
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
			TarifINACBG:       tarifINACBG,
			INACBGCode:        strings.TrimSpace(item.Inacbg.Kode),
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
	status := strings.ToUpper(strings.TrimSpace(raw))
	// BPJS prefixes monitoring labels with the status code, e.g. "3#Klaim".
	code, _, _ := strings.Cut(status, "#")
	switch strings.TrimSpace(code) {
	case "1":
		return "TERKIRIM"
	case "2":
		return "PENDING"
	case "3":
		return "LAYAK"
	case "4":
		return "TIDAK_LAYAK"
	}
	switch status {
	case "LAYAK", "DISETUJUI", "SELESAI", "KLAIM":
		return "LAYAK"
	case "PENDING", "PENDING VERIFIKASI", "KLAIM PENDING":
		return "PENDING"
	case "DISPUTE", "SENGKETA":
		return "DISPUTE"
	case "TIDAK_LAYAK", "TIDAK LAYAK", "KLAIM TIDAK LAYAK", "DITOLAK":
		return "TIDAK_LAYAK"
	case "TERKIRIM", "PROSES KLAIM", "PROSES VERIFIKASI":
		return "TERKIRIM"
	default:
		return "TERKIRIM"
	}
}
