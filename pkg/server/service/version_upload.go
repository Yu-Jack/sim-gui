package service

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

// VersionUploadFile identifies a staged file and its original name.
type VersionUploadFile struct {
	Name string
	Path string
}

// PrepareVersionUpload validates and prepares one uploaded version.
func PrepareVersionUpload(files []VersionUploadFile, versionPath, versionID string) (*model.Version, error) {
	if isKubeconfigFile(files) {
		return processKubeconfigUpload(files, versionPath, versionID)
	}
	return processSupportBundleUpload(files, versionPath, versionID)
}

func isKubeconfigFile(files []VersionUploadFile) bool {
	if len(files) != 1 {
		return false
	}
	ext := strings.ToLower(filepath.Ext(files[0].Name))
	return ext == ".kubeconfig" || ext == ".yaml" || ext == ".yml"
}

func processKubeconfigUpload(files []VersionUploadFile, versionPath, versionID string) (*model.Version, error) {
	fileHeader := files[0]
	file, err := os.Open(fileHeader.Path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, (10<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 10<<20 {
		return nil, fmt.Errorf("kubeconfig exceeds 10 MiB limit")
	}
	if err := utils.ValidateUploadedKubeconfig(data); err != nil {
		return nil, err
	}

	bundleName := filepath.Base(fileHeader.Name)
	bundlePath := filepath.Join(versionPath, bundleName)
	if err := os.WriteFile(bundlePath, data, 0o600); err != nil {
		return nil, err
	}

	return &model.Version{
		ID:                versionID,
		Name:              versionID,
		Type:              model.VersionTypeRuntime,
		CreatedAt:         time.Now(),
		KubeconfigPath:    bundlePath,
		Ready:             true,
		SupportBundleName: bundleName,
	}, nil
}

func processSupportBundleUpload(files []VersionUploadFile, versionPath, versionID string) (*model.Version, error) {
	var bundlePath string
	var bundleName string

	if len(files) == 1 {
		// Single file
		fileHeader := files[0]
		file, err := os.Open(fileHeader.Path)
		if err != nil {
			return nil, err
		}
		defer file.Close()

		bundleName = filepath.Base(fileHeader.Name)
		bundlePath = filepath.Join(versionPath, bundleName)
		destFile, err := os.Create(bundlePath)
		if err != nil {
			return nil, err
		}
		defer destFile.Close()

		if _, err := io.Copy(destFile, file); err != nil {
			return nil, err
		}
	} else {
		// Multiple files (split bundle)
		sort.Slice(files, func(i, j int) bool {
			return files[i].Name < files[j].Name
		})

		bundleName = "bundle.zip"
		bundlePath = filepath.Join(versionPath, bundleName)

		destFile, err := os.Create(bundlePath)
		if err != nil {
			return nil, err
		}
		defer destFile.Close()

		for _, fileHeader := range files {
			f, err := os.Open(fileHeader.Path)
			if err != nil {
				return nil, err
			}
			if _, err := io.Copy(destFile, f); err != nil {
				f.Close()
				return nil, err
			}
			f.Close()
		}
	}

	// Extract
	extractPath := filepath.Join(versionPath, "extracted")
	if err := os.MkdirAll(extractPath, 0755); err != nil {
		return nil, err
	}

	if err := utils.Unzip(bundlePath, extractPath); err != nil {
		_ = os.RemoveAll(extractPath)
		return nil, fmt.Errorf("failed to extract: %v", err)
	}

	return &model.Version{
		ID:                versionID,
		Name:              versionID,
		Type:              model.VersionTypeSupportBundle,
		CreatedAt:         time.Now(),
		Path:              extractPath,
		SupportBundleName: bundleName,
		BundlePath:        bundlePath,
	}, nil
}
