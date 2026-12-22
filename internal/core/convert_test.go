package core

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// convertFixtureDownloader fakes ffmpeg (writes "converted" to its last
// argument) and its sibling ffprobe.
func convertFixtureDownloader(t *testing.T) *Downloader {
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
	return NewDownloader("yt-dlp", filepath.Join(bin, "ffmpeg"), "", false, false)
}

func TestConvertKeepsUnrelatedDestination(t *testing.T) {
	d := convertFixtureDownloader(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "movie.webm")
	unrelated := filepath.Join(dir, "movie.mp4")
	for path, body := range map[string]string{src: "source", unrelated: "unrelated"} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	got, err := d.ConvertToH264AAC(t.Context(), &Download{ID: "c1", OutputPath: src}, make(chan DownloadProgress, 10))
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(unrelated); err != nil || string(data) != "unrelated" {
		t.Fatalf("unrelated file = %q, %v; want it untouched", data, err)
	}
	if got == unrelated {
		t.Fatalf("converted file reported at the unrelated path %q", got)
	}
	if data, err := os.ReadFile(got); err != nil || string(data) != "converted" {
		t.Fatalf("converted file = %q, %v", data, err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("source remains after a successful convert: %v", err)
	}
}

func TestConvertReplacesOwnMP4(t *testing.T) {
	d := convertFixtureDownloader(t)
	src := filepath.Join(t.TempDir(), "movie.mp4")
	if err := os.WriteFile(src, []byte("source"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := d.ConvertToH264AAC(t.Context(), &Download{ID: "c2", OutputPath: src}, make(chan DownloadProgress, 10))
	if err != nil || got != src {
		t.Fatalf("ConvertToH264AAC = %q, %v; want %q", got, err, src)
	}
	if data, _ := os.ReadFile(src); string(data) != "converted" {
		t.Fatalf("file = %q, want converted", data)
	}
}

func TestParseFFmpegProgressReportsFinalizing(t *testing.T) {
	d := NewDownloader("yt-dlp", "ffmpeg", "", false, false)
	for _, tc := range []struct{ outTime, phase string }{
		{"50000000", "processing"},
		{"99500000", "finalizing"},
	} {
		ch := make(chan DownloadProgress, 1)
		d.parseFFmpegProgressData(map[string]string{"out_time_us": tc.outTime, "frame": "10"}, ch, "id", 100, time.Now())
		if p := <-ch; p.Phase != tc.phase {
			t.Errorf("out_time_us %s: phase = %q, want %q", tc.outTime, p.Phase, tc.phase)
		}
	}
}

func fakeYtDlp(t *testing.T, body string) *Downloader {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as a fake yt-dlp")
	}
	path := filepath.Join(t.TempDir(), "yt-dlp")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	return NewDownloader(path, "ffmpeg", "", false, false)
}

func TestDownloadFailsWhenOutputIsMissing(t *testing.T) {
	d := fakeYtDlp(t, "for a in \"$@\"; do [ \"$a\" = --dump-json ] && echo '{\"title\":\"gone\"}'; done\nexit 0\n")
	dl, err := d.Download(t.Context(), DownloadRequest{
		URL: "https://example.com/v", Type: VideoDownload, Format: FormatMP4, OutputDir: t.TempDir(),
	}, make(chan DownloadProgress, 10), nil, nil, nil, "gone")
	if err == nil || dl == nil || dl.Status != StatusFailed {
		t.Fatalf("Download = %+v, %v; want a failure when yt-dlp leaves no file", dl, err)
	}
}

func TestDownloadCancelsDuringMetadataLookup(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	// The child keeps stdout open, as yt-dlp's JavaScript runtime would.
	d := fakeYtDlp(t, "touch '"+started+"'\nsleep 20\n")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan *Download, 1)
	go func() {
		dl, _ := d.Download(ctx, DownloadRequest{
			URL: "https://example.com/v", Type: VideoDownload, Format: FormatMP4, OutputDir: t.TempDir(),
		}, make(chan DownloadProgress, 10), nil, nil, nil, "slow")
		done <- dl
	}()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("metadata lookup never started")
		}
	}
	cancel()
	select {
	case dl := <-done:
		if dl == nil || dl.Status != StatusCanceled {
			t.Fatalf("download = %+v, want canceled", dl)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not stop the metadata lookup")
	}
}
