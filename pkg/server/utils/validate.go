package utils

import (
	"fmt"
	"regexp"
	"strings"

	"k8s.io/client-go/tools/clientcmd"
)

var (
	safeIdentifierRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
	safeK8sNameRe    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,252}$`)
)

// ValidateWorkspaceName validates that a workspace name is safe for filesystem paths and Docker names.
func ValidateWorkspaceName(name string) error {
	if !safeIdentifierRe.MatchString(name) || strings.Contains(name, "..") {
		return fmt.Errorf("invalid workspace name %q: must match [a-zA-Z0-9][a-zA-Z0-9._-]{0,63} without '..'", name)
	}
	return nil
}

// ValidateK8sName validates a Kubernetes resource name, namespace, type, or container name,
// preventing kubectl flag injection (leading '-') and path traversal.
func ValidateK8sName(field, val string) error {
	if val == "" {
		return fmt.Errorf("%s is required", field)
	}
	if strings.HasPrefix(val, "-") || strings.Contains(val, "..") || !safeK8sNameRe.MatchString(val) {
		return fmt.Errorf("invalid %s %q", field, val)
	}
	return nil
}

// ValidatePathSegment ensures a single path component cannot traverse directories.
func ValidatePathSegment(field, val string) error {
	if val == "" {
		return fmt.Errorf("%s is required", field)
	}
	if val == "." || val == ".." ||
		strings.Contains(val, "/") ||
		strings.Contains(val, "\\") ||
		strings.Contains(val, "..") ||
		strings.ContainsRune(val, 0) {
		return fmt.Errorf("invalid %s %q: path traversal characters are not allowed", field, val)
	}
	return nil
}

// ValidateRelativeLogPath validates a bundle-relative log path such as
// "logs/<ns>/<pod>/<container>.log" or "nodes/<node>/logs/kubelet.log".
func ValidateRelativeLogPath(relPath string) (string, error) {
	p := strings.TrimSpace(relPath)
	if p == "" {
		return "", fmt.Errorf("path is required")
	}
	if strings.HasPrefix(p, "/") || strings.Contains(p, "\\") || strings.ContainsRune(p, 0) {
		return "", fmt.Errorf("invalid log path %q", relPath)
	}
	parts := strings.Split(p, "/")
	if len(parts) < 2 || (parts[0] != "logs" && parts[0] != "nodes") {
		return "", fmt.Errorf("invalid log path %q: must be under logs/ or nodes/", relPath)
	}
	for _, seg := range parts {
		if err := ValidatePathSegment("path segment", seg); err != nil {
			return "", fmt.Errorf("invalid log path %q: %w", relPath, err)
		}
	}
	return strings.Join(parts, "/"), nil
}

// ValidateUploadedKubeconfig parses an uploaded kubeconfig and rejects entries that can trigger
// host command execution (exec/auth-provider plugins) or arbitrary local file reads.
func ValidateUploadedKubeconfig(data []byte) error {
	cfg, err := clientcmd.Load(data)
	if err != nil {
		return fmt.Errorf("invalid kubeconfig format: %w", err)
	}
	if len(cfg.Clusters) == 0 {
		return fmt.Errorf("kubeconfig contains no clusters")
	}

	for name, cluster := range cfg.Clusters {
		if cluster == nil {
			continue
		}
		if strings.TrimSpace(cluster.CertificateAuthority) != "" {
			return fmt.Errorf("cluster %q uses local file certificate-authority; inline certificate-authority-data is required", name)
		}
	}

	for name, auth := range cfg.AuthInfos {
		if auth == nil {
			continue
		}
		if auth.Exec != nil {
			return fmt.Errorf("user %q contains an exec credential plugin, which is disallowed for security reasons", name)
		}
		if auth.AuthProvider != nil {
			return fmt.Errorf("user %q contains an auth-provider plugin, which is disallowed for security reasons", name)
		}
		if strings.TrimSpace(auth.ClientCertificate) != "" ||
			strings.TrimSpace(auth.ClientKey) != "" ||
			strings.TrimSpace(auth.TokenFile) != "" {
			return fmt.Errorf("user %q references local credential files; inline certificate/key data or token is required", name)
		}
	}

	return nil
}
