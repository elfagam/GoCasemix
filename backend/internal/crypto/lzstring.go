package crypto

import (
	"errors"
	"strings"
	"unicode/utf16"
)

const (
	keyStrBase64      = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/="
	keyStrURISafe     = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+-$"
)

var (
	baseReverseBase64  = buildReverseMap(keyStrBase64)
	baseReverseURISafe = buildReverseMap(keyStrURISafe)

	ErrLZStringCorrupt = errors.New("corrupt or invalid lz-string payload")
)

func buildReverseMap(alphabet string) map[byte]int {
	m := make(map[byte]int, len(alphabet))
	for i := 0; i < len(alphabet); i++ {
		m[alphabet[i]] = i
	}
	return m
}

// CompressToEncodedURIComponent compresses a UTF-8 string using standard pieroxy/lz-string
// (compatible with BPJS Kesehatan V-Klaim compression format).
func CompressToEncodedURIComponent(input string) string {
	if input == "" {
		return ""
	}
	return lzCompress(input, 6, func(a int) byte {
		return keyStrURISafe[a]
	})
}

// DecompressFromEncodedURIComponent decompresses an lz-string EncodedURIComponent payload.
func DecompressFromEncodedURIComponent(input string) (string, error) {
	if input == "" {
		return "", nil
	}
	normalized := strings.ReplaceAll(input, " ", "+")
	return lzDecompress(len(normalized), 32, func(index int) (int, bool) {
		v, ok := baseReverseURISafe[normalized[index]]
		return v, ok
	})
}

// CompressToBase64 compresses a UTF-8 string using standard lz-string Base64 encoding.
func CompressToBase64(input string) string {
	if input == "" {
		return ""
	}
	res := lzCompress(input, 6, func(a int) byte {
		return keyStrBase64[a]
	})
	switch len(res) % 4 {
	case 1:
		return res + "==="
	case 2:
		return res + "=="
	case 3:
		return res + "="
	default:
		return res
	}
}

// DecompressFromBase64 decompresses an lz-string Base64 payload.
func DecompressFromBase64(input string) (string, error) {
	if input == "" {
		return "", nil
	}
	return lzDecompress(len(input), 32, func(index int) (int, bool) {
		v, ok := baseReverseBase64[input[index]]
		return v, ok
	})
}

func lzCompress(uncompressed string, bitsPerChar int, getCharFromInt func(int) byte) string {
	codes := utf16.Encode([]rune(uncompressed))
	contextDictionary := make(map[string]int)
	contextDictionaryToCreate := make(map[string]bool)
	var contextC string
	var contextWC string
	var contextW string
	contextEnlargeIn := 2
	contextDictSize := 3
	contextNumBits := 2
	var contextData strings.Builder
	contextDataVal := 0
	contextDataPosition := 0

	writeBits := func(value int, numBits int) {
		for i := 0; i < numBits; i++ {
			contextDataVal = (contextDataVal << 1) | (value & 1)
			if contextDataPosition == bitsPerChar-1 {
				contextDataPosition = 0
				contextData.WriteByte(getCharFromInt(contextDataVal))
				contextDataVal = 0
			} else {
				contextDataPosition++
			}
			value >>= 1
		}
	}

	writeZeroBits := func(numBits int) {
		for i := 0; i < numBits; i++ {
			contextDataVal = contextDataVal << 1
			if contextDataPosition == bitsPerChar-1 {
				contextDataPosition = 0
				contextData.WriteByte(getCharFromInt(contextDataVal))
				contextDataVal = 0
			} else {
				contextDataPosition++
			}
		}
	}

	writeCharCode := func(code int) {
		if code < 256 {
			writeZeroBits(contextNumBits)
			writeBits(code, 8)
		} else {
			value := 1
			for i := 0; i < contextNumBits; i++ {
				contextDataVal = (contextDataVal << 1) | value
				if contextDataPosition == bitsPerChar-1 {
					contextDataPosition = 0
					contextData.WriteByte(getCharFromInt(contextDataVal))
					contextDataVal = 0
				} else {
					contextDataPosition++
				}
				value = 0
			}
			writeBits(code, 16)
		}
	}

	emitWord := func(word string) {
		if contextDictionaryToCreate[word] {
			firstCode := int(utf16.Encode([]rune(word))[0])
			writeCharCode(firstCode)
			contextEnlargeIn--
			if contextEnlargeIn == 0 {
				contextEnlargeIn = 1 << contextNumBits
				contextNumBits++
			}
			delete(contextDictionaryToCreate, word)
		} else {
			writeBits(contextDictionary[word], contextNumBits)
		}
		contextEnlargeIn--
		if contextEnlargeIn == 0 {
			contextEnlargeIn = 1 << contextNumBits
			contextNumBits++
		}
	}

	for _, code := range codes {
		contextC = string(rune(code))
		if _, exists := contextDictionary[contextC]; !exists {
			contextDictionary[contextC] = contextDictSize
			contextDictSize++
			contextDictionaryToCreate[contextC] = true
		}

		contextWC = contextW + contextC
		if _, exists := contextDictionary[contextWC]; exists {
			contextW = contextWC
		} else {
			if contextW != "" {
				emitWord(contextW)
			}
			contextDictionary[contextWC] = contextDictSize
			contextDictSize++
			contextW = contextC
		}
	}

	if contextW != "" {
		emitWord(contextW)
	}

	// Mark end of stream (code = 2)
	writeBits(2, contextNumBits)

	// Flush last character
	for {
		contextDataVal = contextDataVal << 1
		if contextDataPosition == bitsPerChar-1 {
			contextData.WriteByte(getCharFromInt(contextDataVal))
			break
		}
		contextDataPosition++
	}

	return contextData.String()
}

func lzDecompress(length int, resetValue int, getNextValue func(int) (int, bool)) (string, error) {
	if length == 0 {
		return "", nil
	}

	dictionary := make([]string, 3)
	dictionary[0] = "0"
	dictionary[1] = "1"
	dictionary[2] = "2"

	firstVal, ok := getNextValue(0)
	if !ok {
		return "", ErrLZStringCorrupt
	}
	dataVal := firstVal
	dataPos := resetValue
	dataIdx := 1

	readBits := func(maxPower int) (int, error) {
		bits := 0
		power := 1
		for power != maxPower {
			resb := dataVal & dataPos
			dataPos >>= 1
			if dataPos == 0 {
				dataPos = resetValue
				if dataIdx >= length {
					return 0, ErrLZStringCorrupt
				}
				v, ok := getNextValue(dataIdx)
				if !ok {
					return 0, ErrLZStringCorrupt
				}
				dataVal = v
				dataIdx++
			}
			if resb > 0 {
				bits |= power
			}
			power <<= 1
		}
		return bits, nil
	}

	next, err := readBits(4)
	if err != nil {
		return "", err
	}

	var firstChar uint16
	switch next {
	case 0:
		b, err := readBits(256)
		if err != nil {
			return "", err
		}
		firstChar = uint16(b)
	case 1:
		b, err := readBits(65536)
		if err != nil {
			return "", err
		}
		firstChar = uint16(b)
	case 2:
		return "", nil
	default:
		return "", ErrLZStringCorrupt
	}

	w := string(utf16.Decode([]uint16{firstChar}))
	dictionary = append(dictionary, w)
	var result []uint16
	result = append(result, firstChar)

	enlargeIn := 4
	dictSize := 4
	numBits := 3

	for {
		if dataIdx > length {
			return "", ErrLZStringCorrupt
		}
		c, err := readBits(1 << numBits)
		if err != nil {
			return "", err
		}

		switch c {
		case 0:
			b, err := readBits(256)
			if err != nil {
				return "", err
			}
			dictionary = append(dictionary, string(utf16.Decode([]uint16{uint16(b)})))
			c = dictSize
			dictSize++
			enlargeIn--
		case 1:
			b, err := readBits(65536)
			if err != nil {
				return "", err
			}
			dictionary = append(dictionary, string(utf16.Decode([]uint16{uint16(b)})))
			c = dictSize
			dictSize++
			enlargeIn--
		case 2:
			return string(utf16.Decode(result)), nil
		}

		if enlargeIn == 0 {
			enlargeIn = 1 << numBits
			numBits++
		}

		var entry string
		if c < len(dictionary) {
			entry = dictionary[c]
		} else if c == dictSize {
			wCodes := utf16.Encode([]rune(w))
			entry = w + string(utf16.Decode([]uint16{wCodes[0]}))
		} else {
			return "", ErrLZStringCorrupt
		}

		entryCodes := utf16.Encode([]rune(entry))
		result = append(result, entryCodes...)

		dictionary = append(dictionary, w+string(utf16.Decode([]uint16{entryCodes[0]})))
		dictSize++
		enlargeIn--

		w = entry

		if enlargeIn == 0 {
			enlargeIn = 1 << numBits
			numBits++
		}
	}
}
