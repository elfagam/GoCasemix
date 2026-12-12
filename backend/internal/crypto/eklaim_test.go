package crypto

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

const testEKlaimHexKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestEKlaim_EncryptDecryptRoundTrip(t *testing.T) {
	plaintext := []byte(`{"metadata":{"method":"get_claim_data"},"data":{"nomor_sep":"1801R0010127V000123","tarif_inacbg":7850000}}`)

	enc, err := EncryptEKlaim(plaintext, testEKlaimHexKey)
	if err != nil {
		t.Fatalf("EncryptEKlaim failed: %v", err)
	}

	// Standard E-Klaim framing with BEGIN/END headers
	framed := "----BEGIN ENCRYPTED DATA----\n" + enc + "\n----END ENCRYPTED DATA----"

	dec, err := DecryptEKlaim(framed, testEKlaimHexKey)
	if err != nil {
		t.Fatalf("DecryptEKlaim failed: %v", err)
	}
	if !bytes.Equal(dec, plaintext) {
		t.Fatalf("round-trip mismatch:\ngot:  %s\nwant: %s", dec, plaintext)
	}
}

func TestEKlaim_TamperDetectionAndKeyValidation(t *testing.T) {
	plaintext := []byte(`{"nomor_sep":"1801R0010127V000999"}`)
	enc, err := EncryptEKlaim(plaintext, testEKlaimHexKey)
	if err != nil {
		t.Fatalf("EncryptEKlaim failed: %v", err)
	}

	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}

	// 1. Tamper signature byte (offset 0)
	tamperedSig := append([]byte(nil), raw...)
	tamperedSig[0] ^= 0xFF
	if _, err := DecryptEKlaim(base64.StdEncoding.EncodeToString(tamperedSig), testEKlaimHexKey); !errors.Is(err, ErrCryptoAuth) {
		t.Fatalf("expected ErrCryptoAuth on signature tamper, got %v", err)
	}

	// 2. Tamper ciphertext byte (last byte)
	tamperedCipher := append([]byte(nil), raw...)
	tamperedCipher[len(tamperedCipher)-1] ^= 0x01
	if _, err := DecryptEKlaim(base64.StdEncoding.EncodeToString(tamperedCipher), testEKlaimHexKey); !errors.Is(err, ErrCryptoAuth) {
		t.Fatalf("expected ErrCryptoAuth on ciphertext tamper, got %v", err)
	}

	// 3. Wrong key
	wrongKey := strings.Repeat("a", 64)
	if _, err := DecryptEKlaim(enc, wrongKey); !errors.Is(err, ErrCryptoAuth) {
		t.Fatalf("expected ErrCryptoAuth on wrong key, got %v", err)
	}

	// 4. Short key
	if _, err := EncryptEKlaim(plaintext, "deadbeef"); !errors.Is(err, ErrCryptoAuth) {
		t.Fatalf("expected ErrCryptoAuth on short key, got %v", err)
	}
}
