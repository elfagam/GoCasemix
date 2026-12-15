package eklaim

import (
	"strings"
	"testing"
)

func TestAllIDRGUngroupablesReturnsAll17OfficialEntries(t *testing.T) {
	all := AllIDRGUngroupables()
	if len(all) != 17 {
		t.Fatalf("AllIDRGUngroupables() returned %d entries, want 17", len(all))
	}
	for i, item := range all {
		if item.Code == "" || item.Title == "" || item.Cause == "" || item.Recommendation == "" {
			t.Errorf("entry #%d has empty required field: %+v", i+1, item)
		}
	}
	// Verify defensive copy
	all[0].Title = "mutated"
	if AllIDRGUngroupables()[0].Title == "mutated" {
		t.Error("AllIDRGUngroupables() must return a defensive copy")
	}
}

func TestLookupIDRGUngroupable_All17CodesAndPatterns(t *testing.T) {
	cases := []struct {
		code          string
		wantTitleSub  string
		wantCompanion string
	}{
		{"3611199", "Female or Male", ""},
		{"3611299", "patient's age", ""},
		{"3600009", "Unrelated OR Procedure", ""},
		{"3600019", "Unrelated OR Procedure", ""},
		{"3600099", "Unrelated OR Procedure", ""},
		{"3635929", "Missing Rehab. Consultation", "89.01–89.09"},
		{"3612011", "lens insertion", "13.70"},
		{"3612031", "lens insertion", "13.72"},
		{"3614129", "w/o Drug Type", "U82.20–U85.0"},
		{"3614229", "w/o Episode Type", "U84.31–U84.35"},
		{"3615029", "Angiocardiography", "88.51–88.58"},
		{"3615129", "Catheterization", "37.21–37.23"},
		{"3615229", "Stent Insertion w/o Number", "00.45–00.48"},
		{"3615329", "Number of Stent w/o Insertion", "00.55"},
		{"3615429", "Angioplasty w/o Number", "00.40–00.43"},
		{"3615529", "00.56 or 00.57", "00.56"},
		{"3600109", "Radiotherapy Session w/o Radiotherapy Proc", "92.20–92.27"},
		{"3600159", "Radiotherapy Session w/o Radiotherapy Proc", "92.20–92.27"},
		{"3600209", "Radiotherapy w/o Z51.0", "Z51.0"},
		{"3600299", "Radiotherapy w/o Z51.0", "Z51.0"},
		{"3600309", "Chemotherapy Proc w/o Z51.1", "Z51.1"},
		{"3600389", "Chemotherapy Proc w/o Z51.1", "Z51.1"},
		{"3635129", "Rehabilitation without Procedures", ""},
	}

	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			if !InvalidIDRGCode(tc.code) {
				t.Fatalf("InvalidIDRGCode(%q) = false, want true", tc.code)
			}
			info, ok := LookupIDRGUngroupable(tc.code)
			if !ok {
				t.Fatalf("LookupIDRGUngroupable(%q) = false, want true", tc.code)
			}
			if info.Code != tc.code {
				t.Errorf("info.Code = %q, want %q", info.Code, tc.code)
			}
			if !strings.Contains(info.Title, tc.wantTitleSub) {
				t.Errorf("info.Title = %q, want substring %q", info.Title, tc.wantTitleSub)
			}
			if tc.wantCompanion != "" {
				found := false
				for _, c := range info.SuggestedCompanionCodes {
					if c == tc.wantCompanion {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("SuggestedCompanionCodes = %v, want %q", info.SuggestedCompanionCodes, tc.wantCompanion)
				}
			}
		})
	}
}

func TestLookupIDRGUngroupable_NegativeAndFallbackSafetyNet(t *testing.T) {
	// Unknown 7-digit 36xxxxx: InvalidIDRGCode still returns true as safety net, catalog lookup returns false.
	if !InvalidIDRGCode("3699999") {
		t.Fatal("InvalidIDRGCode(3699999) should be true")
	}
	if _, ok := LookupIDRGUngroupable("3699999"); ok {
		t.Fatal("LookupIDRGUngroupable(3699999) should be false")
	}

	// Valid iDRG codes or shorter legacy codes
	for _, valid := range []string{"04102", "01022", "36001", "1234567", ""} {
		if InvalidIDRGCode(valid) {
			t.Errorf("InvalidIDRGCode(%q) = true, want false", valid)
		}
		if _, ok := LookupIDRGUngroupable(valid); ok {
			t.Errorf("LookupIDRGUngroupable(%q) = true, want false", valid)
		}
	}
}
