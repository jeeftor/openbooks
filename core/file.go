package core

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/jeeftor/openbooks/dcc"
	"github.com/jeeftor/openbooks/util"
)

func DownloadExtractDCCString(baseDir, dccStr string, progress io.Writer) (string, error) {
	// Download the file and wait until it is completed
	download, err := dcc.ParseString(dccStr)
	if err != nil {
		return "", err
	}

	file, dccPath, err := util.OpenUniqueTempFile(baseDir, download.Filename)
	if err != nil {
		return "", err
	}

	writer := io.Writer(file)
	if progress != nil {
		writer = io.MultiWriter(file, progress)
	}

	// Download DCC data to the file
	err = download.Download(writer)
	closeErr := file.Close()
	if err != nil {
		os.Remove(dccPath)
		return "", err
	}
	if closeErr != nil {
		os.Remove(dccPath)
		return "", closeErr
	}
	if !util.IsArchive(dccPath) {
		return renameTempFile(dccPath)
	}

	extractedPath, err := util.ExtractArchive(dccPath)
	if err != nil {
		return "", err
	}

	return renameTempFile(extractedPath)
}

func renameTempFile(filePath string) (string, error) {
	if filepath.Ext(filePath) != ".temp" {
		return filePath, nil
	}

	desiredPath := filePath[:len(filePath)-len(".temp")]
	ext := filepath.Ext(desiredPath)
	stem := desiredPath[:len(desiredPath)-len(ext)]
	for index := 1; index < 1000; index++ {
		newPath := desiredPath
		if index > 1 {
			newPath = fmt.Sprintf("%s (%d)%s", stem, index, ext)
		}
		err := renameNoReplace(filePath, newPath)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return newPath, nil
	}
	return "", errors.New("unable to allocate a unique download filename")
}

func renameNoReplace(source, destination string) error {
	if err := os.Link(source, destination); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return err
		}
		if _, statErr := os.Lstat(destination); !errors.Is(statErr, fs.ErrNotExist) {
			return err
		}
		// Some filesystems do not support hard links. They are rare for the
		// same-directory moves used here; fall back after confirming the
		// destination was absent rather than treating every link failure as fatal.
		return os.Rename(source, destination)
	}
	return os.Remove(source)
}
