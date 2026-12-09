package mcpbridge

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

const maxHeaderFileSize = 1 << 20

func readHeaderFile(path string) (http.Header, error) {
	if path == "" {
		return nil, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %q: %w", path, err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%q is not a regular file", path)
	}
	if info.Size() > maxHeaderFileSize {
		return nil, fmt.Errorf("%q exceeds the %d-byte limit", path, maxHeaderFileSize)
	}
	content, err := io.ReadAll(io.LimitReader(file, maxHeaderFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", path, err)
	}
	if len(content) > maxHeaderFileSize {
		return nil, fmt.Errorf("%q exceeds the %d-byte limit", path, maxHeaderFileSize)
	}

	headers := make(http.Header)
	for lineNumber, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("%q:%d: expected a header in Name: value format", path, lineNumber+1)
		}
		name = strings.TrimSpace(name)
		value = strings.TrimSpace(value)
		if !validHeaderName(name) {
			return nil, fmt.Errorf("%q:%d: invalid header name", path, lineNumber+1)
		}
		if !validHeaderValue(value) {
			return nil, fmt.Errorf("%q:%d: invalid header value", path, lineNumber+1)
		}
		headers.Set(name, value)
	}
	if len(headers) == 0 {
		return nil, fmt.Errorf("%q contains no headers", path)
	}
	return headers, nil
}

func validHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || strings.ContainsRune("!#$%&'*+-.^_`|~", rune(ch)) {
			continue
		}
		return false
	}
	return true
}

func validHeaderValue(value string) bool {
	for i := 0; i < len(value); i++ {
		if (value[i] < 0x20 && value[i] != '\t') || value[i] == 0x7f {
			return false
		}
	}
	return true
}
