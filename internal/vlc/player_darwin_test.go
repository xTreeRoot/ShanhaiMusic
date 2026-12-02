package vlc

import (
	"encoding/binary"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// CI decodes a real PCM fixture through the shipped libVLC ABI and plugins.
// It is explicitly opt-in so local verification can honor the user's no-test request.
func TestPinnedVLCDecodesAndSeeks(t *testing.T) {
	if os.Getenv("SHANHAI_VLC_INTEGRATION") != "1" {
		t.Skip("native integration runs in GitHub CI")
	}
	current, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir(filepath.Join(current, "../..")); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(current)
	// Keep the fixture longer than VLC's initial clock/buffer window. A one-second
	// file can finish before libVLC publishes its first time update on a CI runner.
	data := make([]byte, 44+48000*2*8)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], 48000)
	binary.LittleEndian.PutUint32(data[28:], 96000)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(len(data)-44))
	path := filepath.Join(t.TempDir(), "fixture.wav")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	engine, err := newWithOptions([]string{"--aout=dummy", "--vout=dummy", "--no-video-title-show"})
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	if err = engine.Open((&url.URL{Scheme: "file", Path: path}).String(), nil, 0, false); err != nil {
		t.Fatal(err)
	}
	engine.Play(true)
	deadline := time.Now().Add(8 * time.Second)
	for engine.Position() < 150*time.Millisecond && time.Now().Before(deadline) {
		if engine.State() == 7 {
			t.Fatal("decoder failed")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if engine.Position() < 150*time.Millisecond {
		t.Fatalf("no decoded progress; state=%d", engine.State())
	}
	engine.Play(false)
	if duration := engine.Duration(); duration < 7900*time.Millisecond || duration > 8100*time.Millisecond {
		t.Fatalf("duration=%s", duration)
	}
	tracks := engine.Tracks(false)
	if len(tracks) == 0 {
		t.Fatal("no audio tracks through native track-description ABI")
	}
	engine.SelectTrack(false, tracks[len(tracks)-1].ID)
	engine.Seek(4 * time.Second)
	if err = engine.Rate(1.5); err != nil {
		t.Fatal(err)
	}
	engine.Play(true)
	deadline = time.Now().Add(3 * time.Second)
	for engine.Position() < 4050*time.Millisecond && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if engine.Position() < 4050*time.Millisecond {
		t.Fatal("seek did not reach the decoder")
	}
}
