package config

import (
	"bufio"
	"os"
	"strings"
)

// LoadDotEnvIfPresent reads key=value pairs from the given .env file paths (if present)
// and sets them via os.Setenv ONLY when the key is not already defined in the OS environment.
// Earlier paths take precedence over later paths, and OS environment variables always win.
func LoadDotEnvIfPresent(paths ...string) {
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			key, val, ok := parseDotEnvLine(scanner.Text())
			if !ok {
				continue
			}
			if _, exists := os.LookupEnv(key); !exists {
				_ = os.Setenv(key, val)
			}
		}
		_ = f.Close()
	}
}

func parseDotEnvLine(raw string) (string, string, bool) {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	if strings.HasPrefix(line, "export ") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
	}

	eqIdx := strings.IndexByte(line, '=')
	if eqIdx <= 0 {
		return "", "", false
	}

	key := strings.TrimSpace(line[:eqIdx])
	if key == "" {
		return "", "", false
	}

	val := strings.TrimSpace(line[eqIdx+1:])
	if val == "" {
		return key, "", true
	}

	switch val[0] {
	case '"':
		return key, parseQuotedValue(val, '"'), true
	case '\'':
		return key, parseQuotedValue(val, '\''), true
	default:
		return key, stripUnquotedInlineComment(val), true
	}
}

func parseQuotedValue(val string, quote byte) string {
	var b strings.Builder
	escaped := false
	for i := 1; i < len(val); i++ {
		ch := val[i]
		if quote == '"' && escaped {
			switch ch {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '"', '\\':
				b.WriteByte(ch)
			default:
				b.WriteByte('\\')
				b.WriteByte(ch)
			}
			escaped = false
			continue
		}
		if quote == '"' && ch == '\\' {
			escaped = true
			continue
		}
		if ch == quote {
			// Closing quote reached; ignore any trailing whitespace or inline # comment.
			return b.String()
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func stripUnquotedInlineComment(val string) string {
	for i := 0; i < len(val); i++ {
		if val[i] == '#' && i > 0 && (val[i-1] == ' ' || val[i-1] == '\t') {
			return strings.TrimSpace(val[:i])
		}
	}
	return strings.TrimSpace(val)
}
