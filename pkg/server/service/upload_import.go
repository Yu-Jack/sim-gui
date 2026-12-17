package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

func (svc *Service) validateUploadSession(s *UploadSession) error {
	if s == nil || !ValidUploadDigest(s.ID) || s.Owner != svc.UserKey {
		return os.ErrNotExist
	}
	return utils.ValidateWorkspaceName(s.Workspace)
}

func (svc *Service) RemoveUploadOrphans(s *UploadSession) error {
	if err := svc.validateUploadSession(s); err != nil {
		return err
	}
	unlock, err := svc.LockWorkspace(context.Background(), s.Workspace)
	if err != nil {
		return err
	}
	defer unlock()
	ws, err := svc.Store.GetWorkspace(s.Workspace)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return svc.removeUploadOrphansLocked(s, ws)
}

func (svc *Service) removeUploadOrphansLocked(s *UploadSession, ws *model.Workspace) error {
	root := filepath.Join(svc.DataDir, "workspaces", s.Workspace)
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		p := filepath.Join(root, entry.Name())
		marker, err := os.ReadFile(filepath.Join(p, ".upload-session"))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if string(marker) != s.ID {
			continue
		}
		used := false
		if ws != nil {
			for _, v := range ws.Versions {
				if v.ID == entry.Name() {
					used = true
					break
				}
			}
		}
		if !used {
			if err := os.RemoveAll(p); err != nil {
				return err
			}
		}
	}
	return nil
}

func (svc *Service) ImportResumableUpload(s *UploadSession) (string, error) {
	if err := svc.validateUploadSession(s); err != nil {
		return "", err
	}
	ws, err := svc.Store.GetWorkspace(s.Workspace)
	if err != nil {
		return "", err
	}
	for _, v := range ws.Versions {
		if v.UploadSessionID == s.ID {
			return v.ID, nil
		}
	}
	dir := filepath.Join(svc.DataDir, "uploads", s.ID)
	work := filepath.Join(dir, "prepared")
	if err := os.RemoveAll(work); err != nil {
		return "", err
	}
	if err := os.Mkdir(work, 0700); err != nil {
		return "", err
	}
	defer func() {
		if err := os.RemoveAll(work); err != nil {
			log.Printf("remove upload preparation: %v", err)
		}
	}()
	files, err := svc.assembleUploadFiles(s, work, false)
	if err != nil {
		return "", err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	kubeconfig := isKubeconfigFile(files)
	displayName := files[0].Name
	for i := range files {
		if kubeconfig {
			files[i].Name = "config.kubeconfig"
		} else if len(files) == 1 {
			files[i].Name = "bundle.zip"
		} else {
			files[i].Name = fmt.Sprintf("part-%04d", i)
		}
	}
	prepared := filepath.Join(work, "version")
	if err := os.Mkdir(prepared, 0700); err != nil {
		return "", err
	}
	var version *model.Version
	if kubeconfig {
		version, err = processKubeconfigUpload(files, prepared, "")
	} else {
		version, err = processSupportBundleUpload(files, prepared, "")
	}
	if err != nil {
		return "", err
	}
	if len(files) == 1 {
		version.SupportBundleName = displayName
	}

	unlock, err := svc.LockWorkspace(context.Background(), s.Workspace)
	if err != nil {
		return "", err
	}
	defer unlock()
	ws, err = svc.Store.GetWorkspace(s.Workspace)
	if err != nil {
		return "", err
	}
	for _, v := range ws.Versions {
		if v.UploadSessionID == s.ID {
			return v.ID, nil
		}
	}
	root := filepath.Join(svc.DataDir, "workspaces", s.Workspace)
	if err := os.MkdirAll(root, 0755); err != nil {
		return "", err
	}
	if err := svc.removeUploadOrphansLocked(s, ws); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(prepared, ".upload-session"), []byte(s.ID), 0600); err != nil {
		return "", err
	}
	versionID := fmt.Sprintf("v%d", maxVersionNumber(ws)+1)
	for {
		target := filepath.Join(root, versionID)
		if _, err := os.Stat(target); os.IsNotExist(err) {
			if err := os.Rename(prepared, target); err != nil {
				return "", err
			}
			if err := SyncUploadDir(root); err != nil {
				return "", err
			}
			version.ID = versionID
			version.Name = versionID
			version.UploadSessionID = s.ID
			for _, p := range []*string{&version.Path, &version.BundlePath, &version.KubeconfigPath} {
				if *p != "" {
					*p = filepath.Join(target, strings.TrimPrefix(*p, prepared+string(filepath.Separator)))
				}
			}
			if err := svc.Store.MutateWorkspace(s.Workspace, func(latest *model.Workspace) error {
				latest.Versions = append(latest.Versions, *version)
				return nil
			}); err != nil {
				return "", err
			}
			return versionID, nil
		} else if err != nil {
			return "", err
		}
		var n int
		if _, err := fmt.Sscanf(versionID, "v%d", &n); err != nil {
			return "", err
		}
		versionID = fmt.Sprintf("v%d", n+1)
	}
}

func (svc *Service) assembleUploadFiles(s *UploadSession, work string, batch bool) ([]VersionUploadFile, error) {
	dir := filepath.Join(svc.DataDir, "uploads", s.ID)
	var files []VersionUploadFile
	for i, item := range s.Files {
		path := filepath.Join(work, fmt.Sprintf("source-%04d", i))
		if batch {
			groupDir := filepath.Join(work, fmt.Sprintf("%04d", item.Group))
			if err := os.MkdirAll(groupDir, 0700); err != nil {
				return nil, err
			}
			path = filepath.Join(groupDir, item.Name)
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		hash := sha256.New()
		var count int64
		for chunk := 0; ; chunk++ {
			_, ok := ExpectedUploadChunk(s, i, chunk)
			if !ok {
				break
			}
			digest, exists := s.Chunks[UploadChunkKey(i, chunk)]
			if !exists {
				out.Close()
				return nil, fmt.Errorf("missing chunk %d/%d", i, chunk)
			}
			in, err := os.Open(filepath.Join(dir, fmt.Sprintf("chunk-%d-%d-%s", i, chunk, digest)))
			if err != nil {
				out.Close()
				return nil, err
			}
			n, copyErr := io.Copy(io.MultiWriter(out, hash), in)
			closeErr := in.Close()
			count += n
			if copyErr != nil {
				out.Close()
				return nil, copyErr
			}
			if closeErr != nil {
				out.Close()
				return nil, closeErr
			}
		}
		if err := out.Close(); err != nil {
			return nil, err
		}
		if count != item.Size || hex.EncodeToString(hash.Sum(nil)) != item.SHA256 {
			return nil, fmt.Errorf("file %d size or checksum mismatch", i)
		}
		if batch {
			mtime, err := time.Parse(time.RFC3339Nano, item.Mtime)
			if err != nil {
				return nil, err
			}
			if err := os.Chtimes(path, mtime, mtime); err != nil {
				return nil, err
			}
		}
		files = append(files, VersionUploadFile{Name: item.Name, Path: path})
	}
	return files, nil
}

func (svc *Service) ImportResumableBatch(s *UploadSession) (*ImportBundlesResult, error) {
	if err := svc.validateUploadSession(s); err != nil {
		return nil, err
	}
	if s.Mode != "mcp" || s.Import == nil {
		return nil, fmt.Errorf("invalid batch import options")
	}
	if _, err := ValidateBatchUploadFiles(s.Files); err != nil {
		return nil, err
	}
	if _, err := svc.Store.GetWorkspace(s.Workspace); err != nil {
		return nil, err
	}
	work := filepath.Join(svc.DataDir, "uploads", s.ID, "prepared")
	if err := os.RemoveAll(work); err != nil {
		return nil, err
	}
	if err := os.Mkdir(work, 0700); err != nil {
		return nil, err
	}
	defer func() {
		if err := os.RemoveAll(work); err != nil {
			log.Printf("remove upload preparation: %v", err)
		}
	}()
	files, err := svc.assembleUploadFiles(s, work, true)
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(files))
	for i := range files {
		paths[i] = files[i].Path
	}
	result, err := svc.ImportBundles(context.Background(), ImportBundlesRequest{
		Paths: paths, Workspace: s.Workspace, AutoStart: &s.Import.AutoStart, WaitReady: s.Import.WaitReady, RequireExisting: true,
	})
	if err != nil {
		return nil, err
	}
	for i := range result.Versions {
		for j, path := range result.Versions[i].SourceFiles {
			result.Versions[i].SourceFiles[j] = filepath.Base(path)
		}
	}
	return result, nil
}
