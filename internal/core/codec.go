package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"goyt/internal/utils"
)

// resolveExecutable turns a configured binary reference into a validated
// absolute path. Bare command names (e.g. "ffmpeg", "ffprobe") are resolved on
// PATH via exec.LookPath; explicit paths are used as-is. The result is checked
// with utils.ValidateExecutablePath, which requires an absolute, existing,
// executable file. This lets PATH-based ffmpeg/ffprobe (the common default)
// work while keeping the absolute-path safety guarantee.
func resolveExecutable(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("executable path cannot be empty")
	}
	resolved := name
	if !strings.ContainsRune(name, os.PathSeparator) && !filepath.IsAbs(name) {
		p, err := exec.LookPath(name)
		if err != nil {
			return "", fmt.Errorf("executable %q not found on PATH: %w", name, err)
		}
		resolved = p
	}
	if !filepath.IsAbs(resolved) {
		abs, err := filepath.Abs(resolved)
		if err != nil {
			return "", err
		}
		resolved = abs
	}
	if err := utils.ValidateExecutablePath(resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

// MediaInfo is what ffprobe reports about a finished file, reduced to the
// labels the UI shows.
type MediaInfo struct {
	VideoCodec    string
	AudioCodec    string
	Resolution    string
	Width         int
	Height        int
	HDR           bool
	AudioChannels string
	AudioBitrate  string
}

func parseMediaOutput(out []byte) (MediaInfo, error) {
	var probe struct {
		Streams []struct {
			CodecType     string `json:"codec_type"`
			CodecName     string `json:"codec_name"`
			Width         int    `json:"width"`
			Height        int    `json:"height"`
			ColorTransfer string `json:"color_transfer"`
			Channels      int    `json:"channels"`
			BitRate       string `json:"bit_rate"`
		} `json:"streams"`
		Format struct {
			BitRate string `json:"bit_rate"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &probe); err != nil {
		return MediaInfo{}, err
	}
	var info MediaInfo
	for _, stream := range probe.Streams {
		switch stream.CodecType {
		case "video":
			if info.VideoCodec != "" {
				continue
			}
			info.VideoCodec = strings.ToLower(stream.CodecName)
			info.Resolution = resolutionLabel(stream.Width, stream.Height)
			info.Width, info.Height = stream.Width, stream.Height
			// PQ and HLG transfer functions mark HDR; 10-bit alone (VP9 Profile 2)
			// is also used for SDR, so it is not a signal.
			info.HDR = stream.ColorTransfer == "smpte2084" || stream.ColorTransfer == "arib-std-b67"
		case "audio":
			if info.AudioCodec != "" {
				continue
			}
			info.AudioCodec = strings.ToLower(stream.CodecName)
			info.AudioChannels = channelLabel(stream.Channels)
			info.AudioBitrate = bitrateLabel(stream.BitRate)
		}
	}
	if info.VideoCodec == "" && info.AudioBitrate == "" {
		info.AudioBitrate = bitrateLabel(probe.Format.BitRate)
	}
	return info, nil
}

func channelLabel(channels int) string {
	switch channels {
	case 1:
		return "Mono"
	case 2:
		return "Stereo"
	case 6:
		return "5.1"
	case 8:
		return "7.1"
	default:
		if channels > 0 {
			return fmt.Sprintf("%d channels", channels)
		}
		return ""
	}
}

// resolutionLabel names the quality tier the way video sites do. Either side
// may qualify a tier, so cinema crops (3840x1608) still read as 4K and
// portrait video (1080x1920) as 1080p.
func resolutionLabel(width, height int) string {
	short, long := min(width, height), max(width, height)
	if short <= 0 {
		return ""
	}
	tiers := []struct {
		short, long int
		label       string
	}{
		{4320, 7680, "8K"},
		{2160, 3840, "4K"},
		{1440, 2560, "1440p"},
		{1080, 1920, "1080p"},
		{720, 1280, "720p"},
	}
	for _, t := range tiers {
		if short >= t.short || long >= t.long {
			return t.label
		}
	}
	return fmt.Sprintf("%dp", short)
}

func bitrateLabel(raw string) string {
	bps, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || bps <= 0 {
		return ""
	}
	return fmt.Sprintf("%d kbps", (bps+500)/1000)
}

// ffprobePath resolves the ffprobe binary. When ffmpegPath points at a real
// file (e.g. the bundled Windows ffmpeg.exe), ffprobe is its sibling; otherwise
// fall back to "ffprobe" on PATH.
func (d *Downloader) ffprobePath() string {
	p := d.ffmpegPath
	if p == "" || p == "ffmpeg" || p == "ffmpeg.exe" {
		return "ffprobe"
	}
	dir := filepath.Dir(p)
	name := "ffprobe"
	if strings.EqualFold(filepath.Ext(p), ".exe") {
		name = "ffprobe.exe"
	}
	return filepath.Join(dir, name)
}

// ProbeMedia returns codec and final quality labels from the media file.
func (d *Downloader) ProbeMedia(filePath string) (MediaInfo, error) {
	probe, err := resolveExecutable(d.ffprobePath())
	if err != nil {
		return MediaInfo{}, fmt.Errorf("invalid ffprobe path: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// #nosec G204 - probe path is validated above; filePath is an internal path.
	cmd := exec.CommandContext(ctx, probe,
		"-v", "error",
		"-show_entries", "stream=codec_type,codec_name,width,height,color_transfer,channels,bit_rate:format=bit_rate",
		"-of", "json",
		filePath)
	out, err := cmd.Output()
	if err != nil {
		return MediaInfo{}, fmt.Errorf("ffprobe failed: %w", err)
	}
	return parseMediaOutput(out)
}

// probeDurationSeconds returns the media duration in seconds, or 0 if unknown.
// Used as the fallback duration for ffmpeg progress percentage during convert.
func (d *Downloader) probeDurationSeconds(filePath string) float64 {
	probe, err := resolveExecutable(d.ffprobePath())
	if err != nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// #nosec G204 - probe path is validated above; filePath is an internal path.
	cmd := exec.CommandContext(ctx, probe,
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		filePath)
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	secs, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0
	}
	return secs
}

// buildConvertArgs builds ffmpeg arguments to transcode srcPath to H.264 + AAC
// MP4 at dstPath, writing progress to progressFile. Uses a hardware H.264
// encoder when available, otherwise libx264.
func (d *Downloader) buildConvertArgs(srcPath, dstPath, progressFile string, media MediaInfo, toneMap bool, cap int) []string {
	args := []string{"-hide_banner", "-nostdin"}

	hwAccel := d.getHardwareAcceleration()
	if hwAccel != "" {
		args = append(args, strings.Fields(hwAccel)...)
	}
	args = append(args, "-i", srcPath)
	if cap <= 0 {
		cap = 1080
	}
	filter := fmt.Sprintf("scale=w='trunc(iw*min(1\\,%d/min(iw\\,ih))/2)*2':h='trunc(ih*min(1\\,%d/min(iw\\,ih))/2)*2'", cap, cap)
	width, height := 0, 0
	if media.Width >= 2 && media.Height >= 2 {
		factor := min(1, float64(cap)/float64(min(media.Width, media.Height)))
		width = int(float64(media.Width)*factor) / 2 * 2
		height = int(float64(media.Height)*factor) / 2 * 2
		filter = fmt.Sprintf("scale=%d:%d", width, height)
	}
	if media.HDR && toneMap {
		const toneMapChain = "transfer=linear:npl=100,format=gbrpf32le,tonemap=tonemap=hable,zscale=primaries=bt709:transfer=bt709:matrix=bt709:range=tv"
		if width > 0 {
			// Scale in the first zscale so the float tone-map runs on the
			// output size: about 3x faster than tone-mapping at 4K.
			filter = fmt.Sprintf("zscale=w=%d:h=%d:%s,format=yuv420p", width, height, toneMapChain)
		} else {
			filter = "zscale=" + toneMapChain + "," + filter
		}
	}
	args = append(args, "-vf", filter)
	if media.HDR && toneMap {
		args = append(args, "-color_primaries", "bt709", "-color_trc", "bt709", "-colorspace", "bt709", "-color_range", "tv")
	}

	vEncoder := "libx264"
	if hwAccel != "" {
		vEncoder = d.getHardwareEncoder()
	}
	args = append(args,
		"-c:v", vEncoder, "-crf", "23", "-preset", "fast", "-profile:v", "main",
		"-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "128k", "-ac", "2", "-ar", "44100",
		"-movflags", "+faststart",
		// Force the mp4 muxer: the temp output ends in ".mp4.tmp", so ffmpeg
		// cannot infer the format from the extension.
		"-f", "mp4",
		"-progress", progressFile, "-nostats", "-loglevel", "warning",
		"-y", dstPath,
	)
	return args
}

// reserveOutputPath creates an empty "<base>.mp4" for the caller to rename
// onto, numbering the name when another file already has it. Creating the file
// stops concurrent converts from choosing the same name.
func reserveOutputPath(dir, base string) (string, error) {
	for n := 1; n <= 1000; n++ {
		name := base + ".mp4"
		if n > 1 {
			name = fmt.Sprintf("%s (%d).mp4", base, n)
		}
		path := filepath.Join(dir, name)
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // dir and base come from the source file
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("failed to reserve converted file name: %w", err)
		}
		if err := file.Close(); err != nil {
			_ = os.Remove(path)
			return "", fmt.Errorf("failed to reserve converted file name: %w", err)
		}
		return path, nil
	}
	return "", fmt.Errorf("no free file name for converted %q", base)
}

// ConvertToH264AAC transcodes download.OutputPath to H.264 + AAC MP4, replacing
// the original on success. The new path (always .mp4) is returned. Progress is
// streamed via the existing ffmpeg progress-file monitor. The original file is
// left untouched on failure or cancellation.
func (d *Downloader) ConvertToH264AAC(
	ctx context.Context,
	download *Download,
	progressChan chan DownloadProgress,
) (newPath string, err error) {
	src := download.OutputPath
	if src == "" {
		return "", fmt.Errorf("download has no output path")
	}
	ffmpeg, err := resolveExecutable(d.ffmpegPath)
	if err != nil {
		return "", fmt.Errorf("invalid ffmpeg path: %w", err)
	}

	dir := filepath.Dir(src)
	base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	// Named by ID: two sources can share a basename.
	tmpPath := filepath.Join(dir, "."+download.ID+".convert.mp4.tmp")
	_ = os.Remove(tmpPath)

	progressFile := filepath.Join(os.TempDir(), fmt.Sprintf("goyt_convert_%s.txt", download.ID))
	media, err := d.ProbeMedia(src)
	if err != nil {
		return "", fmt.Errorf("probe source before convert: %w", err)
	}
	toneMap := false
	if media.HDR {
		filters, filterErr := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-filters").Output()
		toneMap = filterErr == nil && strings.Contains(string(filters), " zscale ") && strings.Contains(string(filters), " tonemap ")
		if !toneMap {
			log.Printf("[CONVERT] zscale or tonemap unavailable; converting HDR without tone mapping")
		}
	}
	monitorCtx, stopMonitor := context.WithCancel(ctx)
	var monitorWG sync.WaitGroup
	defer func() {
		stopMonitor()
		monitorWG.Wait()
		_ = os.Remove(progressFile)
	}()

	duration := d.probeDurationSeconds(src)
	monitorWG.Go(func() {
		d.monitorFFmpegProgress(monitorCtx, progressFile, progressChan, download.ID, duration, true)
	})

	args := d.buildConvertArgs(src, tmpPath, progressFile, media, toneMap, download.CompatibilityCap)
	// #nosec G204 - ffmpeg path is resolved and validated above; other args are internal.
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	setupProcessGroup(cmd, download.ID)

	if err := cmd.Run(); err != nil {
		_ = os.Remove(tmpPath)
		if ctx.Err() == context.Canceled {
			return "", context.Canceled
		}
		return "", fmt.Errorf("ffmpeg convert failed: %w", err)
	}

	finalPath := src
	if filepath.Ext(src) != ".mp4" {
		if finalPath, err = reserveOutputPath(dir, base); err != nil {
			_ = os.Remove(tmpPath)
			return "", err
		}
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		if finalPath != src {
			_ = os.Remove(finalPath)
		}
		return "", fmt.Errorf("failed to place converted file: %w", err)
	}
	if finalPath != src {
		if rmErr := os.Remove(src); rmErr != nil {
			log.Printf("[CONVERT] Could not remove original %s after convert: %v", src, rmErr)
		}
	}
	return finalPath, nil
}
