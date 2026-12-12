package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
)

// GenerateVKlaimSignature produces the BPJS V-Klaim X-signature header:
// Base64(HMAC-SHA256(consID + "&" + timestamp, secretKey)).
func GenerateVKlaimSignature(consID, secretKey, timestamp string) string {
	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write([]byte(consID + "&" + timestamp))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// DeriveVKlaimKeyIV derives the AES-256 key and 16-byte IV per BPJS V-Klaim specification:
// key = SHA256(consID + secretKey + timestamp), iv = key[0:16].
func DeriveVKlaimKeyIV(consID, secretKey, timestamp string) ([]byte, []byte) {
	sum := sha256.Sum256([]byte(consID + secretKey + timestamp))
	key := make([]byte, 32)
	copy(key, sum[:])
	iv := make([]byte, aes.BlockSize)
	copy(iv, sum[:aes.BlockSize])
	return key, iv
}

// EncryptVKlaimPayload compresses plaintext with LZ-String (EncodedURIComponent)
// and encrypts it with AES-256-CBC using the BPJS V-Klaim derived key/IV.
func EncryptVKlaimPayload(plaintext, consID, secretKey, timestamp string) (string, error) {
	compressed := CompressToEncodedURIComponent(plaintext)
	return encryptVKlaimRaw([]byte(compressed), consID, secretKey, timestamp)
}

// EncryptVKlaimBase64Payload compresses plaintext with LZ-String (Base64)
// and encrypts it with AES-256-CBC for testing fallback decompression.
func EncryptVKlaimBase64Payload(plaintext, consID, secretKey, timestamp string) (string, error) {
	compressed := CompressToBase64(plaintext)
	return encryptVKlaimRaw([]byte(compressed), consID, secretKey, timestamp)
}

func encryptVKlaimRaw(compressed []byte, consID, secretKey, timestamp string) (string, error) {
	key, iv := DeriveVKlaimKeyIV(consID, secretKey, timestamp)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create aes cipher: %w", err)
	}
	padded := pkcs7Pad(compressed, aes.BlockSize)
	ciphertext := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, padded)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// DecryptVKlaimResponse decrypts an AES-256-CBC Base64 BPJS V-Klaim response
// and decompresses the LZ-String payload (EncodedURIComponent with Base64 fallback).
func DecryptVKlaimResponse(encryptedB64, consID, secretKey, timestamp string) (string, error) {
	cleaned := strings.TrimSpace(encryptedB64)
	if cleaned == "" {
		return "", fmt.Errorf("%w: empty vklaim response", ErrInvalidPayload)
	}

	ciphertext, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		return "", fmt.Errorf("%w: base64 decode: %v", ErrInvalidPayload, err)
	}
	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return "", fmt.Errorf("%w: invalid ciphertext length", ErrInvalidPayload)
	}

	key, iv := DeriveVKlaimKeyIV(consID, secretKey, timestamp)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create aes cipher: %w", err)
	}

	padded := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(padded, ciphertext)

	lzCompressedBytes, err := pkcs7Unpad(padded, aes.BlockSize)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrCryptoAuth, err)
	}
	lzStr := string(lzCompressedBytes)

	// Primary BPJS format: EncodedURIComponent; fallback: Base64 (if '=' padding present)
	if strings.HasSuffix(lzStr, "=") {
		if out, err := DecompressFromBase64(lzStr); err == nil && out != "" {
			return out, nil
		}
	}
	out, err := DecompressFromEncodedURIComponent(lzStr)
	if err != nil {
		if fallback, fbErr := DecompressFromBase64(lzStr); fbErr == nil {
			return fallback, nil
		}
		return "", fmt.Errorf("lz-string decompress failed: %w", err)
	}
	return out, nil
}
