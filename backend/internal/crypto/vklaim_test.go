package crypto

import (
	"errors"
	"testing"
)

func TestVKlaim_RoundTripAndDecompression(t *testing.T) {
	consID := "12345"
	secretKey := "rsas-vklaim-secret-key-2027"
	timestamp := "1736899200"

	payload := `{"klaim":[{"noSEP":"1801R0010127V000123","status":"LAYAK","biaya":{"byPengajuan":"8450000","bySetujui":"7850000"},"peserta":{"nama":"PASIEN RAHASIA","noKartu":"0001234567890","noMR":"RM009988"}}]}`

	// 1. Primary format: EncodedURIComponent LZ-String + AES-256-CBC
	encURI, err := EncryptVKlaimPayload(payload, consID, secretKey, timestamp)
	if err != nil {
		t.Fatalf("EncryptVKlaimPayload failed: %v", err)
	}
	decURI, err := DecryptVKlaimResponse(encURI, consID, secretKey, timestamp)
	if err != nil {
		t.Fatalf("DecryptVKlaimResponse (URI) failed: %v", err)
	}
	if decURI != payload {
		t.Fatalf("URI round-trip mismatch:\ngot:  %s\nwant: %s", decURI, payload)
	}

	// 2. Fallback format: Base64 LZ-String + AES-256-CBC
	encB64, err := EncryptVKlaimBase64Payload(payload, consID, secretKey, timestamp)
	if err != nil {
		t.Fatalf("EncryptVKlaimBase64Payload failed: %v", err)
	}
	decB64, err := DecryptVKlaimResponse(encB64, consID, secretKey, timestamp)
	if err != nil {
		t.Fatalf("DecryptVKlaimResponse (Base64) failed: %v", err)
	}
	if decB64 != payload {
		t.Fatalf("Base64 round-trip mismatch:\ngot:  %s\nwant: %s", decB64, payload)
	}

	// 3. Wrong timestamp must fail decryption
	if _, err := DecryptVKlaimResponse(encURI, consID, secretKey, "1736899999"); err == nil {
		t.Fatal("expected error when decrypting with wrong timestamp")
	}

	// 4. Signature determinism
	sig1 := GenerateVKlaimSignature(consID, secretKey, timestamp)
	sig2 := GenerateVKlaimSignature(consID, secretKey, timestamp)
	if sig1 == "" || sig1 != sig2 {
		t.Fatalf("expected deterministic non-empty signature, got %q vs %q", sig1, sig2)
	}

	// 5. Invalid payload
	if _, err := DecryptVKlaimResponse("", consID, secretKey, timestamp); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("expected ErrInvalidPayload for empty input, got %v", err)
	}
}

func TestLZString_UnicodeAndIndonesianText(t *testing.T) {
	samples := []string{
		"RSUD Prof. dr. H. Aloei Saboe — Gorontalo 2027 (iDRG & INA-CBG)",
		`{"sep":"1801R0010127V000101","catatan":"Evaluasi ≥ 95% & biaya ≤ Rp 10.000.000"}`,
		"a",
		"",
	}
	for _, s := range samples {
		comp := CompressToEncodedURIComponent(s)
		out, err := DecompressFromEncodedURIComponent(comp)
		if err != nil {
			t.Fatalf("URI decompress %q failed: %v", s, err)
		}
		if out != s {
			t.Fatalf("URI mismatch: got %q want %q", out, s)
		}

		compB64 := CompressToBase64(s)
		outB64, err := DecompressFromBase64(compB64)
		if err != nil {
			t.Fatalf("Base64 decompress %q failed: %v", s, err)
		}
		if outB64 != s {
			t.Fatalf("Base64 mismatch: got %q want %q", outB64, s)
		}
	}
}
