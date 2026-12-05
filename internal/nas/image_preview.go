package nas

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"
)

const imageInputLimit int64 = 32 << 20
const imageOutputLimit int64 = 32 << 20
const imagePreviewDimension = 2560

func imageDimensionsAllowed(width, height int64) bool {
	return width > 0 && height > 0 && width <= 16384 && height <= 16384 && width*height <= 64<<20
}

type imageOutput struct{ bytes.Buffer }

func (b *imageOutput) Write(p []byte) (int, error) {
	if int64(b.Len())+int64(len(p)) > imageOutputLimit {
		return 0, errors.New("image output exceeds limit")
	}
	return b.Buffer.Write(p)
}

func (s *Server) imagePreview(ctx context.Context, input io.Reader) ([]byte, error) {
	if !nativeImageAvailable {
		return nil, errors.New("system HEIF decoder unavailable")
	}
	select {
	case s.imageSlots <- struct{}{}:
		defer func() { <-s.imageSlots }()
	default:
		return nil, errors.New("another image preview is active; try again")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	stop := context.AfterFunc(s.jobContext, cancel)
	defer stop()
	executable, err := os.Executable()
	if err != nil {
		return nil, errors.New("image worker unavailable")
	}
	command := exec.CommandContext(ctx, executable, "--image-worker")
	command.Env = []string{"PATH=/usr/bin:/bin"}
	command.Stdin = io.LimitReader(input, imageInputLimit+1)
	output := &imageOutput{}
	command.Stdout = output
	// System decoder diagnostics can contain untrusted metadata. Never expose
	// or persist them; only the fixed error below is returned to the caller.
	command.Stderr = io.Discard
	if err := command.Run(); err != nil || ctx.Err() != nil {
		return nil, errors.New("HEIF preview failed or timed out")
	}
	config, err := png.DecodeConfig(bytes.NewReader(output.Bytes()))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > imagePreviewDimension || config.Height > imagePreviewDimension {
		return nil, errors.New("invalid image worker output")
	}
	return output.Bytes(), nil
}

func (s *Server) serveImagePreview(w http.ResponseWriter, r *http.Request, f *os.File, info os.FileInfo) {
	if info.Size() <= 0 || info.Size() > imageInputLimit {
		problem(w, 413, "image input exceeds preview limit")
		return
	}
	data, err := s.imagePreview(r.Context(), io.NewSectionReader(f, 0, info.Size()))
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, "image-preview.png", info.ModTime(), bytes.NewReader(data))
}
