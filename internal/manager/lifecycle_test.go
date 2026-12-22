package manager

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"goyt/internal/config"
	"goyt/internal/core"
)

func lifecycleManager(t *testing.T, cfg *config.Config) *DownloadManager {
	t.Helper()
	dm := NewDownloadManager(core.NewDownloader("yt-dlp", "ffmpeg", "", false, false), 0, t.TempDir(), cfg)
	t.Cleanup(dm.Shutdown)
	return dm
}

func (dm *DownloadManager) track(d *core.Download) {
	dm.mutex.Lock()
	defer dm.mutex.Unlock()
	dm.downloads[d.ID] = d
}

// blockedPath returns a path os.Remove cannot delete: a non-empty directory.
func blockedPath(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "blocked.mp4")
	if err := os.MkdirAll(filepath.Join(path, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// The running job still sends progress after a removal cancels it, so the
// channel must stay open until that job closes it.
func TestRemoveRunningDownloadLeavesChannelToWorker(t *testing.T) {
	dm := lifecycleManager(t, &config.Config{})
	for _, status := range []core.DownloadStatus{core.StatusConverting, core.StatusDownloading, core.StatusPostProcessing} {
		id := string(status)
		ctx, cancel := context.WithCancel(t.Context())
		ch := make(chan core.DownloadProgress, 1)
		dm.track(&core.Download{ID: id, URL: id, Status: status})
		dm.mutex.Lock()
		dm.cancelFuncs[id] = cancel
		dm.progressChannels[id] = ch
		dm.mutex.Unlock()

		if err := dm.RemoveDownload(id); err != nil {
			t.Fatal(err)
		}
		if ctx.Err() == nil {
			t.Errorf("%s: job was not canceled", status)
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: progress send after removal: %v", status, r)
				}
			}()
			ch <- core.DownloadProgress{}
		}()
	}
}

func TestDeleteKeepsRecordWhenFileCannotBeRemoved(t *testing.T) {
	now := time.Now().Add(-48 * time.Hour)
	for name, remove := range map[string]func(*DownloadManager) error{
		"single": func(dm *DownloadManager) error { return dm.RemoveDownload("blocked") },
		"bulk":   func(dm *DownloadManager) error { return dm.DeleteAllCompleted() },
		"expiry": func(dm *DownloadManager) error { dm.cleanupExpiredDownloads(); return os.ErrPermission },
	} {
		t.Run(name, func(t *testing.T) {
			dm := lifecycleManager(t, &config.Config{CompletedFileExpiryHours: 1})
			blocked := blockedPath(t, dm.outputDir)
			dm.track(&core.Download{ID: "blocked", URL: "a", Status: core.StatusCompleted, OutputPath: blocked, CompletedAt: &now})
			dm.track(&core.Download{ID: "gone", URL: "b", Status: core.StatusCompleted, OutputPath: filepath.Join(dm.outputDir, "gone.mp4"), CompletedAt: &now})

			if err := remove(dm); err == nil {
				t.Error("deletion failure was reported as success")
			}
			if _, ok := dm.GetDownload("blocked"); !ok {
				t.Error("record dropped while its file is still on disk")
			}
			if _, ok := dm.GetDownload("gone"); ok && name != "single" {
				t.Error("record with an already missing file was kept")
			}
		})
	}
}

func TestLoadStateSkipsNullEntry(t *testing.T) {
	dir := t.TempDir()
	state := `{"version":"1.0","downloads":{"bad":null,"ok":{"id":"ok","url":"https://example.com/v","status":"failed"}}}`
	if err := os.WriteFile(filepath.Join(dir, ".goyt_state.json"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	dm := NewDownloadManager(core.NewDownloader("yt-dlp", "ffmpeg", "", false, false), 0, dir, &config.Config{})
	defer dm.Shutdown()
	if _, ok := dm.GetDownload("ok"); !ok {
		t.Fatal("valid entry was not restored")
	}
}

func TestUnreadableStateIsKeptAside(t *testing.T) {
	for name, state := range map[string]string{
		"corrupt":       `{"downloads": trunc`,
		"other version": `{"version":"9.9","downloads":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".goyt_state.json"), []byte(state), 0o600); err != nil {
				t.Fatal(err)
			}
			dm := NewDownloadManager(core.NewDownloader("yt-dlp", "ffmpeg", "", false, false), 0, dir, &config.Config{})
			dm.Shutdown()
			data, err := os.ReadFile(filepath.Join(dir, ".goyt_state.json.invalid"))
			if err != nil || string(data) != state {
				t.Fatalf("kept state = %q, %v; want the original bytes", data, err)
			}
		})
	}
}

// yt-dlp output already in flight can report post-processing just after the
// user paused or canceled; that must not undo the user's action.
func TestLateStatusDoesNotUndoPauseOrCancel(t *testing.T) {
	dm := lifecycleManager(t, &config.Config{})
	for _, status := range []core.DownloadStatus{core.StatusPaused, core.StatusCanceled} {
		dm.track(&core.Download{ID: "d", Status: status})
		dm.UpdateDownloadStatus("d", core.StatusPostProcessing)
		if got, _ := dm.GetDownload("d"); got.Status != status {
			t.Errorf("status = %s, want %s", got.Status, status)
		}
	}
}

func fakeConvertTools(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts as fake ffmpeg and ffprobe")
	}
	bin := t.TempDir()
	scripts := map[string]string{
		"ffmpeg":  "#!/bin/sh\nfor last in \"$@\"; do :; done\nprintf converted > \"$last\"\n",
		"ffprobe": "#!/bin/sh\necho '{\"streams\":[{\"codec_type\":\"video\",\"codec_name\":\"vp9\",\"width\":64,\"height\":64}]}'\n",
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(bin, "ffmpeg")
}

// Polls snapshots during the convert so the race detector sees any unlocked
// write to the live record.
func TestConvertUpdatesFileSizeWithoutRacing(t *testing.T) {
	dir := t.TempDir()
	dm := NewDownloadManager(core.NewDownloader("yt-dlp", fakeConvertTools(t), "", false, false), 1, dir, &config.Config{})
	defer dm.Shutdown()
	src := filepath.Join(dir, "clip.webm")
	if err := os.WriteFile(src, []byte(strings.Repeat("x", 500)), 0o600); err != nil {
		t.Fatal(err)
	}
	dm.track(&core.Download{ID: "c", URL: "u", Type: core.VideoDownload, Status: core.StatusCompleted, OutputPath: src, FileSize: 500})
	if err := dm.ConvertDownload("c"); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		got, _ := dm.GetDownload("c")
		if got.Status == core.StatusCompleted {
			if !got.Converted || got.FileSize != int64(len("converted")) {
				t.Fatalf("converted=%v size=%d error=%q, want size %d", got.Converted, got.FileSize, got.Error, len("converted"))
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("convert did not finish")
		}
	}
}

// A convert shows as completed slightly before its job has cleaned up. Starting
// another then would let the old job close the new one's channel.
func TestConvertWaitsForPreviousJobToSettle(t *testing.T) {
	dm := lifecycleManager(t, &config.Config{})
	dm.track(&core.Download{ID: "c", Type: core.VideoDownload, Status: core.StatusCompleted, OutputPath: "clip.webm"})
	dm.mutex.Lock()
	dm.cancelFuncs["c"] = func() {}
	dm.mutex.Unlock()
	if err := dm.ConvertDownload("c"); err == nil {
		t.Fatal("second convert started while the first was still settling")
	}
}

func TestStateReadErrorKeepsFile(t *testing.T) {
	dir := t.TempDir()
	// Reading a directory fails for every user, including root.
	if err := os.Mkdir(filepath.Join(dir, ".goyt_state.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	dm := NewDownloadManager(core.NewDownloader("yt-dlp", "ffmpeg", "", false, false), 0, dir, &config.Config{})
	defer dm.Shutdown()
	if _, err := os.Stat(filepath.Join(dir, ".goyt_state.json.invalid")); err != nil {
		t.Fatalf("unreadable state was not kept aside: %v", err)
	}
}
