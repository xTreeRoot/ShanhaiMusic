package player

import (
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"mygo-music/internal/cenc"
	"mygo-music/internal/music"
	"mygo-music/internal/plugin"
)

func TestCENCAuthorizedAACDecodesAndSeeks(t *testing.T) {
	input, err := os.ReadFile("../cenc/testdata/cenc-aac.m4a")
	if err != nil {
		t.Fatal(err)
	}
	key, _ := hex.DecodeString("00112233445566778899aabbccddeeff")
	clear, err := cenc.Decode(input, key)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := openStream(downloaded(clear), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	var frames int
	var energy float64
	pcm := make([]float32, 4096)
	for {
		n, err := stream.Read(pcm)
		frames += n / 2
		for _, sample := range pcm[:n] {
			if math.IsNaN(float64(sample)) {
				t.Fatal("decoded invalid PCM")
			}
			energy += float64(sample * sample)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if frames < 6000 || energy < 1 {
		t.Fatalf("incomplete decoded audio: %d frames, energy %g", frames, energy)
	}
	if err := stream.SetPosition(int64(frames / 2)); err != nil {
		t.Fatal(err)
	}
	if n, err := stream.Read(pcm); n == 0 || (err != nil && err != io.EOF) {
		t.Fatalf("seek failed: %d, %v", n, err)
	}
}

// Explicit opt-in uses a current authorized source with isolated private data.
// Neither the session nor the media key is included in test output.
func TestAuthorizedPluginCENCAudio(t *testing.T) {
	directory, storage, id := os.Getenv("MB_CENC_PLUGIN"), os.Getenv("MB_CENC_STORAGE"), os.Getenv("MB_CENC_TRACK")
	if directory == "" || storage == "" || id == "" {
		t.Skip("requires an explicitly supplied authorized plugin and track")
	}
	data := t.TempDir()
	credentials, err := os.ReadFile(storage)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(directory, "plugin.json"))
	var identity struct {
		ID string `json:"id"`
	}
	if err != nil || json.Unmarshal(manifest, &identity) != nil || identity.ID == "" || filepath.Base(identity.ID) != identity.ID {
		t.Fatal(err)
	}
	partition := filepath.Join(data, identity.ID)
	if err := os.MkdirAll(partition, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(partition, "storage.json"), credentials, 0o600); err != nil {
		t.Fatal(err)
	}
	source, err := plugin.Load(directory, data)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	resource, err := source.Stream(id, "high")
	if err != nil {
		t.Fatal(err)
	}
	path, local := music.PathOf(resource.URL)
	if !local || resource.Type != "m4a" || len(resource.Headers) != 0 {
		t.Fatal("authorized source did not prepare local AAC")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := openStream(opened(file, resource.Size), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	duration := float64(stream.Len()) / float64(stream.SampleRate())
	if duration < 200 {
		t.Fatalf("authorized track is too short: %.3fs", duration)
	}
	if err := stream.SetPosition(stream.Len() - 5*int64(stream.SampleRate())); err != nil {
		t.Fatal(err)
	}
	pcm := make([]float32, 4096)
	var count int
	var energy float64
	for {
		n, err := stream.Read(pcm)
		count += n
		for _, sample := range pcm[:n] {
			energy += float64(sample * sample)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if count < 100_000 || energy < 1 {
		t.Fatalf("track ending did not decode: samples=%d, energy=%g", count, energy)
	}
	t.Logf("authorized AAC: %.3fs, native seek and final 5s decoded (%d samples)", duration, count)
}
