package core

import (
	"os"
	"path/filepath"
	"testing"
)

// The fake follows yt-dlp's naming: AAC audio always gets .m4a, and Vorbis
// appends .ogg to a literal output name.
func TestDownloadAACAndOggOutputs(t *testing.T) {
	d := fakeYtDlp(t, `for a in "$@"; do [ "$a" = --dump-json ] && { echo '{"title":"song"}'; exit 0; }; done
while [ $# -gt 0 ]; do
  case "$1" in --audio-format) format=$2 ;; --output) out=$2 ;; --postprocessor-args) pp=$2 ;; esac
  shift
done
case "$format:$pp" in
  m4a:*"-c:a aac "*) printf audio > "$out" ;;
  aac:*) printf audio > "${out%.*}.m4a" ;;
  vorbis:*"-c:a libvorbis "*) printf audio > "$out.ogg" ;;
  *) echo "ERROR: invalid audio format \"$format\" given" >&2; exit 2 ;;
esac
`)
	for format, want := range map[string]string{"aac": "song.m4a", "ogg": "song.ogg"} {
		t.Run(format, func(t *testing.T) {
			dir := t.TempDir()
			dl, err := d.Download(t.Context(), DownloadRequest{
				URL: "https://example.com/a", Type: AudioDownload, Format: format, OutputDir: dir,
			}, make(chan DownloadProgress, 10), nil, nil, nil, "a")
			if err != nil {
				t.Fatal(err)
			}
			if dl.OutputPath != filepath.Join(dir, want) || dl.Filename != want || dl.FileSize != 5 || dl.Format != format {
				t.Errorf("download = %q, %q, %d bytes, format %q; want %s", dl.OutputPath, dl.Filename, dl.FileSize, dl.Format, want)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 {
				t.Errorf("directory holds %v, %v; want only %s", entries, err, want)
			}
		})
	}
}
