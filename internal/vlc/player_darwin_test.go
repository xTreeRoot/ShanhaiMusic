package vlc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mygo-music/internal/torrent"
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

func TestBTMediaStartsBeforeDownloadFinishesAndSeeks(t *testing.T) {
	if os.Getenv("SHANHAI_BT_STREAM_INTEGRATION") != "1" {
		t.Skip("requires the native transfer-test and packaged BT helper")
	}
	t.Run("audio", func(t *testing.T) { testBTStream(t, "") })
	if fixture := os.Getenv("SHANHAI_BT_VIDEO_FIXTURE"); fixture != "" {
		t.Run("video", func(t *testing.T) { testBTStream(t, fixture) })
	}
}

func testBTStream(t *testing.T, video string) {
	t.Helper()
	current, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(filepath.Join(current, "../..")); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(current)
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	t.Setenv("MB_BT_TEST_OFFLINE", "1")
	root := t.TempDir()
	args := []string{root, "--seed"}
	if video != "" {
		args = append(args, video)
	}
	seed := exec.CommandContext(ctx, ".build/bt-tests/transfer-test", args...)
	output, err := seed.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	input, err := seed.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = input.Close(); _ = seed.Wait() }()
	magnet, err := bufio.NewReader(output).ReadString('\n')
	if err != nil || !strings.HasPrefix(magnet, "magnet:?") {
		t.Fatalf("fixture magnet: %v", err)
	}
	client := torrent.New(filepath.Join(root, "client"))
	defer client.Close()
	type status struct {
		ID         string
		Size       int64
		Downloaded int64
		Files      []struct{ Index int }
	}
	request := func(fields map[string]any) status {
		t.Helper()
		query, _ := json.Marshal(fields)
		raw, err := client.Request(query)
		if err != nil {
			t.Fatal(err)
		}
		var value status
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	s := request(map[string]any{"action": "inspect", "magnet": strings.TrimSpace(magnet)})
	for deadline := time.Now().Add(12 * time.Second); len(s.Files) == 0 && time.Now().Before(deadline); {
		time.Sleep(100 * time.Millisecond)
		s = request(map[string]any{"action": "status", "id": s.ID})
	}
	if len(s.Files) != 1 || s.Downloaded != 0 {
		t.Fatalf("metadata-only fixture: %+v", s)
	}
	if _, err := client.OpenStream(s.ID, 1); err == nil {
		t.Fatal("unlisted file was accepted")
	}
	address, err := client.OpenStream(s.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := newWithOptions([]string{"--aout=dummy", "--vout=dummy", "--no-video-title-show"})
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	if err := engine.Open(address, nil, 0, false); err != nil {
		t.Fatal(err)
	}
	engine.Play(true)
	wait := func(at, timeout time.Duration) {
		t.Helper()
		for deadline := time.Now().Add(timeout); engine.Position() < at && time.Now().Before(deadline); {
			if engine.State() == 7 {
				t.Fatal("decoder failed")
			}
			time.Sleep(40 * time.Millisecond)
		}
		if engine.Position() < at {
			t.Fatalf("decoder did not reach %s: state %d, position %s", at, engine.State(), engine.Position())
		}
	}
	wait(200*time.Millisecond, 14*time.Second)
	s = request(map[string]any{"action": "status", "id": s.ID})
	if s.Downloaded == 0 || s.Downloaded >= s.Size {
		t.Fatalf("playback did not start with an incomplete download: %+v", s)
	}
	engine.Seek(15 * time.Second)
	wait(15200*time.Millisecond, 12*time.Second)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	req.Header.Set("Range", "bytes=-17")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusPartialContent || len(body) != 17 {
		t.Fatalf("tail range: status %d, %d bytes, %v", response.StatusCode, len(body), err)
	}
	name := "fixture.wav"
	if video != "" {
		name = "fixture.mp4"
	}
	seedBytes, err := os.ReadFile(filepath.Join(root, "seed", name))
	if err != nil || !bytes.Equal(body, seedBytes[len(seedBytes)-17:]) {
		t.Fatal("tail range did not match the verified seed bytes")
	}
}
