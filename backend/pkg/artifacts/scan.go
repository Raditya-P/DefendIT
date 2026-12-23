package artifacts

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"defendit/pkg/docker"
	"defendit/pkg/flowfiles"
	"defendit/pkg/plugins"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"
)

// maxScanOutput bounds what a listing of /work may send, whatever the sandbox holds.
const maxScanOutput = 16 << 20

var (
	// ownFolders are the top-level folders of /work that the server or its tools fill.
	ownFolders = []string{flowfiles.UploadsDirName, flowfiles.ResourcesDirName, plugins.SandboxFolder, "browser"}
	// cacheFolders are left out wherever they are: they are rebuilt from elsewhere and are large.
	cacheFolders = []string{
		"node_modules", ".git", ".cache", "__pycache__", ".npm", ".pnpm-store", ".yarn", ".gradle", ".m2",
		".venv", "venv", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".tox",
	}
)

const reasonCache = "a folder of dependencies, version control or caches"

// scanScript prints one line for each file (F), skipped folder (D) and link leaving /work (L). Names with a
// newline are pruned first, so that no name can forge a line.
var scanScript = `cd "$1" || exit 3
nl=$(printf '\nx'); nl=${nl%x}
find . -xdev \( ` + findTerms("-path ./", ownFolders) + ` -o -name "*$nl*" \) -prune -o \
  \( -type d \( ` + findTerms("-name ", cacheFolders) + ` \) -prune -exec printf 'D|%s\n' {} \; \) -o \
  -type f -exec stat -c 'F|%s|%Y|%a|%y|%z|%n' {} + -o \
  -type l -exec sh -c 'root=$(pwd -P); for l; do t=$(readlink -f "$l") || continue
    case "$t" in "$root"|"$root"/*) ;; *) printf "L|%s\n" "$l";; esac; done' sh {} +`

func findTerms(test string, names []string) string {
	terms := make([]string, len(names))
	for i, name := range names {
		terms[i] = test + name
	}
	return strings.Join(terms, " -o ")
}

type found struct {
	rel     string
	size    int64
	modTime int64
	mode    int64
	stamp   string
}

type scan struct {
	files     []found
	skipped   []Skipped
	truncated bool
}

// relativeName turns a path below /work into the one it is stored under, or says why it cannot be stored.
func relativeName(raw string) (string, string) {
	rel := strings.TrimPrefix(raw, "./")
	if !utf8.ValidString(rel) {
		return "", "its name is not valid UTF-8"
	}
	// The download and delete requests trim and re-split paths, so a name they would change is refused here.
	if rel == "" || strings.ContainsRune(rel, '\\') || strings.TrimSpace(rel) != rel || path.Clean("/"+rel) != "/"+rel {
		return "", "its name cannot be stored"
	}
	for _, part := range strings.Split(rel, "/") {
		if len(part) > flowfiles.MaxFileNameLength || strings.ContainsFunc(part, unicode.IsControl) {
			return "", "its name cannot be stored"
		}
	}
	return rel, ""
}

func leftOut(rel string) bool {
	parts := strings.Split(rel, "/")
	if slices.Contains(ownFolders, parts[0]) {
		return true
	}
	return slices.ContainsFunc(parts[:len(parts)-1], func(part string) bool {
		return slices.Contains(cacheFolders, part)
	})
}

func (s *scan) skip(raw string, size int64, reason string) {
	name := strings.ToValidUTF8(strings.TrimPrefix(raw, "./"), "?")
	s.skipped = append(s.skipped, Skipped{Path: name, Size: size, Reason: reason})
}

func parseScan(output []byte) scan {
	var result scan

	for _, line := range strings.Split(string(output), "\n") {
		kind, rest, ok := strings.Cut(line, "|")
		if !ok {
			continue
		}
		switch kind {
		case "D":
			result.skip(rest, 0, reasonCache)
		case "L":
			result.skip(rest, 0, "a link that leaves /work")
		case "F":
			fields := strings.SplitN(rest, "|", 6)
			if len(fields) != 6 {
				continue
			}
			size, sizeErr := strconv.ParseInt(fields[0], 10, 64)
			modTime, timeErr := strconv.ParseInt(fields[1], 10, 64)
			mode, modeErr := strconv.ParseInt(fields[2], 8, 64)
			if sizeErr != nil || timeErr != nil || modeErr != nil || size < 0 {
				continue
			}
			rel, reason := relativeName(fields[5])
			if reason != "" {
				result.skip(fields[5], size, reason)
				continue
			}
			result.files = append(result.files, found{
				rel: rel, size: size, modTime: modTime, mode: mode & 0o777,
				stamp: fields[0] + "|" + fields[3] + "|" + fields[4],
			})
		}
	}

	slices.SortFunc(result.files, func(a, b found) int { return strings.Compare(a.rel, b.rel) })

	return result
}

// runInSandbox runs a shell script in a sandbox and answers at most limit bytes of its output.
func runInSandbox(
	ctx context.Context, sandbox Sandbox, containerID, script string, args []string, limit int,
) ([]byte, bool, int, error) {
	created, err := sandbox.ContainerExecCreate(ctx, containerID, client.ExecCreateOptions{
		Cmd:          append([]string{"sh", "-c", script, "sh"}, args...),
		AttachStdout: true,
		AttachStderr: true,
	})
	if err != nil {
		return nil, false, 0, fmt.Errorf("failed to create a command in the sandbox: %w", err)
	}

	resp, err := sandbox.ContainerExecAttach(ctx, created.ID, client.ExecAttachOptions{})
	if err != nil {
		return nil, false, 0, fmt.Errorf("failed to start a command in the sandbox: %w", err)
	}
	defer resp.Close()

	stop := context.AfterFunc(ctx, resp.Close)
	defer stop()

	out := &limitedBuffer{left: limit}
	_, err = stdcopy.StdCopy(out, io.Discard, resp.Reader)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, false, 0, ctxErr
	}
	if err != nil {
		return nil, false, 0, fmt.Errorf("failed to read a command of the sandbox: %w", err)
	}

	inspect, err := sandbox.ContainerExecInspect(ctx, created.ID)
	if err != nil {
		return nil, false, 0, fmt.Errorf("failed to inspect a command of the sandbox: %w", err)
	}

	return out.Bytes(), out.truncated, inspect.ExitCode, nil
}

type limitedBuffer struct {
	bytes.Buffer
	left      int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	kept := p
	if len(kept) > b.left {
		kept, b.truncated = kept[:b.left], true
	}
	b.left -= len(kept)
	b.Buffer.Write(kept)

	return len(p), nil
}

func scanRunning(ctx context.Context, sandbox Sandbox, containerID string) (scan, error) {
	out, truncated, code, err := runInSandbox(
		ctx, sandbox, containerID, scanScript, []string{docker.WorkFolderPathInContainer}, maxScanOutput)
	if err != nil {
		return scan{}, err
	}
	// find exits non-zero for a single unreadable or vanished entry; the rest of its listing stands.
	if code == 3 {
		return scan{}, errors.New("the sandbox has no /work directory")
	}

	result := parseScan(out)
	result.truncated = truncated

	return result, nil
}

// walkArchive hands every file of /work to visit, for a sandbox that is stopped and can run no command.
func walkArchive(
	ctx context.Context, sandbox Sandbox, containerID string, skipped *scan,
	visit func(file found, content io.Reader) error,
) error {
	stream, _, err := sandbox.CopyFromContainer(ctx, containerID, docker.WorkFolderPathInContainer)
	if docker.IsNotFound(err) {
		return fmt.Errorf("%w: %w", ErrNoSandbox, err)
	}
	if err != nil {
		return fmt.Errorf("failed to read /work of the sandbox: %w", err)
	}
	defer stream.Close()

	root := path.Base(docker.WorkFolderPathInContainer) + "/"
	reader := tar.NewReader(stream)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("failed to read /work of the sandbox: %w", err)
		}
		raw, ok := strings.CutPrefix(header.Name, root)
		if !ok || header.Typeflag != tar.TypeReg {
			continue
		}
		rel, reason := relativeName(raw)
		if reason != "" {
			skipped.skip(raw, header.Size, reason)
			continue
		}
		if leftOut(rel) {
			continue
		}
		file := found{rel: rel, size: header.Size, modTime: header.ModTime.Unix(), mode: header.Mode & 0o777}
		if err := visit(file, reader); err != nil {
			return err
		}
	}
}
