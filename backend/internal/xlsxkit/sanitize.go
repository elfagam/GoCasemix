package xlsxkit

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

const (
	// DefaultMaxUploadBytes enforces the 5 MB upload ceiling for Excel imports.
	DefaultMaxUploadBytes int64 = 5 * 1024 * 1024
	// DefaultMaxRows enforces the 1,000 data-row ceiling per Excel import.
	DefaultMaxRows int = 1000
)

var (
	ErrFileTooLarge  = errors.New("ukuran file melebihi batas maksimal 5 MB")
	ErrTooManyRows   = errors.New("jumlah baris data melebihi batas maksimal 1.000 baris")
	ErrEmptyWorkbook = errors.New("file Excel kosong atau tidak memiliki baris header")
	ErrInvalidXLSX   = errors.New("format file .xlsx tidak valid atau rusak")
	ErrSheetNotFound = errors.New("sheet Excel yang diminta tidak ditemukan")
)

// SanitizeCell neutralizes OWASP Spreadsheet/CSV Formula Injection by prefixing
// string values that begin with '=', '+', '-', '@', '\t', or '\r' (ignoring leading spaces)
// with a single quote.
func SanitizeCell(s string) string {
	trimmed := strings.TrimLeft(s, " ")
	if trimmed == "" {
		return s
	}
	switch trimmed[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	default:
		return s
	}
}

// SanitizeAny applies SanitizeCell to string values while preserving numeric
// and boolean types for native Excel cell formatting.
func SanitizeAny(v any) any {
	switch val := v.(type) {
	case string:
		return SanitizeCell(val)
	case *string:
		if val == nil {
			return ""
		}
		return SanitizeCell(*val)
	default:
		return v
	}
}

// NormalizeHeader converts an Excel header cell into a canonical lowercase,
// single-space-separated token for deterministic matching.
func NormalizeHeader(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	lastSpace := true
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

// safeOperationalHeaders lists operational column headers that contain words like
// "nama" or "no" but refer to hospital staff/units/claims rather than patient PII.
var safeOperationalHeaders = map[string]struct{}{
	"no sep":          {},
	"nomor sep":       {},
	"sep":             {},
	"nama pic":        {},
	"pic":             {},
	"pic name":        {},
	"nama unit":       {},
	"unit asal":       {},
	"nama smf":        {},
	"smf":             {},
	"smf code":        {},
	"nama koder":      {},
	"kode koder":      {},
	"koder":           {},
	"nama dpjp":       {},
	"kode dpjp":       {},
	"dpjp":            {},
	"nama petugas":    {},
	"nama verifikator": {},
}

// exactPIIHeaders lists normalized header names that strictly represent patient PII
// and MUST be stripped at the cell-reading layer (CKL-026 Zero-PII Gate).
var exactPIIHeaders = map[string]struct{}{
	"no rm":                {},
	"norm":                 {},
	"rm":                   {},
	"nomor rm":             {},
	"no rekam medis":       {},
	"nomor rekam medis":    {},
	"rekam medis":          {},
	"mrn":                  {},
	"medical record":       {},
	"medical record number": {},
	"nama":                 {},
	"nama pasien":          {},
	"nama lengkap":         {},
	"pasien":               {},
	"patient":              {},
	"patient name":         {},
	"full name":            {},
	"nik":                  {},
	"no nik":               {},
	"nomor nik":            {},
	"ktp":                  {},
	"no ktp":               {},
	"nomor ktp":            {},
	"no kartu":             {},
	"no kartu bpjs":        {},
	"nomor kartu bpjs":     {},
	"no peserta":           {},
	"nomor peserta":        {},
	"noka":                 {},
	"tgl lahir":            {},
	"tanggal lahir":        {},
	"ttl":                  {},
	"tempat tanggal lahir": {},
	"dob":                  {},
	"date of birth":        {},
	"birth date":           {},
	"birthdate":            {},
	"alamat":               {},
	"alamat pasien":        {},
	"address":              {},
	"no hp":                {},
	"nomor hp":             {},
	"hp":                   {},
	"handphone":            {},
	"no telp":              {},
	"no telepon":           {},
	"nomor telepon":        {},
	"telepon":              {},
	"telp":                 {},
	"phone":                {},
	"phone number":         {},
	"email":                {},
	"email pasien":         {},
}

// IsPIIColumn returns true if the Excel column header corresponds to patient PII
// that must never enter structs, database tables, audit logs, or API responses.
func IsPIIColumn(header string) bool {
	norm := NormalizeHeader(header)
	if norm == "" {
		return false
	}
	if _, safe := safeOperationalHeaders[norm]; safe {
		return false
	}
	if _, exact := exactPIIHeaders[norm]; exact {
		return true
	}
	// Prefix/token checks for common Indonesian spreadsheet variations
	// e.g. "No. RM Pasien", "Nama Pasien (L/P)", "NIK KTP", "Tgl Lahir Pasien".
	piiPhrases := []string{
		"no rm",
		"rekam medis",
		"nama pasien",
		"patient name",
		"tgl lahir",
		"tanggal lahir",
		"date of birth",
		"nik",
		"no ktp",
		"alamat pasien",
		"no hp",
		"no telp",
		"no telepon",
	}
	for _, phrase := range piiPhrases {
		if strings.Contains(norm, phrase) {
			return true
		}
	}
	return false
}

// DetectAndStripPIIColumns removes any PII columns from headers and rows at the
// cell-reading boundary, returning the cleaned headers, cleaned rows, and the list
// of stripped original header names (never cell values).
func DetectAndStripPIIColumns(headers []string, rows [][]string) (cleanHeaders []string, cleanRows [][]string, strippedColumns []string) {
	keepIdx := make([]int, 0, len(headers))
	cleanHeaders = make([]string, 0, len(headers))
	strippedColumns = make([]string, 0)

	for i, h := range headers {
		trimmed := strings.TrimSpace(h)
		if IsPIIColumn(trimmed) {
			strippedColumns = append(strippedColumns, trimmed)
			continue
		}
		keepIdx = append(keepIdx, i)
		cleanHeaders = append(cleanHeaders, trimmed)
	}

	cleanRows = make([][]string, 0, len(rows))
	for _, row := range rows {
		cleanRow := make([]string, len(keepIdx))
		for outIdx, srcIdx := range keepIdx {
			if srcIdx < len(row) {
				cleanRow[outIdx] = row[srcIdx]
			}
		}
		cleanRows = append(cleanRows, cleanRow)
	}
	return cleanHeaders, cleanRows, strippedColumns
}

// ValidateUploadSizeAndRows checks that the uploaded file size and data row count
// are within the configured ceilings. Zero or negative limits fall back to defaults.
func ValidateUploadSizeAndRows(sizeBytes int64, dataRowCount int, maxBytes int64, maxRows int) error {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxUploadBytes
	}
	if maxRows <= 0 {
		maxRows = DefaultMaxRows
	}
	if sizeBytes > maxBytes {
		return fmt.Errorf("%w (maksimal %d byte)", ErrFileTooLarge, maxBytes)
	}
	if dataRowCount > maxRows {
		return fmt.Errorf("%w (maksimal %d baris)", ErrTooManyRows, maxRows)
	}
	return nil
}
