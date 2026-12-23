package plugins

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"
)

const (
	// MaxArchive bounds the package a user sends.
	MaxArchive = 10 << 20

	maxUnpacked = 30 << 20
	maxFiles    = 2000
	maxPath     = 300
)

var errTooLarge = fmt.Errorf("the package unpacks to more than %d MiB or %d files", maxUnpacked>>20, maxFiles)

type entry struct {
	executable bool
	content    []byte
}

type unpacker struct {
	files   map[string]*entry
	skipped []string
	seen    int
	room    int64
}

// unpack reads an archive into memory. Files are never written to a path the archive names.
func unpack(archive []byte) (map[string]*entry, []string, error) {
	if len(archive) > MaxArchive {
		return nil, nil, fmt.Errorf("the package is larger than %d MiB", MaxArchive>>20)
	}
	u := &unpacker{files: map[string]*entry{}, room: maxUnpacked}
	var err error
	switch {
	case bytes.HasPrefix(archive, []byte("PK\x03\x04")):
		err = u.zip(archive)
	case bytes.HasPrefix(archive, []byte{0x1f, 0x8b}):
		err = u.tar(archive)
	default:
		err = errors.New("the package is neither a .zip nor a .tar.gz archive")
	}
	if err != nil {
		return nil, nil, err
	}
	return u.root(), u.skipped, nil
}

func (u *unpacker) zip(archive []byte) error {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return fmt.Errorf("the .zip archive cannot be read: %w", err)
	}
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		if err := u.add(file.Name, file.Mode(), func() (io.ReadCloser, error) { return file.Open() }); err != nil {
			return err
		}
	}
	return nil
}

func (u *unpacker) tar(archive []byte) error {
	unzipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return fmt.Errorf("the .tar.gz archive cannot be read: %w", err)
	}
	// Bounds the headers and the files that are skipped as well.
	reader := tar.NewReader(io.LimitReader(unzipped, 2*maxUnpacked))
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("the .tar.gz archive cannot be read: %w", err)
		}
		switch header.Typeflag {
		case tar.TypeDir, tar.TypeXGlobalHeader:
			continue
		}
		mode := header.FileInfo().Mode()
		if header.Typeflag != tar.TypeReg {
			// The mode of a hard link is that of a regular file.
			mode |= fs.ModeIrregular
		}
		if err := u.add(header.Name, mode, func() (io.ReadCloser, error) { return io.NopCloser(reader), nil }); err != nil {
			return err
		}
	}
}

func (u *unpacker) add(name string, mode fs.FileMode, open func() (io.ReadCloser, error)) error {
	if u.seen++; u.seen > maxFiles {
		return errTooLarge
	}
	clean := path.Clean(strings.TrimPrefix(name, "./"))
	switch {
	case !fs.ValidPath(clean) || strings.ContainsAny(clean, "\\\x00\n\r") || !utf8.ValidString(clean) || len(clean) > maxPath:
		return fmt.Errorf("the package has a file with the path %q", clip(name, 100))
	case !mode.IsRegular():
		u.skipped = append(u.skipped, fmt.Sprintf("%s was left out: it is a link or a device", clip(clean, 100)))
		return nil
	case strings.HasPrefix(clean, "__MACOSX/") || path.Base(clean) == ".DS_Store":
		return nil
	}

	body, err := open()
	if err != nil {
		return fmt.Errorf("%s cannot be read: %w", clip(clean, 100), err)
	}
	defer body.Close()
	content, err := io.ReadAll(io.LimitReader(body, u.room+1))
	if err != nil {
		return fmt.Errorf("%s cannot be read: %w", clip(clean, 100), err)
	}
	if u.room -= int64(len(content)); u.room < 0 {
		return errTooLarge
	}
	u.files[clean] = &entry{executable: mode&0o111 != 0, content: content}
	return nil
}

// root drops the one directory that archives of a repository or a folder wrap everything in.
func (u *unpacker) root() map[string]*entry {
	if u.files[manifestFile] != nil {
		return u.files
	}
	top := ""
	for name := range u.files {
		first, _, nested := strings.Cut(name, "/")
		if !nested || top != "" && first != top {
			return u.files
		}
		top = first
	}
	unwrapped := make(map[string]*entry, len(u.files))
	for name, file := range u.files {
		unwrapped[strings.TrimPrefix(name, top+"/")] = file
	}
	return unwrapped
}

// SandboxFolder holds the files of skills, one directory per plugin and skill, in the working
// directory of a sandbox.
const SandboxFolder = ".skills"

// Pack returns the files of a skill as a tar archive to unpack in the working directory of a sandbox.
func (p *Plugin) Pack(skill Skill) ([]byte, error) {
	if len(skill.Files) == 0 {
		return nil, nil
	}
	var buf bytes.Buffer
	archive := tar.NewWriter(&buf)
	for _, file := range skill.Files {
		mode := int64(0o644)
		if file.Executable {
			mode = 0o755
		}
		header := &tar.Header{
			Typeflag: tar.TypeReg, Name: path.Join(SandboxFolder, p.Name, skill.Name, file.Path), Mode: mode, Size: int64(len(file.Content)),
		}
		if err := archive.WriteHeader(header); err != nil {
			return nil, fmt.Errorf("failed to pack %s: %w", file.Path, err)
		}
		if _, err := archive.Write(file.Content); err != nil {
			return nil, fmt.Errorf("failed to pack %s: %w", file.Path, err)
		}
	}
	if err := archive.Close(); err != nil {
		return nil, fmt.Errorf("failed to pack the files of %s: %w", skill.Name, err)
	}
	return buf.Bytes(), nil
}
