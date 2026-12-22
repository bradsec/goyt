package core

import (
	"slices"
	"testing"
)

// Playlist entries are remote input: a URL such as "--exec=..." must reach
// yt-dlp as a URL, never as an option.
func TestURLIsNeverParsedAsOption(t *testing.T) {
	const hostile = "--exec=touch /tmp/pwned"
	d := NewDownloader("yt-dlp", "ffmpeg", "", false, false)
	args := d.buildYtDlpArgs(DownloadRequest{URL: hostile, Type: VideoDownload, Format: FormatMP4}, &Download{ID: "x"})
	if n := len(args); args[n-1] != hostile || args[n-2] != "--" {
		t.Errorf("download args end with %q, want \"--\" then the URL", args[n-2:])
	}

	// The fake exits non-zero unless "--" directly precedes the URL.
	guarded := fakeYtDlp(t, `prev=; for a in "$@"; do last=$prev; prev=$a; done
[ "$last" = -- ] || exit 9
case "$*" in
  *--flat-playlist*) echo '{"id":"a","url":"https://example.com/a"}' ;;
  *--dump-json*) echo '{"title":"t"}' ;;
  *) echo title; echo filename ;;
esac
`)
	if _, err := guarded.GetPlaylistItems(hostile); err != nil {
		t.Errorf("GetPlaylistItems: %v", err)
	}
	if _, err := guarded.GetVideoInfo(hostile); err != nil {
		t.Errorf("GetVideoInfo: %v", err)
	}
	if _, _, err := guarded.getSelectedInfo(t.Context(), DownloadRequest{URL: hostile, Type: VideoDownload}); err != nil {
		t.Errorf("getSelectedInfo: %v", err)
	}
}

func TestPlaylistDropsBlockedHosts(t *testing.T) {
	d := fakeYtDlp(t, `cat <<'JSON'
{"id":"ok","url":"https://example.com/a"}
{"id":"loop","url":"http://127.0.0.1:8080/admin"}
{"id":"meta","url":"http://169.254.169.254/latest/meta-data/"}
{"id":"nourl"}
JSON
`)
	items, err := d.GetPlaylistItems("https://example.com/list")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	if want := []string{"ok", "nourl"}; !slices.Equal(ids, want) {
		t.Fatalf("items = %v, want %v", ids, want)
	}
}
