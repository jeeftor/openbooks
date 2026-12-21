package util

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/mholt/archives"
)

var (
	ErrNotFullyCopied = errors.New("didn't copy entire file from the archive")
)

const maxArchiveExtractSize int64 = 1 << 30 // 1 GiB

func ExtractArchive(archivePath string) (string, error) {
	input, err := os.Open(archivePath)
	if err != nil {
		return "", err
	}
	defer input.Close()

	format, stream, err := archives.Identify(context.Background(), archiveIdentityName(archivePath), input)
	if err != nil {
		return "", err
	}
	extractor, ok := format.(archives.Extractor)
	if !ok {
		return "", fmt.Errorf("format specified by archive filename is not extractable: %s (%T)", archivePath, format)
	}

	destinationDir := filepath.Dir(archivePath)
	var newPath string
	err = extractor.Extract(context.Background(), stream, func(ctx context.Context, entry archives.FileInfo) error {
		if entry.IsDir() {
			return nil
		}
		if !entry.Mode().IsRegular() {
			return fmt.Errorf("unsupported non-regular archive entry: %s", entry.NameInArchive)
		}
		entryPath := entry.NameInArchive
		if _, err := ResolvePathWithin(destinationDir, entryPath); err != nil {
			return fmt.Errorf("unsafe archive entry %q: %w", entryPath, err)
		}

		// Archives downloaded from IRC normally contain one book, sometimes inside
		// a wrapping directory. Flatten the selected entry and never let archive
		// paths control the extraction destination.
		entryName := filepath.Base(filepath.FromSlash(entryPath))
		out, candidatePath, err := OpenUniqueTempFile(destinationDir, entryName)
		if err != nil {
			return err
		}

		source, err := entry.Open()
		if err != nil {
			out.Close()
			os.Remove(candidatePath)
			return err
		}
		copied, copyErr := io.Copy(out, io.LimitReader(source, maxArchiveExtractSize+1))
		sourceCloseErr := source.Close()
		closeErr := out.Close()
		if copyErr != nil {
			os.Remove(candidatePath)
			return copyErr
		}
		if sourceCloseErr != nil {
			os.Remove(candidatePath)
			return sourceCloseErr
		}
		if closeErr != nil {
			os.Remove(candidatePath)
			return closeErr
		}
		if copied > maxArchiveExtractSize {
			os.Remove(candidatePath)
			return fmt.Errorf("archive entry %q exceeds maximum extracted size", entryPath)
		}
		if entry.Size() >= 0 && copied != entry.Size() {
			os.Remove(candidatePath)
			return ErrNotFullyCopied
		}

		newPath = candidatePath
		return fs.SkipAll
	})

	if err != nil {
		return "", err
	}

	// If we extracted a file, send that file and remove the zip file
	if newPath != "" {
		err := os.Remove(archivePath)
		if err != nil {
			log.Println("remove error", err)
		}
		return newPath, nil
	} else {
		return archivePath, nil
	}
}

func archiveIdentityName(path string) string {
	name := filepath.Base(path)
	return strings.TrimSuffix(name, ".temp")
}

// IsArchive returns true if the file at the given path is an archive that can
// be extracted. Returns false otherwise.
func IsArchive(path string) bool {
	format, _, err := archives.Identify(context.Background(), archiveIdentityName(path), nil)
	if err != nil {
		return false
	}
	_, ok := format.(archives.Extractor)
	return ok
}
