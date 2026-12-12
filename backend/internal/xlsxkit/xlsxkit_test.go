package xlsxkit

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestSanitizeCell_OWASPFormulaInjection(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"equals", "=CMD|' /C calc'!A0", "'=CMD|' /C calc'!A0"},
		{"plus", "+1+1", "'+1+1"},
		{"minus", "-2+3+cmd|' /C calc'!A0", "'-2+3+cmd|' /C calc'!A0"},
		{"at_sign", "@SUM(1+1)*cmd|' /C calc'!A0", "'@SUM(1+1)*cmd|' /C calc'!A0"},
		{"tab_prefix", "\t=1+1", "'\t=1+1"},
		{"cr_prefix", "\r=1+1", "'\r=1+1"},
		{"leading_spaces_before_formula", "   =HYPERLINK(\"http://evil\")", "'   =HYPERLINK(\"http://evil\")"},
		{"safe_text", "Resume medis belum ditandatangani", "Resume medis belum ditandatangani"},
		{"safe_sep", "1801R0010127V000001", "1801R0010127V000001"},
		{"empty", "", ""},
		{"spaces_only", "   ", "   "},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SanitizeCell(tc.in); got != tc.want {
				t.Fatalf("SanitizeCell(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestIsPIIColumn(t *testing.T) {
	mustDetect := []string{
		"No. RM", "No RM", "RM", "NoRM", "Nomor Rekam Medis", "No. RM Pasien",
		"Nama", "Nama Pasien", "Nama Lengkap", "Patient Name",
		"NIK", "No. NIK", "No KTP", "NIK KTP",
		"No. Kartu BPJS", "Noka", "No Peserta",
		"Tgl Lahir", "Tanggal Lahir", "DOB", "Date of Birth", "TTL",
		"Alamat", "Alamat Pasien", "No. HP", "No Telepon", "Email",
	}
	for _, h := range mustDetect {
		if !IsPIIColumn(h) {
			t.Errorf("expected IsPIIColumn(%q) = true, got false", h)
		}
	}

	mustAllow := []string{
		"No. SEP", "no_sep", "Nomor SEP", "SEP",
		"SMF", "SMF Code", "Nama SMF",
		"Unit Asal", "Nama Unit",
		"PIC", "Nama PIC", "PIC Name",
		"Kode DPJP", "Nama DPJP",
		"Kode Koder", "Nama Koder",
		"Jenis Pending", "Sumber Penyebab", "Titik Pencegahan",
		"Tanggal Umpan Balik", "Pelajaran untuk Tim", "Jumlah Temuan",
	}
	for _, h := range mustAllow {
		if IsPIIColumn(h) {
			t.Errorf("expected IsPIIColumn(%q) = false (operational column), got true", h)
		}
	}
}

func TestDetectAndStripPIIColumns(t *testing.T) {
	headers := []string{"No. RM", "Nama Pasien", "No. SEP", "NIK", "Jenis Pending", "Titik Pencegahan"}
	rows := [][]string{
		{"00-12-34-56", "Budi Santoso", "1801R0010127V000001", "320101199001010001", "DIAGNOSIS", "QUERY_DPJP"},
	}

	cleanHeaders, cleanRows, stripped := DetectAndStripPIIColumns(headers, rows)

	wantHeaders := []string{"No. SEP", "Jenis Pending", "Titik Pencegahan"}
	if len(cleanHeaders) != len(wantHeaders) {
		t.Fatalf("cleanHeaders = %v, want %v", cleanHeaders, wantHeaders)
	}
	for i := range wantHeaders {
		if cleanHeaders[i] != wantHeaders[i] {
			t.Errorf("cleanHeaders[%d] = %q, want %q", i, cleanHeaders[i], wantHeaders[i])
		}
	}

	wantStripped := []string{"No. RM", "Nama Pasien", "NIK"}
	if len(stripped) != len(wantStripped) {
		t.Fatalf("stripped = %v, want %v", stripped, wantStripped)
	}
	for i := range wantStripped {
		if stripped[i] != wantStripped[i] {
			t.Errorf("stripped[%d] = %q, want %q", i, stripped[i], wantStripped[i])
		}
	}

	if len(cleanRows) != 1 || len(cleanRows[0]) != 3 {
		t.Fatalf("unexpected cleanRows shape: %v", cleanRows)
	}
	if cleanRows[0][0] != "1801R0010127V000001" || cleanRows[0][1] != "DIAGNOSIS" || cleanRows[0][2] != "QUERY_DPJP" {
		t.Fatalf("unexpected cleanRows[0]: %v", cleanRows[0])
	}
}

func TestBuildWorkbookAndParseReader_ZeroPIIAndFormulaNeutralization(t *testing.T) {
	// Build an .xlsx file that intentionally includes PII columns AND formula injection payloads
	rawBytes, err := BuildWorkbook(SheetSpec{
		Name:         "Tracker Pending",
		FreezeHeader: true,
		Columns: []ColumnSpec{
			{Header: "No. RM", Width: 16},
			{Header: "Nama Pasien", Width: 24},
			{Header: "No. SEP", Width: 24},
			{Header: "Sumber Penyebab", Width: 16, Dropdown: []string{"INTERNAL", "EKSTERNAL"}},
			{Header: "Pelajaran untuk Tim", Width: 36},
		},
		Rows: [][]any{
			{"00-99-88-77", "Siti Rahayu", "1801R0010127V000001", "INTERNAL", "=CMD|' /C calc'!A0"},
			{"", "", "", "", ""}, // blank row should be skipped
			{"00-11-22-33", "Ahmad Fauzi", "1801R0010127V000002", "EKSTERNAL", "+SUM(A1:A2)"},
		},
	})
	if err != nil {
		t.Fatalf("BuildWorkbook failed: %v", err)
	}

	// Verify exported workbook actually neutralized formula cells inside the .xlsx XML
	f, err := excelize.OpenReader(bytes.NewReader(rawBytes))
	if err != nil {
		t.Fatalf("excelize.OpenReader failed: %v", err)
	}
	cellE2, err := f.GetCellValue("Tracker Pending", "E2")
	if err != nil {
		t.Fatalf("GetCellValue E2 failed: %v", err)
	}
	if !strings.HasPrefix(cellE2, "'=") {
		t.Fatalf("expected formula-neutralized cell E2 starting with '= , got %q", cellE2)
	}
	dvs, err := f.GetDataValidations("Tracker Pending")
	if err != nil || len(dvs) == 0 {
		t.Fatalf("expected dropdown data validation on Tracker Pending, err=%v count=%d", err, len(dvs))
	}
	_ = f.Close()

	// Parse back with ParseReader and verify Zero-PII stripping
	table, err := ParseReader(bytes.NewReader(rawBytes), int64(len(rawBytes)), ParseOptions{})
	if err != nil {
		t.Fatalf("ParseReader failed: %v", err)
	}
	if table.SheetName != "Tracker Pending" {
		t.Fatalf("SheetName = %q, want %q", table.SheetName, "Tracker Pending")
	}
	if len(table.StrippedPIIColumns) != 2 || table.StrippedPIIColumns[0] != "No. RM" || table.StrippedPIIColumns[1] != "Nama Pasien" {
		t.Fatalf("StrippedPIIColumns = %v, want [No. RM Nama Pasien]", table.StrippedPIIColumns)
	}
	if len(table.Rows) != 2 {
		t.Fatalf("expected 2 non-empty data rows (blank row skipped), got %d", len(table.Rows))
	}
	if table.Rows[0].ExcelRow != 2 || table.Rows[1].ExcelRow != 4 {
		t.Fatalf("expected ExcelRow 2 and 4, got %d and %d", table.Rows[0].ExcelRow, table.Rows[1].ExcelRow)
	}
	if table.Rows[0].Values["no sep"] != "1801R0010127V000001" {
		t.Fatalf("row 0 no sep = %q", table.Rows[0].Values["no sep"])
	}
	// Ensure zero PII leaked anywhere into row values
	for _, r := range table.Rows {
		for k, v := range r.Values {
			if strings.Contains(v, "Siti") || strings.Contains(v, "Ahmad") || strings.Contains(v, "00-99-88-77") || strings.Contains(v, "00-11-22-33") {
				t.Fatalf("PII value leaked into key %q: %q", k, v)
			}
		}
	}
}

func TestParseReader_LimitsAndErrors(t *testing.T) {
	t.Run("rejects_file_too_large", func(t *testing.T) {
		_, err := ParseReader(bytes.NewReader([]byte("dummy")), DefaultMaxUploadBytes+1, ParseOptions{})
		if !errors.Is(err, ErrFileTooLarge) {
			t.Fatalf("expected ErrFileTooLarge, got %v", err)
		}
	})

	t.Run("rejects_stream_exceeding_max_bytes_even_when_size_zero", func(t *testing.T) {
		big := make([]byte, 128)
		_, err := ParseReader(bytes.NewReader(big), 0, ParseOptions{MaxBytes: 64})
		if !errors.Is(err, ErrFileTooLarge) {
			t.Fatalf("expected ErrFileTooLarge, got %v", err)
		}
	})

	t.Run("rejects_invalid_xlsx", func(t *testing.T) {
		_, err := ParseReader(strings.NewReader("not-an-xlsx-zip-archive"), 23, ParseOptions{})
		if !errors.Is(err, ErrInvalidXLSX) {
			t.Fatalf("expected ErrInvalidXLSX, got %v", err)
		}
	})

	t.Run("rejects_too_many_rows", func(t *testing.T) {
		rows := make([][]any, 5)
		for i := range rows {
			rows[i] = []any{"1801R0010127V000001"}
		}
		raw, err := BuildWorkbook(SheetSpec{
			Name:    "Data",
			Columns: []ColumnSpec{{Header: "No. SEP"}},
			Rows:    rows,
		})
		if err != nil {
			t.Fatalf("BuildWorkbook failed: %v", err)
		}
		_, err = ParseReader(bytes.NewReader(raw), int64(len(raw)), ParseOptions{MaxRows: 3})
		if !errors.Is(err, ErrTooManyRows) {
			t.Fatalf("expected ErrTooManyRows, got %v", err)
		}
	})

	t.Run("rejects_missing_sheet", func(t *testing.T) {
		raw, err := BuildWorkbook(SheetSpec{
			Name:    "ActualSheet",
			Columns: []ColumnSpec{{Header: "No. SEP"}},
		})
		if err != nil {
			t.Fatalf("BuildWorkbook failed: %v", err)
		}
		_, err = ParseReader(bytes.NewReader(raw), int64(len(raw)), ParseOptions{SheetName: "NonExistent"})
		if !errors.Is(err, ErrSheetNotFound) {
			t.Fatalf("expected ErrSheetNotFound, got %v", err)
		}
	})
}

func TestParseDateFlexible(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"2026-04-15", "2026-04-15"},
		{"15/04/2026", "2026-04-15"},
		{"15-04-2026", "2026-04-15"},
		{"2026/04/15", "2026-04-15"},
	}
	for _, tc := range cases {
		got, err := ParseDateFlexible(tc.in)
		if err != nil {
			t.Fatalf("ParseDateFlexible(%q) unexpected error: %v", tc.in, err)
		}
		if got.Format("2006-01-02") != tc.want {
			t.Fatalf("ParseDateFlexible(%q) = %s, want %s", tc.in, got.Format("2006-01-02"), tc.want)
		}
	}
	if _, err := ParseDateFlexible("bukan-tanggal"); err == nil {
		t.Fatal("expected error for invalid date string")
	}
}
