package coding

import (
	"strings"
	"testing"
)

func TestReadMasterPreservesCodeIdentity(t *testing.T) {
	tsv := "CODE\tCODE2\tSTR\tSAB\tvalidcode\taccpdx\tasterisk\tim\n" +
		"D63.8\tD638\tAnaemia\tICD10_2010_IM\t1\tN\t1\t0\n" +
		"00.01\t0001\tUltrasound\tICD9CM_2010_IM\t1\tY\t0\t0\n" +
		"90.09\t9009\tMicroscopy\tICD9CM_2010_IM\t1\tY\t0\t0\n" +
		"90.090\t90090\tMicroscopic ISH\tICD9CM_2010_IM\t1\tY\t0\t1\n" +
		"8000/0\t8000/0\tTumour\tICDO_MORFOLOGY\t1\tY\t0\t0\n"
	data, err := ReadMaster(strings.NewReader(tsv), IDRG)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 5 || data[1].Code != "00.01" || data[1].Alias != "0001" ||
		data[2].Code != "90.09" || data[3].Code != "90.090" || !data[3].IM {
		t.Fatalf("code identifiers changed: %+v", data)
	}
	d := data[0]
	if !d.Valid || d.Primary == nil || *d.Primary || !d.Asterisk {
		t.Fatalf("diagnosis attributes changed: %+v", d)
	}
	corrupted := strings.Replace(tsv, "90.090\t90090", "90.09\t9009", 1)
	if _, err := ReadMaster(strings.NewReader(corrupted), IDRG); err == nil {
		t.Fatal("expected an ambiguous code to be rejected")
	}
}

func TestAdviceRequiresVersionedEvidence(t *testing.T) {
	primary := false
	d := &Entry{Code: "D63.8", Kind: Diagnosis, Primary: &primary, Valid: true, Asterisk: true}
	f := Finding{Input: CodeInput{Code: d.Code, Kind: Diagnosis, Primary: true}, IDRG: d}
	versions := map[string]Version{IDRG: {Master: IDRG}}
	if got := advice(IDRG, f, versions); len(got) != 2 || !strings.Contains(got[0], "diagnosis utama") {
		t.Fatalf("unexpected advice: %v", got)
	}
	versions[INACBG] = Version{Master: INACBG}
	if got := advice(IDRG, f, versions); len(got) != 3 {
		t.Fatalf("expected target review after loading the target master: %v", got)
	}
}

func TestICSAdviceForDocumentedDaggerAsteriskExample(t *testing.T) {
	findings := []Finding{{
		Input: CodeInput{Code: "G021", Kind: Diagnosis, Primary: true},
		IDRG:  &Entry{Code: "G02.1", Kind: Diagnosis, Valid: true, Asterisk: true},
	}}
	addICSAdvice(INACBG, findings)
	if len(findings[0].Advice) != 0 {
		t.Fatal("iDRG advisory must not be applied as an INA-CBG rule")
	}
	addICSAdvice(IDRG, findings)
	if len(findings[0].Advice) != 1 || !strings.Contains(findings[0].Advice[0], "B45.1") ||
		!strings.Contains(findings[0].Advice[0], "26–27") {
		t.Fatalf("expected the contextual ICS reference: %+v", findings)
	}
	findings[0].Advice = nil
	findings[0].Input.Primary = false
	findings = append(findings, Finding{Input: CodeInput{Code: "B45.1", Kind: Diagnosis, Primary: true},
		IDRG: &Entry{Code: "B45.1", Kind: Diagnosis, Valid: true}})
	addICSAdvice(IDRG, findings)
	if len(findings[0].Advice) != 0 {
		t.Fatalf("documented pair already present: %+v", findings)
	}
}

func TestParseProcedureTokenAndMultiplicityAdvice(t *testing.T) {
	cases := []struct {
		raw      string
		wantBase string
		wantMult int
	}{
		{"86.22+2", "86.22", 2},
		{" 86.22+12 ", "86.22", 12},
		{"86.22", "86.22", 1},
		{"86.22+0", "86.22+0", 1},
		{"86.22+abc", "86.22+ABC", 1},
		{"86.22+", "86.22+", 1},
	}
	for _, tc := range cases {
		base, mult := ParseProcedureToken(tc.raw)
		if base != tc.wantBase || mult != tc.wantMult {
			t.Errorf("ParseProcedureToken(%q) = (%q, %d), want (%q, %d)", tc.raw, base, mult, tc.wantBase, tc.wantMult)
		}
	}

	// Normal +2 multiplicity in iDRG
	findings := []Finding{
		{Input: CodeInput{Code: "86.22+2", Kind: Procedure, Multiplicity: 2}},
		{Input: CodeInput{Code: "99.04+15", Kind: Procedure, Multiplicity: 15}},
	}
	addProcedureMultiplicityAdvice(IDRG, findings)
	if len(findings[0].Advice) != 1 || !strings.Contains(findings[0].Advice[0], "+2") {
		t.Fatalf("expected +2 setting note, got %v", findings[0].Advice)
	}
	if len(findings[1].Advice) != 1 || !strings.Contains(findings[1].Advice[0], "ambang klinis") {
		t.Fatalf("expected sanity threshold warning for +15, got %v", findings[1].Advice)
	}

	// Separate setting duplication (#) in iDRG: 86.22#86.22 passed as two procedure items
	dupFindings := []Finding{
		{Input: CodeInput{Code: "86.22", Kind: Procedure, Multiplicity: 1}},
		{Input: CodeInput{Code: "86.22", Kind: Procedure, Multiplicity: 1}},
	}
	addProcedureMultiplicityAdvice(IDRG, dupFindings)
	if len(dupFindings[0].Advice) != 1 || !strings.Contains(dupFindings[0].Advice[0], "setting terpisah") {
		t.Fatalf("expected separate-setting duplication advice, got %v", dupFindings[0].Advice)
	}
}
