package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const (
	eklaimSignatureLen = 10
	eklaimIVLen        = aes.BlockSize // 16 bytes
	eklaimKeyBytes     = 32            // AES-256 = 64 hex chars
)

var (
	// ErrCryptoAuth signals an authentication/key failure that MUST fail-fast without retry.
	ErrCryptoAuth     = errors.New("cryptographic authentication or key verification failed")
	ErrInvalidPadding = errors.New("invalid PKCS7 padding")
	ErrInvalidPayload = errors.New("invalid encrypted payload")
)

func decodeEKlaimKey(hexKey string) ([]byte, error) {
	cleaned := strings.TrimSpace(hexKey)
	if len(cleaned) != eklaimKeyBytes*2 {
		return nil, fmt.Errorf("%w: key must be 64 hex characters (32 bytes)", ErrCryptoAuth)
	}
	key, err := hex.DecodeString(cleaned)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid hex key: %v", ErrCryptoAuth, err)
	}
	return key, nil
}

// EncryptEKlaim encrypts plaintext using the official Kemenkes E-Klaim protocol:
//   IV = random(16 bytes)
//   ciphertext = AES-256-CBC(PKCS7(plaintext), key, IV)
//   signature = HMAC-SHA256(ciphertext, key)[:10]
//   output = Base64(signature || IV || ciphertext)
func EncryptEKlaim(plaintext []byte, hexKey string) (string, error) {
	key, err := decodeEKlaimKey(hexKey)
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create aes cipher: %w", err)
	}

	iv := make([]byte, eklaimIVLen)
	if _, err := rand.Read(iv); err != nil {
		return "", fmt.Errorf("generate iv: %w", err)
	}

	padded := pkcs7Pad(plaintext, aes.BlockSize)
	ciphertext := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, padded)

	mac := hmac.New(sha256.New, key)
	mac.Write(ciphertext)
	sig := mac.Sum(nil)[:eklaimSignatureLen]

	combined := make([]byte, 0, eklaimSignatureLen+eklaimIVLen+len(ciphertext))
	combined = append(combined, sig...)
	combined = append(combined, iv...)
	combined = append(combined, ciphertext...)

	return base64.StdEncoding.EncodeToString(combined), nil
}

// DecryptEKlaim decrypts a Kemenkes E-Klaim encrypted payload, stripping optional
// ----BEGIN ENCRYPTED DATA---- / ----END ENCRYPTED DATA---- framing and verifying HMAC-SHA256.
func DecryptEKlaim(encoded string, hexKey string) ([]byte, error) {
	key, err := decodeEKlaimKey(hexKey)
	if err != nil {
		return nil, err
	}

	cleaned := stripEKlaimFraming(encoded)
	raw, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		return nil, fmt.Errorf("%w: base64 decode: %v", ErrInvalidPayload, err)
	}

	minLen := eklaimSignatureLen + eklaimIVLen + aes.BlockSize
	if len(raw) < minLen {
		return nil, fmt.Errorf("%w: payload too short", ErrInvalidPayload)
	}

	sig := raw[:eklaimSignatureLen]
	iv := raw[eklaimSignatureLen : eklaimSignatureLen+eklaimIVLen]
	ciphertext := raw[eklaimSignatureLen+eklaimIVLen:]

	if len(ciphertext)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("%w: ciphertext not aligned to block size", ErrInvalidPayload)
	}

	mac := hmac.New(sha256.New, key)
	mac.Write(ciphertext)
	expectedSig := mac.Sum(nil)[:eklaimSignatureLen]
	if !hmac.Equal(sig, expectedSig) {
		return nil, fmt.Errorf("%w: HMAC-SHA256 signature mismatch", ErrCryptoAuth)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create aes cipher: %w", err)
	}

	padded := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(padded, ciphertext)

	plaintext, err := pkcs7Unpad(padded, aes.BlockSize)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCryptoAuth, err)
	}
	return plaintext, nil
}

func stripEKlaimFraming(s string) string {
	lines := strings.Split(s, "\n")
	var b strings.Builder
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "----") {
			continue
		}
		b.WriteString(trimmed)
	}
	return b.String()
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	padLen := blockSize - (len(data) % blockSize)
	padding := bytes.Repeat([]byte{byte(padLen)}, padLen)
	out := make([]byte, 0, len(data)+padLen)
	out = append(out, data...)
	out = append(out, padding...)
	return out
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, ErrInvalidPadding
	}
	padLen := int(data[len(data)-1])
	if padLen == 0 || padLen > blockSize || padLen > len(data) {
		return nil, ErrInvalidPadding
	}
	for i := len(data) - padLen; i < len(data); i++ {
		if int(data[i]) != padLen {
			return nil, ErrInvalidPadding
		}
	}
	return data[:len(data)-padLen], nil
}
