package cenc

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"os"
	"testing"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/cenc-aac.m4a")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDecodeSyntheticAACAndRejectMalformed(t *testing.T) {
	input := fixture(t)
	key, _ := hex.DecodeString("00112233445566778899aabbccddeeff")
	clear, err := Decode(input, key)
	if err != nil || len(clear) != len(input) || bytes.Contains(clear, []byte("enca")) || !bytes.Contains(clear, []byte("mp4a")) {
		t.Fatalf("clear AAC container: %v", err)
	}
	if bytes.Equal(clear, input) {
		t.Fatal("encrypted samples were left unchanged")
	}
	for _, size := range []int{0, 4, 16, len(input) - 1} {
		if _, err := Decode(input[:size], key); err == nil {
			t.Fatalf("accepted truncated input of %d bytes", size)
		}
	}
	for _, key := range [][]byte{nil, make([]byte, 15), make([]byte, 17)} {
		if _, err := Decode(input, key); err == nil {
			t.Fatal("accepted invalid key length")
		}
	}
	for _, kind := range []string{"stsz", "stco", "stsc", "senc", "tenc", "moov"} {
		invalid := append([]byte(nil), input...)
		at := bytes.Index(invalid, []byte(kind))
		if at < 0 {
			t.Fatalf("fixture missing %s", kind)
		}
		binary.BigEndian.PutUint32(invalid[at-4:], ^uint32(0))
		if _, err := Decode(invalid, key); err == nil {
			t.Fatalf("accepted corrupted %s box", kind)
		}
	}
}

func wordBytes(value uint32) []byte { return binary.BigEndian.AppendUint32(nil, value) }
func makeBox(kind string, pieces ...[]byte) []byte {
	body := bytes.Join(pieces, nil)
	return append(append(wordBytes(uint32(len(body)+8)), kind...), body...)
}

// Two chunks separated by a clear text track, with clear prefixes and multiple
// encrypted spans sharing one CTR stream within each sample.
func TestDecodeInterleavedSubsamples(t *testing.T) {
	key, _ := hex.DecodeString("2b7e151628aed2a6abf7158809cf4f3c")
	iv, _ := hex.DecodeString("f0f1f2f3f4f5f6f7f8f9fafbfcfdfeff")
	plain, _ := hex.DecodeString("6bc1bee22e409f96e93d7e117393172a")
	block, _ := aes.NewCipher(key)
	ciphertext := make([]byte, len(plain))
	cipher.NewCTR(block, iv).XORKeyStream(ciphertext, plain)
	prefix := []byte("TXT")
	mdat := makeBox("mdat", prefix, ciphertext, prefix, prefix, ciphertext)
	stsz := makeBox("stsz", wordBytes(0), wordBytes(0), wordBytes(2), wordBytes(16), wordBytes(19))
	stco := makeBox("stco", wordBytes(0), wordBytes(2), wordBytes(11), wordBytes(30))
	stsc := makeBox("stsc", wordBytes(0), wordBytes(1), wordBytes(1), wordBytes(1), wordBytes(1))
	row0 := append(append(append([]byte(nil), iv...), 0, 1, 0, 0), wordBytes(16)...)
	row1 := append(append(append([]byte(nil), iv...), 0, 1, 0, 3), wordBytes(16)...)
	senc := makeBox("senc", wordBytes(2), wordBytes(2), row0, row1)
	tenc := makeBox("tenc", wordBytes(0), []byte{0, 0, 1, 16}, make([]byte, 16))
	sinf := makeBox("sinf", makeBox("frma", []byte("mp4a")), makeBox("schm", wordBytes(0), []byte("cenc"), wordBytes(0)), makeBox("schi", tenc))
	stsd := makeBox("stsd", wordBytes(0), wordBytes(1), makeBox("enca", make([]byte, 28), sinf))
	track := makeBox("trak", makeBox("mdia", makeBox("hdlr", wordBytes(0), wordBytes(0), []byte("soun")), makeBox("minf", makeBox("stbl", stsd, stsz, stco, stsc, senc))))
	input := append(mdat, makeBox("moov", track)...)
	clear, err := Decode(input, key)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(clear[11:27], plain) || !bytes.Equal(clear[33:49], plain) || !bytes.Equal(clear[27:33], []byte("TXTTXT")) {
		t.Fatal("did not preserve text while restoring samples")
	}
}

func FuzzDecode(f *testing.F) {
	input, _ := os.ReadFile("testdata/cenc-aac.m4a")
	f.Add(input)
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			t.Skip()
		}
		_, _ = Decode(data, make([]byte, 16))
	})
}
