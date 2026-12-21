package util

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var ErrInvalidPath = errors.New("invalid path")

// ResolvePathWithin converts relPath into an absolute path beneath root and
// rejects paths that escape root after platform-specific path cleaning.
func ResolvePathWithin(root, relPath string) (string, error) {
	if relPath == "" || strings.ContainsRune(relPath, 0) {
		return "", ErrInvalidPath
	}

	cleaned := filepath.Clean(filepath.FromSlash(relPath))
	if cleaned == "." || filepath.IsAbs(cleaned) || filepath.VolumeName(cleaned) != "" || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", errors.New("path escapes root")
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	candidate := filepath.Join(absRoot, cleaned)
	relToRoot, err := filepath.Rel(absRoot, candidate)
	if err != nil {
		return "", err
	}
	if relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) || filepath.IsAbs(relToRoot) {
		return "", errors.New("path escapes root")
	}
	return candidate, nil
}

// ValidateDownloadFilename requires filename to be a single path segment.
func ValidateDownloadFilename(filename string) error {
	if filename == "" || filename == "." || filename == ".." || strings.ContainsRune(filename, 0) || strings.ContainsAny(filename, `/\\`) {
		return fmt.Errorf("%w: %q", ErrInvalidPath, filename)
	}
	return nil
}

// OpenUniqueTempFile creates filename + ".temp" in dir without replacing an
// existing file. Collisions are resolved as "name (2).ext.temp".
func OpenUniqueTempFile(dir, filename string) (*os.File, string, error) {
	if err := ValidateDownloadFilename(filename); err != nil {
		return nil, "", err
	}

	ext := filepath.Ext(filename)
	stem := strings.TrimSuffix(filename, ext)
	for index := 1; index < 1000; index++ {
		candidateName := filename
		if index > 1 {
			candidateName = fmt.Sprintf("%s (%d)%s", stem, index, ext)
		}
		candidatePath := filepath.Join(dir, candidateName+".temp")
		file, err := os.OpenFile(candidatePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		return file, candidatePath, nil
	}
	return nil, "", errors.New("unable to allocate a unique temporary filename")
}
