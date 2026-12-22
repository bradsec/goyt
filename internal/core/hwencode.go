package core

import (
	"context"
	"log"
	"os/exec"
	"path/filepath"
	"time"
)

// h264Encoder holds the ffmpeg arguments one H.264 encoder needs. Quality and
// pixel format options differ between encoders, and ffmpeg ignores or rejects
// the wrong ones, so they are never shared.
type h264Encoder struct {
	name   string
	input  []string // before -i
	filter string   // appended to the -vf chain
	output []string // after -c:v
}

var softwareEncoder = h264Encoder{
	name:   "libx264",
	output: []string{"-c:v", "libx264", "-crf", "23", "-preset", "fast", "-profile:v", "main", "-pix_fmt", "yuv420p"},
}

// renderNodeGlob matches the GPUs VAAPI can use. The number depends on driver
// load order, so none can be assumed. Tests replace it.
var renderNodeGlob = "/dev/dri/renderD*"

// hardwareEncoders lists the candidates in order of preference. None asks for
// GPU decoding (-hwaccel): the filters need frames in system memory anyway, and
// ffmpeg aborts on AV1 sources when the GPU can encode H.264 but not decode AV1.
func hardwareEncoders() []h264Encoder {
	encoders := []h264Encoder{
		{
			name:   "h264_nvenc",
			output: []string{"-c:v", "h264_nvenc", "-preset", "p4", "-rc", "vbr", "-cq", "23", "-b:v", "0", "-profile:v", "main", "-pix_fmt", "yuv420p"},
		},
		{
			name:   "h264_qsv",
			output: []string{"-c:v", "h264_qsv", "-global_quality", "23", "-preset", "fast", "-profile:v", "main", "-pix_fmt", "nv12"},
		},
	}
	nodes, _ := filepath.Glob(renderNodeGlob) // only a malformed pattern errors
	for _, node := range nodes {
		encoders = append(encoders, h264Encoder{
			name:  "h264_vaapi (" + node + ")",
			input: []string{"-vaapi_device", node},
			// VAAPI encodes GPU surfaces only; the filters before this run in
			// system memory.
			filter: ",format=nv12,hwupload",
			output: []string{"-c:v", "h264_vaapi", "-rc_mode", "CQP", "-qp", "23", "-profile:v", "main"},
		})
	}
	return encoders
}

// selectEncoder returns the first hardware encoder that works, or libx264.
// ffmpeg lists every encoder it was built with, whether or not the GPU and
// driver exist, so each candidate has to encode a frame.
func (d *Downloader) selectEncoder(ctx context.Context, ffmpeg string) h264Encoder {
	if !d.enableHardwareAccel {
		return softwareEncoder
	}
	for _, encoder := range hardwareEncoders() {
		if encoderWorks(ctx, ffmpeg, encoder) {
			log.Printf("[CONVERT] Using hardware encoder %s", encoder.name)
			return encoder
		}
	}
	log.Printf("[CONVERT] No working hardware encoder found, using %s", softwareEncoder.name)
	return softwareEncoder
}

func encoderWorks(ctx context.Context, ffmpeg string, encoder h264Encoder) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	args := []string{"-hide_banner", "-nostdin", "-loglevel", "error"}
	args = append(args, encoder.input...)
	args = append(args, "-f", "lavfi", "-i", "color=size=320x240:rate=25", "-frames:v", "1", "-vf", "scale=320:240"+encoder.filter)
	args = append(args, encoder.output...)
	args = append(args, "-f", "null", "-")
	// #nosec G204 - the caller validates ffmpeg; the arguments are fixed.
	return exec.CommandContext(ctx, ffmpeg, args...).Run() == nil
}
