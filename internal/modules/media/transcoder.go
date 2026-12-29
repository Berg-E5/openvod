package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type ProbeResult struct {
	VideoCodec  string
	AudioCodec  string
	Width       int
	Height      int
	DurationSec int
}

type RenditionInfo struct {
	Label       string `json:"label"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	BitrateKbps int    `json:"bitrate_kbps"`
	Playlist    string `json:"playlist"`
}

type TranscodeOptions struct {
	Preset         string // auto_remux | abr_multi | abr_720p | abr_1080p
	EncryptHLS     bool
	KeyURI         string
	KeyRaw         []byte
	IVHex          string
	GenerateSprite bool
	GeneratePoster bool
	OnProgress     func(pct int)
}

type TranscodeOutput struct {
	Probe          *ProbeResult
	MasterM3U8Path string
	Renditions     []RenditionInfo
	PosterPath     string
	SpriteImgPath  string
	SpriteVTTPath  string
}

type Transcoder struct {
	FFmpegBin  string
	FFprobeBin string
	HWAccel    string // none | nvenc | qsv | vaapi
}

func NewTranscoder(ffmpegBin, ffprobeBin, hwAccel string) *Transcoder {
	if ffmpegBin == "" {
		ffmpegBin = "ffmpeg"
	}
	if ffprobeBin == "" {
		ffprobeBin = "ffprobe"
	}
	return &Transcoder{
		FFmpegBin:  ffmpegBin,
		FFprobeBin: ffprobeBin,
		HWAccel:    hwAccel,
	}
}

type ffprobeOutput struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		CodecName string `json:"codec_name"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func (t *Transcoder) Probe(ctx context.Context, inputPath string) (*ProbeResult, error) {
	cmd := exec.CommandContext(ctx, t.FFprobeBin,
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		inputPath,
	)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffprobe failed: %w", err)
	}

	var parsed ffprobeOutput
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		return nil, fmt.Errorf("parse ffprobe json: %w", err)
	}

	res := &ProbeResult{}
	for _, s := range parsed.Streams {
		switch s.CodecType {
		case "video":
			if res.VideoCodec == "" {
				res.VideoCodec = s.CodecName
				res.Width = s.Width
				res.Height = s.Height
			}
		case "audio":
			if res.AudioCodec == "" {
				res.AudioCodec = s.CodecName
			}
		}
	}
	if dur, err := strconv.ParseFloat(parsed.Format.Duration, 64); err == nil {
		res.DurationSec = int(math.Round(dur))
	}
	return res, nil
}

func (p *ProbeResult) CanInstantRemux() bool {
	return strings.EqualFold(p.VideoCodec, "h264") && (p.AudioCodec == "" || strings.EqualFold(p.AudioCodec, "aac"))
}

// Transcode packages inputPath into single-variant or multi-bitrate ABR HLS,
// with optional AES-128 encryption, real-time progress reporting, poster, and sprite WebVTT.
func (t *Transcoder) Transcode(ctx context.Context, inputPath, outputDir string, opts TranscodeOptions) (*TranscodeOutput, error) {
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return nil, err
	}

	probe, err := t.Probe(ctx, inputPath)
	if err != nil {
		return nil, err
	}

	var keyInfoPath, keyBinPath string
	if opts.EncryptHLS && len(opts.KeyRaw) == 16 {
		keyBinPath = filepath.Join(outputDir, ".enc.key")
		keyInfoPath = filepath.Join(outputDir, ".enc.keyinfo")
		if err := os.WriteFile(keyBinPath, opts.KeyRaw, 0o600); err != nil {
			return nil, fmt.Errorf("write hls key file: %w", err)
		}
		keyURI := opts.KeyURI
		if keyURI == "" {
			keyURI = "enc.key"
		}
		keyInfoBody := fmt.Sprintf("%s\n%s\n%s\n", keyURI, filepath.ToSlash(keyBinPath), opts.IVHex)
		if err := os.WriteFile(keyInfoPath, []byte(keyInfoBody), 0o600); err != nil {
			return nil, fmt.Errorf("write hls keyinfo file: %w", err)
		}
		defer func() {
			_ = os.Remove(keyBinPath)
			_ = os.Remove(keyInfoPath)
		}()
	}

	preset := opts.Preset
	if preset == "" {
		preset = "auto_remux"
	}

	playlistPath := filepath.Join(outputDir, "master.m3u8")
	var renditions []RenditionInfo

	if preset == "abr_multi" || preset == "abr_1080p" {
		// True multi-variant ABR ladder (never upscale beyond source height)
		ladder := buildABRLadder(probe.Width, probe.Height)
		var masterBuf strings.Builder
		masterBuf.WriteString("#EXTM3U\n#EXT-X-VERSION:3\n")

		for idx, r := range ladder {
			varDir := filepath.Join(outputDir, r.Label)
			if err := os.MkdirAll(varDir, 0o755); err != nil {
				return nil, err
			}
			varPlaylist := filepath.Join(varDir, "index.m3u8")
			segPattern := filepath.Join(varDir, "seg_%05d.ts")

			args := []string{
				"-y", "-i", inputPath,
				"-c:v", t.videoEncoder(), "-preset", "veryfast",
				"-vf", fmt.Sprintf("scale=-2:%d", r.Height),
				"-b:v", fmt.Sprintf("%dk", r.BitrateKbps),
				"-maxrate", fmt.Sprintf("%dk", int(float64(r.BitrateKbps)*1.2)),
				"-bufsize", fmt.Sprintf("%dk", r.BitrateKbps*2),
				"-c:a", "aac", "-b:a", "128k",
				"-f", "hls", "-hls_time", "6", "-hls_playlist_type", "vod",
				"-hls_segment_filename", segPattern,
			}
			if keyInfoPath != "" {
				args = append(args, "-hls_key_info_file", keyInfoPath)
			}
			args = append(args, varPlaylist)

			stepBase := (idx * 90) / len(ladder)
			stepSpan := 90 / len(ladder)
			if err := t.runFFmpegWithProgress(ctx, args, probe.DurationSec, func(localPct int) {
				if opts.OnProgress != nil {
					opts.OnProgress(stepBase + (localPct*stepSpan)/100)
				}
			}); err != nil {
				return nil, fmt.Errorf("ffmpeg abr %s failed: %w", r.Label, err)
			}

			r.Playlist = r.Label + "/index.m3u8"
			renditions = append(renditions, r)
			masterBuf.WriteString(fmt.Sprintf("#EXT-X-STREAM-INF:BANDWIDTH=%d,RESOLUTION=%dx%d,NAME=%q\n%s\n",
				(r.BitrateKbps+128)*1000, r.Width, r.Height, r.Label, r.Playlist))
		}

		if err := os.WriteFile(playlistPath, []byte(masterBuf.String()), 0o644); err != nil {
			return nil, err
		}
	} else {
		// Single-variant instant remux or single-target transcode
		segmentPattern := filepath.Join(outputDir, "seg_%05d.ts")
		args := []string{"-y", "-i", inputPath}

		if preset == "auto_remux" && probe.CanInstantRemux() {
			args = append(args, "-c", "copy")
		} else {
			args = append(args, "-c:v", t.videoEncoder(), "-preset", "veryfast", "-crf", "22")
			if preset == "abr_720p" && probe.Height > 720 {
				args = append(args, "-vf", "scale=-2:720")
			}
			args = append(args, "-c:a", "aac", "-b:a", "128k")
		}
		args = append(args,
			"-f", "hls", "-hls_time", "6", "-hls_playlist_type", "vod",
			"-hls_segment_filename", segmentPattern,
		)
		if keyInfoPath != "" {
			args = append(args, "-hls_key_info_file", keyInfoPath)
		}
		args = append(args, playlistPath)

		if err := t.runFFmpegWithProgress(ctx, args, probe.DurationSec, func(pct int) {
			if opts.OnProgress != nil {
				opts.OnProgress((pct * 90) / 100)
			}
		}); err != nil {
			return nil, fmt.Errorf("ffmpeg hls failed: %w", err)
		}
		renditions = []RenditionInfo{{
			Label:    fmt.Sprintf("%dp", probe.Height),
			Width:    probe.Width,
			Height:   probe.Height,
			Playlist: "master.m3u8",
		}}
	}

	out := &TranscodeOutput{
		Probe:          probe,
		MasterM3U8Path: playlistPath,
		Renditions:     renditions,
	}

	if opts.GeneratePoster {
		posterPath := filepath.Join(outputDir, "poster.jpg")
		seekSec := "1"
		if probe.DurationSec > 10 {
			seekSec = strconv.Itoa(probe.DurationSec / 5)
		}
		pCmd := exec.CommandContext(ctx, t.FFmpegBin, "-y", "-ss", seekSec, "-i", inputPath, "-vframes", "1", "-q:v", "3", posterPath)
		if err := pCmd.Run(); err == nil {
			out.PosterPath = posterPath
		}
	}

	if opts.GenerateSprite {
		if imgPath, vttPath, err := t.generateSpriteSheet(ctx, inputPath, outputDir, probe.DurationSec); err == nil {
			out.SpriteImgPath = imgPath
			out.SpriteVTTPath = vttPath
		}
	}

	if opts.OnProgress != nil {
		opts.OnProgress(100)
	}
	return out, nil
}

func (t *Transcoder) videoEncoder() string {
	switch t.HWAccel {
	case "nvenc":
		return "h264_nvenc"
	case "qsv":
		return "h264_qsv"
	case "vaapi":
		return "h264_vaapi"
	default:
		return "libx264"
	}
}

func buildABRLadder(srcW, srcH int) []RenditionInfo {
	if srcH <= 0 {
		srcH = 720
	}
	if srcW <= 0 {
		srcW = 1280
	}
	aspect := float64(srcW) / float64(srcH)
	calcW := func(h int) int {
		w := int(math.Round(float64(h) * aspect))
		if w%2 != 0 {
			w++
		}
		if w < 160 {
			w = 160
		}
		return w
	}

	candidates := []RenditionInfo{
		{Label: "1080p", Width: calcW(1080), Height: 1080, BitrateKbps: 4200},
		{Label: "720p", Width: calcW(720), Height: 720, BitrateKbps: 2200},
		{Label: "480p", Width: calcW(480), Height: 480, BitrateKbps: 1000},
	}
	var ladder []RenditionInfo
	for _, c := range candidates {
		if srcH >= c.Height {
			ladder = append(ladder, c)
		}
	}
	// For smaller source clips (e.g. 360p or synthetic test videos), emit high/low pair
	if len(ladder) == 0 {
		lowH := srcH / 2
		if lowH%2 != 0 {
			lowH--
		}
		if lowH < 90 {
			lowH = srcH
		}
		ladder = append(ladder, RenditionInfo{
			Label: fmt.Sprintf("%dp", srcH), Width: calcW(srcH), Height: srcH, BitrateKbps: 900,
		})
		if lowH < srcH {
			ladder = append(ladder, RenditionInfo{
				Label: fmt.Sprintf("%dp", lowH), Width: calcW(lowH), Height: lowH, BitrateKbps: 450,
			})
		}
	}
	return ladder
}

func (t *Transcoder) runFFmpegWithProgress(ctx context.Context, args []string, durationSec int, onPct func(int)) error {
	fullArgs := append([]string{"-nostats", "-progress", "pipe:1"}, args...)
	cmd := exec.CommandContext(ctx, t.FFmpegBin, fullArgs...)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return err
	}

	totalUs := int64(durationSec) * 1_000_000
	lastPct := -1
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "out_time_us=") && totalUs > 0 {
			if us, err := strconv.ParseInt(strings.TrimPrefix(line, "out_time_us="), 10, 64); err == nil {
				pct := int((us * 100) / totalUs)
				if pct > 99 {
					pct = 99
				}
				if pct >= 0 && pct != lastPct {
					lastPct = pct
					if onPct != nil {
						onPct(pct)
					}
				}
			}
		}
	}

	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%w: %s", err, stderr.String())
	}
	if onPct != nil {
		onPct(100)
	}
	return nil
}

func (t *Transcoder) generateSpriteSheet(ctx context.Context, inputPath, outputDir string, durationSec int) (string, string, error) {
	if durationSec <= 0 {
		durationSec = 10
	}
	cols, rows := 5, 5
	maxFrames := cols * rows
	step := durationSec / maxFrames
	if step < 1 {
		step = 1
	}

	const thumbW, thumbH = 160, 90
	spriteImg := filepath.Join(outputDir, "sprite.jpg")
	filter := fmt.Sprintf("fps=1/%d,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,tile=%dx%d",
		step, thumbW, thumbH, thumbW, thumbH, cols, rows)

	cmd := exec.CommandContext(ctx, t.FFmpegBin, "-y", "-i", inputPath, "-vf", filter, "-frames:v", "1", "-q:v", "5", spriteImg)
	if err := cmd.Run(); err != nil {
		return "", "", err
	}

	var vtt strings.Builder
	vtt.WriteString("WEBVTT\n\n")
	frameIdx := 0
	for sec := 0; sec < durationSec && frameIdx < maxFrames; sec += step {
		end := sec + step
		if end > durationSec {
			end = durationSec
		}
		x := (frameIdx % cols) * thumbW
		y := (frameIdx / cols) * thumbH
		vtt.WriteString(fmt.Sprintf("%s --> %s\n", formatVTTTime(sec), formatVTTTime(end)))
		vtt.WriteString(fmt.Sprintf("sprite.jpg#xywh=%d,%d,%d,%d\n\n", x, y, thumbW, thumbH))
		frameIdx++
	}

	spriteVTT := filepath.Join(outputDir, "sprite.vtt")
	if err := os.WriteFile(spriteVTT, []byte(vtt.String()), 0o644); err != nil {
		return "", "", err
	}
	return spriteImg, spriteVTT, nil
}

func formatVTTTime(sec int) string {
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	return fmt.Sprintf("%02d:%02d:%02d.000", h, m, s)
}

func (t *Transcoder) TranscodeToHLS(ctx context.Context, inputPath, outputDir, preset, _ string) (string, error) {
	out, err := t.Transcode(ctx, inputPath, outputDir, TranscodeOptions{
		Preset:         preset,
		GeneratePoster: true,
		GenerateSprite: true,
	})
	if err != nil {
		return "", err
	}
	return out.MasterM3U8Path, nil
}
