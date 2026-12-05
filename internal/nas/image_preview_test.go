package nas

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Exercise exactly the production self-exec worker protocol in Go HTTP tests.
// No substitute encoder or pre-rendered output is injected.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "--image-worker" {
		if RunImageWorker(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestResourceHEIFNativePrimaryAndOrientation(t *testing.T) {
	if !nativeImageAvailable {
		t.Skip("OS-provided HEIF decoder not available")
	}
	for _, tc := range []struct {
		file string
		w, h int
		// Clockwise orientation6: blue/red/yellow/green, not the encoded order.
		colors []color.RGBA
	}{
		{"resource-photo.heic", 320, 180, []color.RGBA{{224, 48, 64, 255}, {64, 176, 80, 255}, {48, 88, 192, 255}, {224, 186, 64, 255}}},
		{"resource-photo-oriented.heic", 180, 320, []color.RGBA{{48, 88, 192, 255}, {224, 48, 64, 255}, {224, 186, 64, 255}, {64, 176, 80, 255}}},
		{"resource-photo-large.heic", 2560, 1280, []color.RGBA{{224, 48, 64, 255}, {64, 176, 80, 255}, {48, 88, 192, 255}, {224, 186, 64, 255}}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			raw, e := os.ReadFile("testdata/" + tc.file)
			if e != nil {
				t.Fatal(e)
			}
			s := testServer(t, "")
			out, e := s.imagePreview(context.Background(), bytes.NewReader(raw))
			if e != nil {
				t.Fatal(e)
			}
			picture, e := png.Decode(bytes.NewReader(out))
			if e != nil || picture.Bounds().Dx() != tc.w || picture.Bounds().Dy() != tc.h {
				t.Fatal("native dimensions/orientation", picture, e)
			}
			for i, point := range []image.Point{{tc.w / 4, tc.h / 4}, {3 * tc.w / 4, tc.h / 4}, {tc.w / 4, 3 * tc.h / 4}, {3 * tc.w / 4, 3 * tc.h / 4}} {
				got := color.RGBAModel.Convert(picture.At(point.X, point.Y)).(color.RGBA)
				want := tc.colors[i]
				for channel, values := range [][]uint8{{got.R, want.R}, {got.G, want.G}, {got.B, want.B}} {
					delta := int(values[0]) - int(values[1])
					if delta < -20 || delta > 20 {
						t.Fatalf("quadrant%d channel%d actual%v expected%v", i, channel, got, want)
					}
				}
			}
			t.Logf("actual self-exec ImageIO primary PNG %dx%d; quadrant colors/orientation within20; input%dB output%dB", tc.w, tc.h, len(raw), len(out))
		})
	}
}

func TestResourceHEIFHTTPAuthorityAttachmentRangeAndRevocation(t *testing.T) {
	if !nativeImageAvailable {
		t.Skip("OS-provided HEIF decoder not available")
	}
	s := testServer(t, "")
	installResourceFileFixture(t, s, "alice")
	file := prepareOwnedResourceFile(t, s, 23)
	if file["preview"] != "heif" {
		t.Fatal(file)
	}
	base := strings.TrimPrefix(file["url"].(string), "./")
	original, _ := os.ReadFile("testdata/resource-photo.heic")
	attachment := request(t, s, "alice", "GET", base, nil)
	if attachment.Code != 200 || !bytes.Equal(attachment.Body.Bytes(), original) || !strings.Contains(attachment.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("original HEIF attachment changed", attachment.Code)
	}
	preview := request(t, s, "alice", "GET", base+"/image", nil)
	if preview.Code != 200 || preview.Header().Get("Content-Type") != "image/png" || preview.Header().Get("Content-Disposition") != "" {
		t.Fatal(preview.Code, preview.Body.String())
	}
	if _, e := png.Decode(bytes.NewReader(preview.Body.Bytes())); e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("GET", "http://nas.test/apps/shanhai/"+base+"/image", nil)
	r.RemoteAddr = "127.0.0.1:3333"
	r.Header.Set("X-NAS-App-Token", testToken)
	r.Header.Set("X-NAS-User", "alice")
	r.Header.Set("Range", "bytes=10-29")
	out := httptest.NewRecorder()
	s.ServeHTTP(out, r)
	if out.Code != 206 || !bytes.Equal(out.Body.Bytes(), preview.Body.Bytes()[10:30]) {
		t.Fatal("converted range", out.Code)
	}
	for _, suffix := range []string{"", "/image"} {
		if request(t, s, "bob", "GET", base+suffix, nil).Code != 404 || request(t, s, "", "GET", base+suffix, nil).Code != 401 {
			t.Fatal("cross user or anonymous photo access")
		}
	}
	for _, index := range []int{25, 26} {
		bad := prepareOwnedResourceFile(t, s, index)
		response := request(t, s, "alice", "GET", strings.TrimPrefix(bad["url"].(string), "./")+"/image", nil)
		if response.Code != 422 || !strings.Contains(response.Body.String(), "HEIF preview failed") || strings.Contains(response.Body.String(), s.cfg.DataDir) {
			t.Fatal("bad/disguised image must return a fixed error", response.Code, response.Body.String())
		}
	}
	u, _ := s.user("alice")
	photo, err := os.OpenFile(filepath.Join(u.dir, "plugin-data/resource-files/torrent/downloads/photo.heic"), os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	err = photo.Truncate(imageInputLimit + 1)
	photo.Close()
	if err != nil {
		t.Fatal(err)
	}
	oversized := prepareOwnedResourceFile(t, s, 23)
	if oversized["preview"] != "" || request(t, s, "alice", "GET", strings.TrimPrefix(oversized["url"].(string), "./")+"/image", nil).Code != 413 {
		t.Fatal("oversized photo must have no preview or decoder allocation")
	}
	unpack[map[string]any](t, request(t, s, "alice", "POST", "api/plugins", map[string]any{"operation": "enabled", "id": "resource-files", "enabled": false}))
	if request(t, s, "alice", "GET", base+"/image", nil).Code != 403 {
		t.Fatal("disabled source photo still accessible")
	}
	t.Log("real ZIP/JS file authority: original bytes preserved, rendered PNG200/Range206, subject404/anon401, malformed or false-type422, disable403")
}

func TestResourceHEIFCancelRunningWorker(t *testing.T) {
	if !nativeImageAvailable {
		t.Skip("OS-provided HEIF decoder not available")
	}
	s := testServer(t, "")
	input, feed := io.Pipe()
	defer input.Close()
	defer feed.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := s.imagePreview(ctx, input); done <- e }()
	pid := 0
	for limit := time.Now().Add(3 * time.Second); time.Now().Before(limit) && pid == 0; {
		processes, e := exec.Command("/bin/ps", "-axo", "pid=,ppid=,command=").Output()
		if e != nil {
			t.Fatal(e)
		}
		for _, line := range strings.Split(string(processes), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 4 && fields[1] == strconv.Itoa(os.Getpid()) && fields[len(fields)-1] == "--image-worker" {
				pid, _ = strconv.Atoi(fields[0])
			}
		}
		if pid == 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}
	if pid == 0 {
		cancel()
		feed.Close()
		t.Fatal("self-exec worker never became live")
	}
	cancel()
	feed.Close()
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("canceled worker published a result")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled worker did not exit")
	}
	if result := exec.Command("/bin/ps", "-p", strconv.Itoa(pid), "-o", "pid=").Run(); result == nil {
		t.Fatal("worker survived cancellation", pid)
	}
	if len(s.imageSlots) != 0 {
		t.Fatal("worker slot survived cancellation")
	}
	t.Log("observed live self-exec PID", pid, "then cancel -> process absent and slot released")
}

func TestResourceHEIFBoundsCancellationAndCapacity(t *testing.T) {
	for _, dimensions := range [][2]int64{{0, 1}, {-1, 1}, {1 << 40, 1 << 40}, {16385, 1}, {16384, 16384}} {
		if imageDimensionsAllowed(dimensions[0], dimensions[1]) {
			t.Fatal("unsafe dimensions accepted", dimensions)
		}
	}
	if !imageDimensionsAllowed(8000, 6000) {
		t.Fatal("normal48Mpixel source must be allowed for bounded downsampling")
	}
	b := &imageOutput{}
	if n, e := b.Write(make([]byte, imageOutputLimit+1)); e == nil || n != 0 || b.Len() != 0 {
		t.Fatal("oversized output must not enter the buffer")
	}
	if !nativeImageAvailable {
		return
	}
	s := testServer(t, "")
	s.imageSlots <- struct{}{}
	if _, e := s.imagePreview(context.Background(), bytes.NewReader(nil)); e == nil {
		t.Fatal("second decoder must not start")
	}
	<-s.imageSlots
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := s.imagePreview(ctx, bytes.NewReader([]byte("bad"))); e == nil {
		t.Fatal("canceled decoder published data")
	}
	if len(s.imageSlots) != 0 {
		t.Fatal("decoder slot leaked")
	}
	var dst bytes.Buffer
	if RunImageWorker(io.LimitReader(zeroReader{}, imageInputLimit+1), &dst) == nil || dst.Len() != 0 {
		t.Fatal("oversized worker input accepted")
	}
	t.Log("source dimensions/overflow/output size, one decoder capacity, context cancellation and oversized stdin rejected")
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func TestResourceHEIFTransactionProbe(t *testing.T) {
	preview, _, _ := resourceFileFormat("authored.heic")
	fmt.Println("HEIF_PREVIEW=" + fmt.Sprint(preview == "heif"))
}
