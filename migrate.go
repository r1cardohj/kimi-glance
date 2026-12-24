package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

func migrateLegacyUserData(newDir string) error {
	oldDir := filepath.Join(filepath.Dir(newDir), "Kimi Pulse")
	return copyLegacyDataFiles(oldDir, newDir, []string{"settings.json", "history.json", "window-state.json"})
}

func copyLegacyDataFiles(oldDir, newDir string, names []string) error {
	if oldDir == "" || oldDir == newDir {
		return nil
	}
	for _, name := range names {
		src := filepath.Join(oldDir, name)
		dst := filepath.Join(newDir, name)
		data, err := os.ReadFile(src)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := os.Stat(dst); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := os.MkdirAll(newDir, 0o755); err != nil {
			return err
		}
		tmp := dst + ".migrate-tmp"
		if err := os.WriteFile(tmp, data, 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Remove(tmp)
			return err
		}
	}
	return nil
}
