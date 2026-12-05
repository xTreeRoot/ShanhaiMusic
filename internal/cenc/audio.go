// Package cenc prepares non-fragmented AAC ISO BMFF explicitly authorized by a
// source. It consumes a supplied content key; it never derives keys or rights.
package cenc

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"errors"
	"math"
	"sort"
)

const MaxBytes = 16 << 20

var ErrInvalid = errors.New("unsupported or invalid authorized CENC audio")

type box struct {
	kind             string
	start, body, end int
}
type sample struct{ offset, size int }
type run struct{ first, count int }
type span struct{ start, end int }
type parser struct {
	data     []byte
	err      error
	ctx      context.Context
	boxCount int
}

func Key(value string) ([]byte, error) {
	if len(value) != 32 {
		return nil, ErrInvalid
	}
	key, err := hex.DecodeString(value)
	if err != nil {
		return nil, ErrInvalid
	}
	return key, nil
}

func (p *parser) require(valid bool) {
	if !valid {
		p.err = ErrInvalid
	}
}
func (p *parser) number(at, width, end int) int {
	if p.err != nil {
		return 0
	}
	if width < 1 || width > 8 || at < 0 || at > end || end > len(p.data) || width > end-at {
		p.err = ErrInvalid
		return 0
	}
	n := 0
	for _, b := range p.data[at : at+width] {
		if n > (math.MaxInt-int(b))/256 {
			p.err = ErrInvalid
			return 0
		}
		n = n*256 + int(b)
	}
	return n
}
func (p *parser) word(b box, offset int) int { return p.number(b.body+offset, 4, b.end) }
func (p *parser) boxes(from, to int) []box {
	if p.err != nil {
		return nil
	}
	p.require(from >= 0 && from <= to && to <= len(p.data))
	var result []box
	for at := from; p.err == nil && at < to; {
		p.boxCount++
		p.require(p.boxCount <= 100000)
		if p.boxCount%128 == 0 && p.ctx.Err() != nil {
			p.err = p.ctx.Err()
		}
		if p.err != nil {
			break
		}
		if to-at < 8 {
			p.err = ErrInvalid
			break
		}
		size, header := p.number(at, 4, to), 8
		if size == 1 {
			size, header = p.number(at+8, 8, to), 16
		}
		if size == 0 {
			size = to - at
		}
		p.require(size >= header && size <= to-at)
		if p.err != nil {
			break
		}
		result = append(result, box{string(p.data[at+4 : at+8]), at, at + header, at + size})
		at += size
	}
	return result
}
func (p *parser) children(b box) []box { return p.boxes(b.body, b.end) }
func (p *parser) one(rows []box, kind string) box {
	var result box
	count := 0
	for _, b := range rows {
		if b.kind == kind {
			result, count = b, count+1
		}
	}
	p.require(count == 1)
	return result
}
func filter(rows []box, kinds ...string) []box {
	var result []box
	for _, b := range rows {
		for _, kind := range kinds {
			if b.kind == kind {
				result = append(result, b)
			}
		}
	}
	return result
}

func (p *parser) samples(tables, media []box) []sample {
	sizes := p.one(tables, "stsz")
	fixed, count := p.word(sizes, 4), p.word(sizes, 8)
	p.require(p.word(sizes, 0) == 0 && count > 0 && count <= 1_000_000)
	if fixed == 0 {
		p.require(count <= (sizes.end-sizes.body-12)/4)
	}
	if p.err != nil {
		return nil
	}
	lengths := make([]int, count)
	for i := range lengths {
		if i%128 == 0 && p.ctx.Err() != nil {
			p.err = p.ctx.Err()
			return nil
		}
		lengths[i] = fixed
		if fixed == 0 {
			lengths[i] = p.word(sizes, 12+i*4)
		}
		p.require(lengths[i] > 0 && lengths[i] <= len(p.data))
	}
	offsets := filter(tables, "stco", "co64")
	p.require(len(offsets) == 1)
	if p.err != nil {
		return nil
	}
	offsetTable := offsets[0]
	chunks, stride := p.word(offsetTable, 4), 4
	if offsetTable.kind == "co64" {
		stride = 8
	}
	p.require(p.word(offsetTable, 0) == 0 && chunks > 0 && chunks <= count && chunks <= (offsetTable.end-offsetTable.body-8)/stride)
	mapping := p.one(tables, "stsc")
	n := p.word(mapping, 4)
	p.require(p.word(mapping, 0) == 0 && n > 0 && n <= chunks && n <= (mapping.end-mapping.body-8)/12)
	if p.err != nil {
		return nil
	}
	runs := make([]run, n)
	previous := 0
	for i := range runs {
		first, amount := p.word(mapping, 8+i*12), p.word(mapping, 12+i*12)
		p.require(first > previous && first <= chunks && amount > 0 && amount <= count && p.word(mapping, 16+i*12) == 1)
		runs[i], previous = run{first, amount}, first
	}
	p.require(runs[0].first == 1)
	if p.err != nil {
		return nil
	}
	result := make([]sample, 0, count)
	index, currentRun, priorEnd := 0, 0, 0
	for chunk := 1; chunk <= chunks && p.err == nil; chunk++ {
		if currentRun+1 < n && runs[currentRun+1].first == chunk {
			currentRun++
		}
		offset := p.number(offsetTable.body+8+(chunk-1)*stride, stride, offsetTable.end)
		amount := runs[currentRun].count
		p.require(offset >= priorEnd && amount <= count-index)
		if p.err != nil {
			break
		}
		for range amount {
			size, inside := lengths[index], false
			mediaIndex := sort.Search(len(media), func(i int) bool { return media[i].body > offset }) - 1
			if mediaIndex >= 0 {
				b := media[mediaIndex]
				inside = offset <= b.end && size <= b.end-offset
			}
			p.require(inside)
			if p.err != nil {
				break
			}
			result = append(result, sample{offset, size})
			offset, index = offset+size, index+1
		}
		priorEnd = offset
	}
	p.require(index == count)
	return result
}

// Decode returns a new clear AAC container with identical tables, offsets and
// duration. Unsupported encryption/fragmentation is rejected rather than guessed.
func Decode(ctx context.Context, input, key []byte) ([]byte, error) {
	if len(key) != 16 || len(input) > MaxBytes {
		return nil, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p := parser{data: append([]byte(nil), input...), ctx: ctx}
	block, _ := aes.NewCipher(key) // Validated exact AES-128 key above.
	top := p.boxes(0, len(p.data))
	movie := p.children(p.one(top, "moov"))
	media := filter(top, "mdat")
	p.require(len(media) > 0 && len(filter(top, "moof")) == 0 && len(filter(movie, "mvex")) == 0)
	decoded := 0
	for _, track := range filter(movie, "trak") {
		mdia := p.children(p.one(p.children(track), "mdia"))
		if p.word(p.one(mdia, "hdlr"), 8) != 0x736f756e {
			continue // A clear text track may be interleaved with the audio.
		}
		tables := p.children(p.one(p.children(p.one(mdia, "minf")), "stbl"))
		descriptions := p.one(tables, "stsd")
		p.require(p.word(descriptions, 0) == 0 && p.word(descriptions, 4) == 1)
		entry := p.one(p.boxes(descriptions.body+8, descriptions.end), "enca")
		p.require(p.number(entry.body+8, 2, entry.end) == 0)
		protection := p.one(p.boxes(entry.body+28, entry.end), "sinf")
		protections := p.children(protection)
		p.require(p.word(p.one(protections, "frma"), 0) == 0x6d703461 && p.word(p.one(protections, "schm"), 4) == 0x63656e63)
		defaults := p.one(p.children(p.one(protections, "schi")), "tenc")
		ivSize := p.number(defaults.body+7, 1, defaults.end)
		p.require(p.number(defaults.body, 1, defaults.end) == 0 && p.number(defaults.body+6, 1, defaults.end) == 1 && (ivSize == 8 || ivSize == 16) && defaults.end-defaults.body >= 24)
		encryption := p.one(tables, "senc")
		flags := p.word(encryption, 0)
		samples := p.samples(tables, media)
		p.require((flags == 0 || flags == 2) && p.word(encryption, 4) == len(samples))
		if p.err != nil {
			return nil, p.err
		}
		cursor := encryption.body + 8
		for index, sample := range samples {
			if index%128 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			p.require(cursor <= encryption.end && ivSize <= encryption.end-cursor)
			if p.err != nil {
				return nil, p.err
			}
			var iv [aes.BlockSize]byte
			copy(iv[:], p.data[cursor:cursor+ivSize])
			cursor += ivSize
			spans := []span{{sample.offset, sample.offset + sample.size}}
			if flags == 2 {
				n := p.number(cursor, 2, encryption.end)
				cursor += 2
				if n > 0 {
					spans = nil
				}
				offset, end := sample.offset, sample.offset+sample.size
				for range n {
					clear, encrypted := p.number(cursor, 2, encryption.end), p.number(cursor+2, 4, encryption.end)
					cursor += 6
					p.require(clear <= end-offset)
					if p.err != nil {
						return nil, p.err
					}
					offset += clear
					p.require(encrypted <= end-offset)
					spans = append(spans, span{offset, offset + encrypted})
					offset += encrypted
				}
				p.require(n == 0 || offset == end)
			}
			if p.err != nil {
				return nil, p.err
			}
			stream := cipher.NewCTR(block, iv[:])
			for _, span := range spans {
				stream.XORKeyStream(p.data[span.start:span.end], p.data[span.start:span.end])
			}
		}
		p.require(cursor == encryption.end)
		if p.err != nil {
			return nil, p.err
		}
		copy(p.data[entry.start+4:entry.start+8], "mp4a")
		for _, b := range append([]box{protection}, filter(tables, "senc", "saiz", "saio")...) {
			copy(p.data[b.start+4:b.start+8], "free")
		}
		decoded++
	}
	p.require(decoded == 1)
	if p.err != nil {
		return nil, p.err
	}
	return p.data, nil
}
