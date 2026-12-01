package common

import (
	"fmt"
	"strings"
)

// MockResponse represents a canned stdout/stderr/err response for MockExecutor.
type MockResponse struct {
	Stdout string
	Stderr string
	Err    error
}

// MockExecutor is a test helper implementing executor.Executor with canned command responses.
type MockExecutor struct {
	Responses map[string]MockResponse
}

func (m *MockExecutor) Exec(command []string, _ []string) (string, string, error) {
	key := strings.Join(command, " ")
	if resp, ok := m.Responses[key]; ok {
		return resp.Stdout, resp.Stderr, resp.Err
	}
	return "", "not mocked: " + key, fmt.Errorf("command not mocked: %s", key)
}
