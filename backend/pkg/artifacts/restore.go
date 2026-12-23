package artifacts

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"defendit/pkg/docker"
	"defendit/pkg/flowfiles"

	"github.com/moby/moby/client"
)

const restoreBatch = 500

// presentScript prints the modification time of every argument that is already there; a link counts as newer
// than anything, so that nothing is written through it.
const presentScript = `for f; do
  if [ -L "$f" ]; then printf '9999999999|%s\n' "$f"
  elif [ -e "$f" ]; then stat -c '%Y|%n' "$f"
  fi
done`

// Restore puts the saved files of a flow back into its sandbox, leaving alone what is as new or newer there.
func (s *Saver) Restore(ctx context.Context, flowID int64, containerID string) error {
	unlock, err := s.lock(ctx, flowID)
	if err != nil {
		return err
	}
	defer unlock()

	root, err := os.OpenRoot(flowfiles.FlowDataDir(s.dataDir, uint64(flowID)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()

	var files []found
	list := readManifest(root)
	for rel, entry := range list.Files {
		info, err := root.Lstat(savedPath(rel))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, found{rel: rel, size: info.Size(), modTime: entry.ModTime, mode: entry.Mode})
	}

	var errs []error
	for start := 0; start < len(files); start += restoreBatch {
		batch := files[start:min(start+restoreBatch, len(files))]
		if err := s.restoreBatch(ctx, root, containerID, batch); err != nil {
			errs = append(errs, err)
		}
		if ctx.Err() != nil {
			break
		}
	}

	return errors.Join(errs...)
}

func (s *Saver) restoreBatch(ctx context.Context, root *os.Root, containerID string, files []found) error {
	args := make([]string, len(files))
	for i, file := range files {
		args[i] = path.Join(docker.WorkFolderPathInContainer, file.rel)
	}
	out, _, _, err := runInSandbox(ctx, s.sandbox, containerID, presentScript, args, maxScanOutput)
	if err != nil {
		return err
	}

	present := make(map[string]int64, len(files))
	for _, line := range strings.Split(string(out), "\n") {
		stamp, name, ok := strings.Cut(line, "|")
		if modTime, err := strconv.ParseInt(stamp, 10, 64); ok && err == nil {
			present[name] = modTime
		}
	}

	var missing []found
	for i, file := range files {
		if modTime, ok := present[args[i]]; !ok || modTime < file.modTime {
			missing = append(missing, file)
		}
	}
	if len(missing) == 0 {
		return nil
	}

	reader, writer := io.Pipe()
	written := make(chan error, 1)
	go func() {
		err := writeArchive(writer, root, missing)
		writer.CloseWithError(err)
		written <- err
	}()
	err = s.sandbox.CopyToContainer(ctx, containerID, docker.WorkFolderPathInContainer, reader,
		client.CopyToContainerOptions{})
	reader.Close()
	if writeErr := <-written; writeErr != nil && err == nil {
		err = writeErr
	}
	if err != nil {
		return fmt.Errorf("failed to put the saved files back into the sandbox: %w", err)
	}

	return nil
}

// writeArchive names files only: the daemon creates missing folders and leaves those that exist as they are.
func writeArchive(w io.Writer, root *os.Root, files []found) error {
	archive := tar.NewWriter(w)
	for _, file := range files {
		if err := archiveFile(archive, root, file); err != nil {
			return err
		}
	}
	return archive.Close()
}

func archiveFile(archive *tar.Writer, root *os.Root, file found) error {
	in, err := root.Open(savedPath(file.rel))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer in.Close()

	if err := archive.WriteHeader(&tar.Header{
		Typeflag: tar.TypeReg, Name: file.rel, Size: file.size, Mode: file.mode, ModTime: time.Unix(file.modTime, 0),
	}); err != nil {
		return err
	}
	_, err = io.CopyN(archive, in, file.size)

	return err
}
