package media

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEncryptDecryptKeyCipher(t *testing.T) {
	_, rawKey, _, err := generateHLSKey()
	if err != nil {
		t.Fatalf("generateHLSKey: %v", err)
	}
	cipherText, err := EncryptKeyCipher("test-master-secret", rawKey)
	if err != nil {
		t.Fatalf("EncryptKeyCipher: %v", err)
	}
	decrypted, err := DecryptKeyCipher("test-master-secret", cipherText)
	if err != nil {
		t.Fatalf("DecryptKeyCipher: %v", err)
	}
	if string(decrypted) != string(rawKey) {
		t.Fatal("decrypted key does not match original key")
	}
}

func TestRealFFmpegTranscodeHLSWithAES128AndSprite(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed in PATH")
	}

	tmpDir := t.TempDir()
	sampleMP4 := filepath.Join(tmpDir, "sample.mp4")

	// Synthesize a real 3-second H.264 + AAC test video using local FFmpeg
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	genCmd := exec.CommandContext(ctx, "ffmpeg",
		"-y",
		"-f", "lavfi", "-i", "testsrc=duration=3:size=320x180:rate=24",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-shortest",
		sampleMP4,
	)
	if out, err := genCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to generate synthetic test mp4: %v\n%s", err, string(out))
	}

	keyID, rawKey, ivHex, err := generateHLSKey()
	if err != nil {
		t.Fatalf("generateHLSKey: %v", err)
	}

	tr := NewTranscoder("ffmpeg", "ffprobe", "none")
	outDir := filepath.Join(tmpDir, "hls_out")
	res, err := tr.Transcode(ctx, sampleMP4, outDir, TranscodeOptions{
		Preset:         "auto_remux",
		EncryptHLS:     true,
		KeyURI:         "__OPENVOD_KEY__/" + keyID,
		KeyRaw:         rawKey,
		IVHex:          ivHex,
		GeneratePoster: true,
		GenerateSprite: true,
	})
	if err != nil {
		t.Fatalf("Transcode failed: %v", err)
	}

	if res.Probe.VideoCodec != "h264" || res.Probe.DurationSec < 2 {
		t.Fatalf("unexpected probe result: %+v", res.Probe)
	}

	m3u8Bytes, err := os.ReadFile(res.MasterM3U8Path)
	if err != nil {
		t.Fatalf("read master.m3u8: %v", err)
	}
	m3u8 := string(m3u8Bytes)
	if !strings.Contains(m3u8, "#EXT-X-KEY:METHOD=AES-128") || !strings.Contains(m3u8, "__OPENVOD_KEY__/"+keyID) {
		t.Fatalf("expected AES-128 EXT-X-KEY in master.m3u8, got:\n%s", m3u8)
	}

	for _, p := range []string{res.PosterPath, res.SpriteImgPath, res.SpriteVTTPath} {
		info, err := os.Stat(p)
		if err != nil || info.Size() == 0 {
			t.Fatalf("expected generated artifact %q to exist and be non-empty: %v", p, err)
		}
	}

	vttBytes, _ := os.ReadFile(res.SpriteVTTPath)
	if !strings.Contains(string(vttBytes), "WEBVTT") || !strings.Contains(string(vttBytes), "#xywh=") {
		t.Fatalf("invalid sprite.vtt content:\n%s", string(vttBytes))
	}

	// Test multi-variant ABR ladder + real-time progress reporting
	abrDir := filepath.Join(tmpDir, "abr_out")
	progressCalls := 0
	abrOut, err := tr.Transcode(ctx, sampleMP4, abrDir, TranscodeOptions{
		Preset:     "abr_multi",
		EncryptHLS: true,
		KeyURI:     "__OPENVOD_KEY__/" + keyID,
		KeyRaw:     rawKey,
		IVHex:      ivHex,
		OnProgress: func(pct int) { progressCalls++ },
	})
	if err != nil {
		t.Fatalf("ABR Transcode failed: %v", err)
	}
	if len(abrOut.Renditions) < 2 {
		t.Fatalf("expected >=2 ABR renditions, got %+v", abrOut.Renditions)
	}
	if progressCalls == 0 {
		t.Fatal("expected FFmpeg progress callback to fire")
	}
	masterBytes, _ := os.ReadFile(abrOut.MasterM3U8Path)
	if !strings.Contains(string(masterBytes), "#EXT-X-STREAM-INF:") {
		t.Fatalf("expected master ABR playlist, got:\n%s", string(masterBytes))
	}
}

func TestConvertSRTToWebVTT(t *testing.T) {
	srt := "1\n00:00:01,500 --> 00:00:04,200\n你好 OpenVOD\n"
	vtt := ConvertSRTToWebVTT(srt)
	if !strings.HasPrefix(vtt, "WEBVTT") || !strings.Contains(vtt, "00:00:01.500 --> 00:00:04.200") {
		t.Fatalf("unexpected WebVTT output:\n%s", vtt)
	}
}
