package service

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sync"

	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

const codeServerInstance = "sim-cli-code-server"

var codeServerMu sync.Mutex

func (s *Service) CodeServerPath(workspaceName, versionID string) string {
	return path.Join("/home/coder/project", s.UserKey, workspaceName, versionID)
}

func (s *Service) StartKubernetesCodeServer(ctx context.Context) (string, error) {
	codeServerMu.Lock()
	defer codeServerMu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if s.Kubernetes == nil {
		return "", fmt.Errorf("Kubernetes runtime is not initialized")
	}
	return s.Kubernetes.StartCodeServer(ctx, s.CodeServerSecret)
}

func (s *Service) CodeServerRunning(ctx context.Context) (bool, error) {
	if s.Kubernetes != nil {
		return s.Kubernetes.CodeServerRunning(ctx)
	}
	if s.Docker == nil {
		return false, fmt.Errorf("code-server runtime is not initialized")
	}
	containers, err := s.Docker.FindRunningContainer(codeServerInstance)
	return len(containers) > 0, err
}

func (s *Service) ExecCodeServerContext(ctx context.Context, command, env []string) (string, string, error) {
	if s.Kubernetes != nil {
		return s.Kubernetes.ExecCodeServer(ctx, command, env)
	}
	if s.Docker == nil {
		return "", "", fmt.Errorf("code-server runtime is not initialized")
	}
	return s.Docker.ExecContainerContext(ctx, codeServerInstance, command, env)
}

func (s *Service) RemoveCodeServerDirectory(ctx context.Context, workspaceName, versionID string) error {
	if err := utils.ValidatePathSegment("workspace", workspaceName); err != nil {
		return err
	}
	if err := utils.ValidatePathSegment("version", versionID); err != nil {
		return err
	}
	if err := utils.ValidatePathSegment("user", s.UserKey); err != nil {
		return err
	}
	if s.Kubernetes != nil || s.EditorProjectDir != "" {
		projectDir := s.EditorProjectDir
		if s.Kubernetes != nil {
			projectDir = s.Kubernetes.CodeServerProjectDir()
		}
		info, err := os.Lstat(projectDir)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("code-server project path is not a directory")
		}
		parent := filepath.Join(projectDir, s.UserKey, workspaceName)
		resolved, err := filepath.EvalSymlinks(parent)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("resolve editor workspace: %w", err)
		}
		root, err := filepath.EvalSymlinks(projectDir)
		if err != nil {
			return err
		}
		if resolved != filepath.Join(root, s.UserKey, workspaceName) {
			return fmt.Errorf("editor workspace contains a symbolic link")
		}
		return os.RemoveAll(filepath.Join(parent, versionID))
	}
	if s.Docker == nil {
		return fmt.Errorf("code-server runtime is not initialized")
	}
	_, _, err := s.Docker.ExecContainerContext(ctx, codeServerInstance, []string{"rm", "-rf", "--", s.CodeServerPath(workspaceName, versionID)}, nil)
	return err
}
