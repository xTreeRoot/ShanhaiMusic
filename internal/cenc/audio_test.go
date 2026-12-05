package cenc

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/authored-cenc.m4a")
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestAuthoredAACAndInvalidContainers(t *testing.T) {
	input := fixture(t)
	key, _ := Key("00112233445566778899aabbccddeeff")
	before := append([]byte(nil), input...)
	clear, err := Decode(context.Background(), input, key)
	if err != nil || len(clear) != len(input) || !bytes.Equal(before, input) || bytes.Equal(clear, input) {
		t.Fatal("must decode new bytes, preserving original length/input", err)
	}
	if bytes.Contains(clear, []byte("enca")) || !bytes.Contains(clear, []byte("mp4a")) {
		t.Fatal("encrypted AAC description not restored")
	}
	for _, value := range []string{"", "00", strings.Repeat("z", 32)} {
		if _, err := Key(value); err != ErrInvalid {
			t.Fatal("bad key accepted")
		}
	}
	for _, length := range []int{0, 4, 16, len(input) - 1} {
		if _, err := Decode(context.Background(), input[:length], key); err != ErrInvalid {
			t.Fatal("truncated input accepted", length, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Decode(ctx, input, key); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation ignored", err)
	}
}

func TestAuthoredAACActuallyDecodesWithSystemTool(t *testing.T) {
	if os.Getenv("SHANHAI_TEST_FFMPEG") == "" {
		t.Skip("set explicit ffmpeg path to check actual decoding without downloads")
	}
	key, _ := Key("00112233445566778899aabbccddeeff")
	data, err := Decode(context.Background(), fixture(t), key)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "clear.m4a")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(os.Getenv("SHANHAI_TEST_FFMPEG"), "-v", "error", "-i", file, "-f", "s16le", "-acodec", "pcm_s16le", "-")
	var stderr bytes.Buffer
	command.Stderr = &stderr
	pcm, err := command.Output()
	if err != nil || len(pcm) < 12000 || stderr.Len() > 0 {
		t.Fatalf("actual AAC decoder: error=%v pcmBytes=%d stderr=%s", err, len(pcm), stderr.String())
	}
	t.Logf("authored0.15s AES-CTR AAC prepared without length change; actual FFmpeg PCM=%d bytes, exit0, stderr empty", len(pcm))
}

func word(n int, widths ...int) []byte {
	width := 4
	if len(widths) > 0 {
		width = widths[0]
	}
	b := make([]byte, width)
	for i := range b {
		b[width-i-1] = byte(n >> (i * 8))
	}
	return b
}
func join(data ...[]byte) []byte { return bytes.Join(data, nil) }
func makeBox(kind string, body ...[]byte) []byte {
	b := join(body...)
	return join(word(len(b)+8), []byte(kind), b)
}

func interleaved(ivSize int, co64 bool) ([]byte, []byte) {
	iv, _ := hex.DecodeString("f0f1f2f3f4f5f6f7f8f9fafbfcfdfeff")
	ciphertext, _ := hex.DecodeString("874d6191b620e3261bef6864990db6ce")
	if ivSize == 8 {
		// NIST vector above requires16 bytes; use the computed eight-byte-IV
		// vector from AES-CTR, including untouched interleaved clear prefixes.
		key, _ := Key("2b7e151628aed2a6abf7158809cf4f3c")
		plain, _ := hex.DecodeString("6bc1bee22e409f96e93d7e117393172a")
		block, _ := aes.NewCipher(key)
		copy(ciphertext, plain)
		cipher.NewCTR(block, append(append([]byte(nil), iv[:8]...), make([]byte, 8)...)).XORKeyStream(ciphertext, ciphertext)
	}
	text, prefix := []byte("keep text"), []byte{7, 8, 9}
	mdat := makeBox("mdat", text, ciphertext, text, prefix, ciphertext)
	stsz := makeBox("stsz", word(0), word(0), word(2), word(16), word(19))
	offsetWidth, kind := 4, "stco"
	if co64 {
		offsetWidth, kind = 8, "co64"
	}
	stco := makeBox(kind, word(0), word(2), word(8+len(text), offsetWidth), word(8+len(text)*2+16, offsetWidth))
	stsc := makeBox("stsc", word(0), word(1), word(1), word(1), word(1))
	senc := makeBox("senc", word(2), word(2), iv[:ivSize], word(1, 2), word(0, 2), word(16), iv[:ivSize], word(1, 2), word(3, 2), word(16))
	tenc := makeBox("tenc", word(0), []byte{0, 0, 1, byte(ivSize)}, make([]byte, 16))
	sinf := makeBox("sinf", makeBox("frma", []byte("mp4a")), makeBox("schm", word(0), []byte("cenc"), word(0)), makeBox("schi", tenc))
	stsd := makeBox("stsd", word(0), word(1), makeBox("enca", make([]byte, 28), sinf))
	stbl := makeBox("stbl", stsd, stsz, stco, stsc, senc)
	hdlr := makeBox("hdlr", word(0), word(0), []byte("soun"))
	track := makeBox("trak", makeBox("mdia", hdlr, makeBox("minf", stbl)))
	plain, _ := hex.DecodeString("6bc1bee22e409f96e93d7e117393172a")
	return join(mdat, makeBox("moov", track)), join(text, plain, text, prefix, plain)
}

func TestClearSubsamplesChunkMapsAndIVWidths(t *testing.T) {
	key, _ := Key("2b7e151628aed2a6abf7158809cf4f3c")
	for _, width := range []int{8, 16} {
		for _, co64 := range []bool{false, true} {
			input, expected := interleaved(width, co64)
			decoded, err := Decode(context.Background(), input, key)
			if err != nil || !bytes.Equal(decoded[8:8+len(expected)], expected) {
				t.Fatal("interleaved clear bytes/subsamples or IV/chunk width", width, co64, err)
			}
			binary.BigEndian.PutUint32(input, ^uint32(0))
			if _, err := Decode(context.Background(), input, key); err != ErrInvalid {
				t.Fatal("out of bounds box accepted")
			}
		}
	}
}

func FuzzDecodeBoundedUntrustedContainers(f *testing.F) {
	fixture, _ := os.ReadFile("testdata/authored-cenc.m4a")
	f.Add(fixture)
	f.Add([]byte("invalid"))
	key := make([]byte, 16)
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) > MaxBytes {
			t.Skip()
		}
		_, _ = Decode(context.Background(), input, key)
	})
}
