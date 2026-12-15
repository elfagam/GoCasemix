package coding

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/rsas/gocasemix/backend/internal/db"
)

var ErrInactiveMaster = errors.New("master kode belum aktif")

type Version struct {
	ID      int64  `json:"-"`
	Master  string `json:"master"`
	Version string `json:"version"`
	Count   int    `json:"row_count"`
}

type Catalog struct{ Pool *db.Pool }

func (c Catalog) Import(ctx context.Context, master, version, file, checksum string, entries []Entry, activate bool) (Version, error) {
	out := Version{Master: master, Version: version, Count: len(entries)}
	err := pgx.BeginFunc(ctx, c.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('coding-master:' || $1))", master); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `
			INSERT INTO coding_master_versions (master,version,source_file,sha256,row_count)
			VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (master,sha256) DO NOTHING RETURNING id
		`, master, version, file, checksum, out.Count).Scan(&out.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `
				SELECT id, version, row_count FROM coding_master_versions WHERE master=$1 AND sha256=$2
			`, master, checksum).Scan(&out.ID, &out.Version, &out.Count)
		} else if err == nil {
			n, err := tx.CopyFrom(ctx, pgx.Identifier{"coding_master_entries"},
				[]string{"version_id", "system", "kind", "code", "alias", "label", "valid", "primary_allowed", "asterisk", "im"},
				pgx.CopyFromSlice(len(entries), func(i int) ([]any, error) {
					e := entries[i]
					return []any{out.ID, e.System, e.Kind, e.Code, e.Alias, e.Label, e.Valid, e.Primary, e.Asterisk, e.IM}, nil
				}))
			if err != nil {
				return err
			}
			if n != int64(out.Count) {
				return fmt.Errorf("jumlah baris tersimpan %d, seharusnya %d", n, out.Count)
			}
		}
		if err != nil || !activate {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE coding_master_versions SET active=false WHERE master=$1 AND active AND id<>$2", master, out.ID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE coding_master_versions SET active=true WHERE id=$1", out.ID)
		return err
	})
	return out, err
}

const fieldsSQL = "e.code, e.alias, e.label, e.system, e.kind, e.valid, e.primary_allowed, e.asterisk, e.im"

func scanEntry(row pgx.CollectableRow) (Entry, error) {
	var e Entry
	err := row.Scan(&e.Code, &e.Alias, &e.Label, &e.System, &e.Kind, &e.Valid, &e.Primary, &e.Asterisk, &e.IM)
	return e, err
}

func (c Catalog) Search(ctx context.Context, master, kind, query string) (Version, []Entry, error) {
	var v Version
	v.Master = master
	if c.Pool == nil {
		return v, nil, ErrInactiveMaster
	}
	err := c.Pool.QueryRow(ctx, "SELECT id,version,row_count FROM coding_master_versions WHERE active AND master=$1", master).
		Scan(&v.ID, &v.Version, &v.Count)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, nil, ErrInactiveMaster
	}
	if err != nil {
		return v, nil, err
	}
	rows, err := c.Pool.Query(ctx, "SELECT "+fieldsSQL+`
		FROM coding_master_entries e WHERE e.version_id=$1 AND ($2='' OR e.kind=$2)
		  AND (starts_with(e.code,$3) OR starts_with(e.alias,$3) OR strpos(lower(e.label),lower($3))>0)
		ORDER BY (e.code=$3 OR e.alias=$3) DESC, e.valid DESC, e.code
		LIMIT 25
	`, v.ID, kind, NormalizeCode(query))
	if err != nil {
		return v, nil, err
	}
	entries, err := pgx.CollectRows(rows, scanEntry)
	return v, entries, err
}

type CodeInput struct {
	Code         string `json:"code"`
	Kind         string `json:"kind"`
	Primary      bool   `json:"primary"`
	Multiplicity int    `json:"multiplicity,omitempty"`
	SettingCount int    `json:"setting_count,omitempty"`
}

// ParseProcedureToken splits an E-Klaim iDRG procedure token such as "86.22+2"
// into its normalized base code ("86.22") and positive multiplicity (2).
// If no valid +N suffix is present, it returns (normalized, 1).
func ParseProcedureToken(raw string) (baseCode string, multiplicity int) {
	normalized := NormalizeCode(raw)
	plus := strings.IndexByte(normalized, '+')
	if plus <= 0 || plus == len(normalized)-1 {
		return normalized, 1
	}
	suffix := normalized[plus+1:]
	n, err := strconv.Atoi(suffix)
	if err != nil || n < 1 {
		return normalized, 1
	}
	return normalized[:plus], n
}

type Finding struct {
	Input  CodeInput `json:"input"`
	IDRG   *Entry    `json:"idrg"`
	INACBG *Entry    `json:"ina_cbg"`
	Advice []string  `json:"advice"`
}

type CheckResult struct {
	Versions    map[string]Version `json:"versions"`
	Findings    []Finding          `json:"findings"`
	Suggestions []AssistSuggestion `json:"suggestions"`
}

func (c Catalog) Check(ctx context.Context, master string, inputs []CodeInput) (CheckResult, error) {
	return c.CheckWithContext(ctx, master, inputs, nil)
}

func (c Catalog) CheckWithContext(ctx context.Context, master string, inputs []CodeInput, checkCtx *CheckContext) (CheckResult, error) {
	result := CheckResult{
		Versions:    make(map[string]Version),
		Findings:    make([]Finding, 0, len(inputs)),
		Suggestions: make([]AssistSuggestion, 0),
	}
	if c.Pool == nil {
		return result, ErrInactiveMaster
	}
	rows, err := c.Pool.Query(ctx, "SELECT id,master,version,row_count FROM coding_master_versions WHERE active")
	if err != nil {
		return result, err
	}
	versions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Version, error) {
		var v Version
		err := row.Scan(&v.ID, &v.Master, &v.Version, &v.Count)
		return v, err
	})
	if err != nil {
		return result, err
	}
	var ids []int64
	for _, v := range versions {
		ids = append(ids, v.ID)
		result.Versions[v.Master] = v
	}
	if _, ok := result.Versions[master]; !ok {
		return result, ErrInactiveMaster
	}
	baseCodes := make([]string, len(inputs))
	aliases := make([]string, len(inputs))
	normalizedInputs := make([]CodeInput, len(inputs))
	for i, item := range inputs {
		base := item.Code
		if item.Kind == Procedure {
			parsedBase, parsedMult := ParseProcedureToken(item.Code)
			base = parsedBase
			if item.Multiplicity <= 0 {
				item.Multiplicity = parsedMult
			} else if parsedMult > 1 && item.Multiplicity == 1 {
				item.Multiplicity = parsedMult
			}
			if item.SettingCount <= 0 {
				item.SettingCount = 1
			}
		}
		normalizedInputs[i] = item
		baseCodes[i] = base
		aliases[i] = strings.ReplaceAll(base, ".", "")
	}
	rows, err = c.Pool.Query(ctx, "SELECT v.master,"+fieldsSQL+`
		FROM coding_master_entries e JOIN coding_master_versions v ON v.id=e.version_id
		WHERE e.version_id=ANY($1) AND e.alias=ANY($2)
	`, ids, aliases)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	matches := make(map[[3]string]Entry)
	for rows.Next() {
		var m string
		var e Entry
		if err := rows.Scan(&m, &e.Code, &e.Alias, &e.Label, &e.System, &e.Kind, &e.Valid, &e.Primary, &e.Asterisk, &e.IM); err != nil {
			return result, err
		}
		matches[[3]string{m, e.Kind, e.Alias}] = e
	}
	if err := rows.Err(); err != nil {
		return result, err
	}

	for i, input := range normalizedInputs {
		f := Finding{Input: input, Advice: make([]string, 0)}
		baseCode := baseCodes[i]
		lookup := func(m string) *Entry {
			entry, found := matches[[3]string{m, input.Kind, aliases[i]}]
			if !found || (baseCode != entry.Code && baseCode != entry.Alias) {
				return nil
			}
			return &entry
		}
		f.IDRG, f.INACBG = lookup(IDRG), lookup(INACBG)
		f.Advice = advice(master, f, result.Versions)
		result.Findings = append(result.Findings, f)
	}
	addICSAdvice(master, result.Findings)
	addProcedureMultiplicityAdvice(master, result.Findings)
	result.Suggestions = EvaluateAssistRules(master, result.Findings, checkCtx)
	return result, nil
}

func advice(master string, f Finding, versions map[string]Version) []string {
	advice := make([]string, 0)
	selected := f.IDRG
	label := "iDRG"
	if master == INACBG {
		selected, label = f.INACBG, "INA-CBG"
	}
	switch {
	case selected == nil:
		advice = append(advice, "Kode belum ditemukan di master "+label+" untuk jenis kode ini. Periksa format dan sumber kode.")
	case !selected.Valid:
		advice = append(advice, "Master "+label+" menandai kode ini tidak valid untuk pengodean. Cocokkan kode yang lebih spesifik dengan dokumentasi.")
	case master == IDRG && f.Input.Primary && selected.Primary != nil && !*selected.Primary:
		advice = append(advice, "Master iDRG tidak menerima kode ini sebagai diagnosis utama. Periksa diagnosis utama yang terdokumentasi.")
	}
	if f.IDRG != nil && f.IDRG.Valid && f.IDRG.Asterisk {
		advice = append(advice, "Kode bertanda asterisk di iDRG. Periksa diagnosis penyebab dan aturan pasangan yang berlaku.")
	}
	if _, loaded := versions[INACBG]; master == IDRG && loaded && f.IDRG != nil && f.IDRG.Valid &&
		f.Input.Kind != Morphology && (f.INACBG == nil || !f.INACBG.Valid) {
		advice = append(advice, "Kode iDRG ini perlu ditelaah untuk INA-CBG. Cocokkan kembali dengan dokumentasi sebelum memilih kode tujuan.")
	}
	return advice
}

// The source documents this exact cryptococcal meningitis example. Keep the
// suggestion contextual, since the check cannot establish a clinical diagnosis.
func addICSAdvice(master string, findings []Finding) {
	if master != IDRG {
		return
	}
	hasEtiology := false
	for _, f := range findings {
		if f.Input.Kind == Diagnosis && f.IDRG != nil && f.IDRG.Code == "B45.1" && f.IDRG.Valid {
			hasEtiology = true
			break
		}
	}
	for i := range findings {
		f := &findings[i]
		if f.Input.Kind != Diagnosis || f.IDRG == nil || f.IDRG.Code != "G02.1" {
			continue
		}
		if !hasEtiology || f.Input.Primary {
			f.Advice = append(f.Advice, "Pada contoh meningitis kriptokokus, telaah B45.1 sebagai etiologi dan G02.1 sebagai manifestasi berdasarkan diagnosis yang terdokumentasi. Rujukan ICS iDRG v1, hlm. 26–27.")
		}
	}
}

const maxReasonableProcedureMultiplicity = 10

// addProcedureMultiplicityAdvice distinguishes iDRG multiplicity (+N = same procedure
// performed N times in 1 setting) vs separate-setting duplication (# = distinct settings).
func addProcedureMultiplicityAdvice(master string, findings []Finding) {
	baseCounts := make(map[string]int)
	for _, f := range findings {
		if f.Input.Kind != Procedure {
			continue
		}
		base, _ := ParseProcedureToken(f.Input.Code)
		baseCounts[base]++
	}

	for i := range findings {
		f := &findings[i]
		if f.Input.Kind != Procedure {
			continue
		}
		base, parsedMult := ParseProcedureToken(f.Input.Code)
		mult := f.Input.Multiplicity
		if mult <= 0 {
			mult = parsedMult
		}
		if mult > maxReasonableProcedureMultiplicity {
			f.Advice = append(f.Advice, fmt.Sprintf("Multiplicity prosedur %s (+%d) melebihi ambang klinis wajar (>%d dalam 1 setting). Verifikasi ulang laporan tindakan.", base, mult, maxReasonableProcedureMultiplicity))
		} else if mult > 1 && master == IDRG {
			f.Advice = append(f.Advice, fmt.Sprintf("Multiplicity +%d pada %s menandakan tindakan dilakukan %d× dalam 1 setting yang sama di iDRG.", mult, base, mult))
		}

		if baseCounts[base] > 1 || f.Input.SettingCount > 1 {
			settings := baseCounts[base]
			if f.Input.SettingCount > settings {
				settings = f.Input.SettingCount
			}
			if master == IDRG {
				f.Advice = append(f.Advice, fmt.Sprintf("Prosedur %s tercatat duplikasi pada %d setting terpisah (#). Jika tindakan dilakukan pada 1 setting yang sama, gunakan multiplicity +%d di iDRG.", base, settings, settings))
			}
		}
	}
}
