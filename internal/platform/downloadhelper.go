package platform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"runttd/internal/domain"
	"runttd/internal/messages"
)

// ProgressFunc reports download progress; total is -1 when the size is unknown.
type ProgressFunc func(done, total int64)

type DownloadPhase int

const (
	Downloading DownloadPhase = iota
	Extracting
)

type DownloadCallbacks struct {
	Progress ProgressFunc
	OnPhase  func(DownloadPhase) // called synchronously before the GET and before extraction

	// Installed is asked once this process owns the download folder. Another RunTTD may
	// have installed the version meanwhile, and its game may already be running.
	Installed func() bool

	OnDamaged func() // called when a finished download does not match its published checksum

	OnFailed func(reason string) // called with why the install failed, in words for the user
}

func (c *DownloadCallbacks) phase(phase DownloadPhase) {
	if c != nil && c.OnPhase != nil {
		c.OnPhase(phase)
	}
}

func (c *DownloadCallbacks) failed(err error) {
	if c != nil && c.OnFailed != nil && err != nil {
		c.OnFailed(downloadFailureReason(err))
	}
}

type httpStatusError int

func (e httpStatusError) Error() string {
	return messages.Text("download.http_status", messages.Values{"Status": int(e)})
}

// downloadFailureReason names the common causes in plain words and returns any other error as it is.
func downloadFailureReason(err error) string {
	var pathErr *os.PathError
	var linkErr *os.LinkError
	var exitErr *exec.ExitError
	var opErr *net.OpError
	switch {
	case isDiskFull(err):
		return messages.Text("download.reason_disk_full")
	// The unpacking program itself could not start.
	case errors.As(err, &exitErr), errors.As(err, &pathErr) && pathErr.Op == "fork/exec":
		return messages.Text("download.reason_unpack")
	case errors.As(err, &linkErr):
		return messages.Text("download.reason_in_use")
	case errors.As(err, &pathErr), errors.Is(err, os.ErrPermission):
		return messages.Text("download.reason_folder")
	case isConnectionFailure(err):
		return messages.Text("download.reason_offline")
	case errors.As(err, &opErr), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, context.DeadlineExceeded):
		return messages.Text("download.reason_connection_lost")
	}
	return err.Error()
}

// A minute allows transient network pauses but bounds a stall even in headless mode.
var downloadIdleTimeout = time.Minute

type progressReader struct {
	r     io.Reader
	idle  *time.Timer
	total int64
	done  int64
	cb    ProgressFunc
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.idle.Reset(downloadIdleTimeout)
		if p.cb != nil {
			p.done += int64(n)
			p.cb(p.done, p.total)
		}
	}
	return n, err
}

// Hold the root lock through the swap for each candidate. A scan
// can run during extraction and has neither ownership nor the download logger.
func beginDownload(ctx context.Context, cfg *domain.Config, dir string, logger *Logger) (string, func(), error) {
	for {
		if err := ctx.Err(); err != nil {
			return "", nil, err
		}
		lock, err := tryDownloadLock(dir)
		if err != nil {
			return "", nil, err
		}
		if lock == nil {
			if err := sleepCtx(ctx, 100*time.Millisecond); err != nil {
				return "", nil, err
			}
			continue
		}
		sweepDownloads(cfg, dir, logger)
		// Keep the original basename for flat archives and disk images.
		work, err := os.MkdirTemp(dir, ".download-")
		if err != nil {
			lock.Close()
			return "", nil, err
		}
		return work, func() {
			os.RemoveAll(work)
			lock.Close()
		}, nil
	}
}

// downloadAndExtractTo removes the partial archive before callers try the next candidate.
// checksum is the published SHA-256 in hex; without a usable one the archive is
// installed unchecked, since old releases and custom mirrors publish none.
func downloadAndExtractTo(ctx context.Context, client *http.Client, url, archivePath, checksum string, cfg *domain.Config, osTag string, logger *Logger, callbacks *DownloadCallbacks) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	callbacks.phase(Downloading)
	if _, err := managedChildPath(cfg, archivePath); err != nil {
		return err
	}
	downloadDir := filepath.Dir(archivePath)
	work, finish, err := beginDownload(ctx, cfg, downloadDir, logger)
	if err != nil {
		return err
	}
	defer finish()
	if callbacks != nil && callbacks.Installed != nil && callbacks.Installed() {
		return nil
	}
	archivePath = filepath.Join(work, filepath.Base(archivePath))
	dlCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	resp, err := doGETWithRetry(dlCtx, client, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return httpStatusError(resp.StatusCode)
	}

	file, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	idle := time.AfterFunc(downloadIdleTimeout, func() { cancel(context.DeadlineExceeded) })
	src := &progressReader{r: resp.Body, total: resp.ContentLength, idle: idle}
	if callbacks != nil {
		src.cb = callbacks.Progress
	}
	hash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(file, hash), src)
	idle.Stop()
	closeErr := file.Close()
	if copyErr != nil {
		if cause := context.Cause(dlCtx); cause != nil {
			return cause
		}
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	got := hash.Sum(nil)
	if want, err := hex.DecodeString(checksum); err != nil || len(want) != sha256.Size {
		if logger != nil {
			logger.Append(messages.Text("logs.download_unchecked", messages.Values{"Asset": filepath.Base(archivePath)}))
		}
	} else if !bytes.Equal(got, want) {
		if callbacks != nil && callbacks.OnDamaged != nil {
			callbacks.OnDamaged()
		}
		return errors.New(messages.Text("download.damaged", messages.Values{"Got": hex.EncodeToString(got), "Want": hex.EncodeToString(want)}))
	}
	callbacks.phase(Extracting)
	// The phase callback can synchronize with a Cancel already queued by the UI.
	if err := ctx.Err(); err != nil {
		return err
	}
	return extractIntoVersionFolder(archivePath, downloadDir, osTag, cfg, logger)
}

// extractIntoVersionFolder extracts archivePath into downloadDir as one versioned
// subfolder. Flat archives and folders for a different version use the archive name.
func extractIntoVersionFolder(archivePath, downloadDir, osTag string, cfg *domain.Config, logger *Logger) error {
	tmp, err := os.MkdirTemp(downloadDir, ".extract-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	if err := ExtractArchive(archivePath, tmp, logger); err != nil {
		return err
	}

	entries, err := os.ReadDir(tmp)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return errors.New(messages.Text("extract.empty_archive", messages.Values{"Archive": filepath.Base(archivePath)}))
	}

	src := tmp
	name := archiveBaseName(archivePath)
	if len(entries) == 1 && entries[0].IsDir() {
		folder := entries[0].Name()
		src = filepath.Join(tmp, folder)
		archiveVersion, folderVersion := installVersion(name), installVersion(folder)
		if archiveVersion == "" || folderVersion == "" || strings.EqualFold(archiveVersion, folderVersion) {
			name = folder
		}
	}

	name = ensureOSTag(name, osTag)
	dst := filepath.Join(downloadDir, name)
	return swapInVersionFolder(src, dst, cfg, os.Rename, logger)
}

func installVersion(name string) string {
	if tag := jgrppOSTagStart.FindStringIndex(name); tag != nil {
		name = name[:tag[0]]
	}
	return parseVersionFromName(strings.TrimSuffix(name, "-win32"))
}

// swapInVersionFolder moves src to dst without losing an existing install. The old
// folder moves to a dot-prefixed backup, which scans skip, and is restored if the move
// fails or removed on success. rename is injectable for testing.
func swapInVersionFolder(src, dst string, cfg *domain.Config, rename func(string, string) error, logger *Logger) error {
	_, statErr := os.Stat(dst)
	if os.IsNotExist(statErr) {
		return rename(src, dst)
	}
	// Any other stat error is ambiguous; refuse rather than risk the old install.
	if statErr != nil {
		return messages.Wrap("download.check_install_failed", statErr, nil)
	}

	if _, err := deletableInstallPath(cfg, dst); err != nil {
		return err
	}
	backupDir, err := os.MkdirTemp(filepath.Dir(dst), ".bak-")
	if err != nil {
		return err
	}
	backup := filepath.Join(backupDir, filepath.Base(dst))
	// A locked old install can't be backed up; abort and leave it untouched.
	if err := rename(dst, backup); err != nil {
		os.RemoveAll(backupDir)
		return messages.Wrap("download.backup_failed", err, nil)
	}

	if err := rename(src, dst); err != nil {
		// If the restore fails too, the backup is the only intact copy; keep it and report its path.
		if restoreErr := rename(backup, dst); restoreErr != nil {
			return messages.Wrap("download.restore_failed", err, messages.Values{"RestoreError": restoreErr, "Path": backup})
		}
		os.RemoveAll(backupDir)
		return err
	}

	// The new install is in place, so a leftover backup only needs logging.
	if err := os.RemoveAll(backupDir); err != nil && logger != nil {
		logger.Append(messages.Text("logs.install_backup_cleanup_failed", messages.Values{"Cause": err}))
	}
	return nil
}

// archiveBaseName is the archive's file name without its extension.
func archiveBaseName(archivePath string) string {
	n := filepath.Base(archivePath)
	for _, ext := range []string{".tar.xz", ".tar.bz2", ".tar.gz", ".zip", ".dmg"} {
		if strings.HasSuffix(n, ext) {
			return strings.TrimSuffix(n, ext)
		}
	}
	return n
}

// ensureOSTag appends osTag when the extracted folder name lacks an OS tag, so
// tagless old archives such as 0.1.0 are found again after installation.
func ensureOSTag(name, osTag string) string {
	if osTag == "" {
		return name
	}
	lower := strings.ToLower(name)
	for _, tag := range []string{"windows-", "mingw-", "macos-universal", "macosx-universal", "linux-"} {
		if strings.Contains(lower, tag) {
			return name
		}
	}
	return name + "-" + osTag
}
