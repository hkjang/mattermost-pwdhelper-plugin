package main

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/pkg/errors"
)

func main() {
	manifest, err := loadManifest("plugin.json")
	if err != nil {
		panic(err)
	}

	if manifest.Id == "" {
		panic("plugin id is required")
	}
	if manifest.Version == "" {
		panic("plugin version is required")
	}

	if err = os.RemoveAll("dist"); err != nil {
		panic(errors.Wrap(err, "failed to reset dist directory"))
	}
	if err = os.MkdirAll("dist", 0o755); err != nil {
		panic(errors.Wrap(err, "failed to create dist directory"))
	}

	archivePath := filepath.Join("dist", manifest.Id+"-"+manifest.Version+".tar.gz")
	archiveFile, err := os.Create(archivePath)
	if err != nil {
		panic(errors.Wrap(err, "failed to create release archive"))
	}
	defer func() { _ = archiveFile.Close() }()

	gzipWriter := gzip.NewWriter(archiveFile)
	defer func() { _ = gzipWriter.Close() }()

	tarWriter := tar.NewWriter(gzipWriter)
	defer func() { _ = tarWriter.Close() }()

	rootPath := manifest.Id
	if err = writeDirectoryHeader(tarWriter, rootPath); err != nil {
		panic(err)
	}

	if err = addTree(tarWriter, "plugin.json", path.Join(rootPath, "plugin.json")); err != nil {
		panic(err)
	}
	if _, err = os.Stat("assets"); err == nil {
		if err = addTree(tarWriter, "assets", path.Join(rootPath, "assets")); err != nil {
			panic(err)
		}
	}
	if _, err = os.Stat("public"); err == nil {
		if err = addTree(tarWriter, "public", path.Join(rootPath, "public")); err != nil {
			panic(err)
		}
	}
	if manifest.HasServer() {
		if err = writeDirectoryHeader(tarWriter, path.Join(rootPath, "server")); err != nil {
			panic(err)
		}
		if err = addTree(tarWriter, filepath.Join("server", "dist"), path.Join(rootPath, "server", "dist")); err != nil {
			panic(err)
		}
	}
	if manifest.HasWebapp() {
		if err = writeDirectoryHeader(tarWriter, path.Join(rootPath, "webapp")); err != nil {
			panic(err)
		}
		if err = addTree(tarWriter, filepath.Join("webapp", "dist"), path.Join(rootPath, "webapp", "dist")); err != nil {
			panic(err)
		}
	}
}

func loadManifest(path string) (*model.Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Wrap(err, "failed to read plugin.json")
	}

	var manifest model.Manifest
	if err = json.Unmarshal(data, &manifest); err != nil {
		return nil, errors.Wrap(err, "failed to parse plugin.json")
	}

	return &manifest, nil
}

func addTree(tw *tar.Writer, sourcePath string, archiveRoot string) error {
	return filepath.Walk(sourcePath, func(currentPath string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		relativePath, err := filepath.Rel(sourcePath, currentPath)
		if err != nil {
			return errors.Wrap(err, "failed to compute archive path")
		}

		archivePath := archiveRoot
		if relativePath != "." {
			archivePath = path.Join(archiveRoot, filepath.ToSlash(relativePath))
		}

		if info.IsDir() {
			return writeDirectoryHeader(tw, archivePath)
		}

		return writeFile(tw, currentPath, archivePath)
	})
}

func writeDirectoryHeader(tw *tar.Writer, archivePath string) error {
	header := &tar.Header{
		Name:     strings.TrimSuffix(filepath.ToSlash(archivePath), "/") + "/",
		Mode:     0o755,
		Typeflag: tar.TypeDir,
	}

	return errors.Wrap(tw.WriteHeader(header), "failed to write directory header")
}

func writeFile(tw *tar.Writer, sourcePath string, archivePath string) error {
	info, err := os.Stat(sourcePath)
	if err != nil {
		return errors.Wrap(err, "failed to stat file")
	}

	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return errors.Wrap(err, "failed to create file header")
	}
	header.Name = filepath.ToSlash(archivePath)
	header.Mode = fileModeForArchivePath(header.Name)

	if err = tw.WriteHeader(header); err != nil {
		return errors.Wrap(err, "failed to write file header")
	}

	file, err := os.Open(sourcePath) //nolint:gosec
	if err != nil {
		return errors.Wrap(err, "failed to open file for archiving")
	}
	defer func() { _ = file.Close() }()

	if _, err = io.Copy(tw, file); err != nil {
		return errors.Wrap(err, "failed to copy file into archive")
	}

	return nil
}

func fileModeForArchivePath(archivePath string) int64 {
	normalized := filepath.ToSlash(archivePath)
	if strings.Contains(normalized, "/server/dist/") {
		return 0o755
	}

	return 0o644
}
