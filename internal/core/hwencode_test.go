package core

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// fakeEncoderFfmpeg only encodes with the named encoder on the named device,
// while listing every encoder the way a full ffmpeg build does.
func fakeEncoderFfmpeg(t *testing.T, encoder, device string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as a fake ffmpeg")
	}
	path := filepath.Join(t.TempDir(), "ffmpeg")
	script := `#!/bin/sh
case "$*" in
  *-encoders*) echo h264_nvenc h264_qsv h264_vaapi; exit 0 ;;
  *"-c:v ` + encoder + ` "*) ;;
  *) exit 1 ;;
esac
case "$*" in *"` + device + `"*) exit 0 ;; esac
exit 1
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSelectEncoderUsesOnlyWorkingHardware(t *testing.T) {
	dir := t.TempDir()
	for _, node := range []string{"renderD128", "renderD129"} {
		if err := os.WriteFile(filepath.Join(dir, node), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	previous := renderNodeGlob
	renderNodeGlob = filepath.Join(dir, "renderD*")
	t.Cleanup(func() { renderNodeGlob = previous })

	second := filepath.Join(dir, "renderD129")
	for _, tc := range []struct {
		name, encoder, device string
		enabled               bool
		want                  string
	}{
		{"nvidia", "h264_nvenc", "", true, "h264_nvenc"},
		{"vaapi on the second gpu", "h264_vaapi", second, true, "h264_vaapi (" + second + ")"},
		{"listed but not usable", "none", "", true, "libx264"},
		{"setting off", "h264_nvenc", "", false, "libx264"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ffmpeg := fakeEncoderFfmpeg(t, tc.encoder, tc.device)
			d := NewDownloader("yt-dlp", ffmpeg, "", tc.enabled, false)
			if got := d.selectEncoder(t.Context(), ffmpeg); got.name != tc.want {
				t.Errorf("encoder = %q, want %q", got.name, tc.want)
			}
		})
	}
}

func TestConvertArgsMatchEncoder(t *testing.T) {
	previous := renderNodeGlob
	renderNodeGlob = filepath.Join(t.TempDir(), "renderD128")
	t.Cleanup(func() { renderNodeGlob = previous })
	if err := os.WriteFile(renderNodeGlob, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	d := NewDownloader("yt-dlp", "ffmpeg", "", true, false)
	encoders := hardwareEncoders()
	if len(encoders) != 3 {
		t.Fatalf("got %d candidates, want nvenc, qsv, and one vaapi device", len(encoders))
	}
	for _, encoder := range encoders {
		args := d.buildConvertArgs("in", "out", "progress", MediaInfo{Width: 3840, Height: 2160, HDR: true}, true, 1080, encoder)
		if slices.Contains(args, "-crf") {
			t.Errorf("%s: -crf only applies to libx264: %v", encoder.name, args)
		}
		if slices.Contains(args, "-hwaccel") {
			t.Errorf("%s: GPU decoding fails on AV1 with older GPUs: %v", encoder.name, args)
		}
		vaapi := strings.HasPrefix(encoder.name, "h264_vaapi")
		filter := args[slices.Index(args, "-vf")+1]
		if vaapi != strings.HasSuffix(filter, ",format=nv12,hwupload") {
			t.Errorf("%s: filter = %q", encoder.name, filter)
		}
		if device := slices.Index(args, "-vaapi_device"); vaapi && (device < 0 || device > slices.Index(args, "-i")) {
			t.Errorf("%s: device must come before -i: %v", encoder.name, args)
		}
	}
}
