// Package cenc restores standard ISO BMFF AAC using a key supplied with a
// source's authorized media grant. It contains no platform or account logic.
package cenc

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
)

var ErrInvalid = errors.New("unsupported or invalid CENC audio")

type box struct {
	kind             string
	start, body, end int
}

func integer(data []byte, at, width, end int) (int, error) {
	if width <= 0 || at < 0 || at > end || width > end-at || end > len(data) {
		return 0, ErrInvalid
	}
	var value uint64
	for _, b := range data[at : at+width] {
		if value > (uint64(^uint(0)>>1)-uint64(b))/256 {
			return 0, ErrInvalid
		}
		value = value*256 + uint64(b)
	}
	return int(value), nil
}

func boxes(data []byte, from, to int) ([]box, error) {
	if from < 0 || from > to || to > len(data) {
		return nil, ErrInvalid
	}
	var result []box
	for at := from; at < to; {
		size, err := integer(data, at, 4, to)
		header := 8
		if err != nil || to-at < header {
			return nil, ErrInvalid
		}
		if size == 1 {
			size, err = integer(data, at+8, 8, to)
			header = 16
		}
		if size == 0 {
			size = to - at
		}
		if err != nil || size < header || size > to-at {
			return nil, ErrInvalid
		}
		result = append(result, box{string(data[at+4 : at+8]), at, at + header, at + size})
		at += size
	}
	return result, nil
}

func one(rows []box, kind string) (box, error) {
	var found box
	count := 0
	for _, row := range rows {
		if row.kind == kind {
			found = row
			count++
		}
	}
	if count != 1 {
		return box{}, ErrInvalid
	}
	return found, nil
}

func child(data []byte, parent box, kind string) (box, error) {
	rows, err := boxes(data, parent.body, parent.end)
	if err != nil {
		return box{}, err
	}
	return one(rows, kind)
}

func word(data []byte, b box, offset int) int {
	value, err := integer(data, b.body+offset, 4, b.end)
	if err != nil {
		return -1
	}
	return value
}

type sample struct{ offset, size int }

func samples(data []byte, tables, media []box) ([]sample, error) {
	sizes, err := one(tables, "stsz")
	fixed, count := word(data, sizes, 4), word(data, sizes, 8)
	if err != nil || word(data, sizes, 0) != 0 || fixed < 0 || count <= 0 || count > 1_000_000 {
		return nil, ErrInvalid
	}
	var offsetTables []box
	for _, table := range tables {
		if table.kind == "stco" || table.kind == "co64" {
			offsetTables = append(offsetTables, table)
		}
	}
	if len(offsetTables) != 1 {
		return nil, ErrInvalid
	}
	offsets := offsetTables[0]
	stride := 4
	if offsets.kind == "co64" {
		stride = 8
	}
	chunks := word(data, offsets, 4)
	if word(data, offsets, 0) != 0 || chunks <= 0 || chunks > count {
		return nil, ErrInvalid
	}
	mapping, err := one(tables, "stsc")
	runCount := word(data, mapping, 4)
	if err != nil || word(data, mapping, 0) != 0 || runCount <= 0 || runCount > chunks {
		return nil, ErrInvalid
	}
	type run struct{ first, count int }
	runs := make([]run, runCount)
	for i := range runs {
		first, amount := word(data, mapping, 8+i*12), word(data, mapping, 12+i*12)
		if first < 1 || first > chunks || amount <= 0 || amount > count || word(data, mapping, 16+i*12) != 1 || (i == 0 && first != 1) || (i > 0 && first <= runs[i-1].first) {
			return nil, ErrInvalid
		}
		runs[i] = run{first, amount}
	}
	result := make([]sample, 0, count)
	runIndex, previousEnd := 0, 0
	for chunk := 1; chunk <= chunks; chunk++ {
		if runIndex+1 < len(runs) && runs[runIndex+1].first == chunk {
			runIndex++
		}
		offset, err := integer(data, offsets.body+8+(chunk-1)*stride, stride, offsets.end)
		if err != nil || offset < previousEnd || runs[runIndex].count > count-len(result) {
			return nil, ErrInvalid
		}
		for range runs[runIndex].count {
			size := fixed
			if fixed == 0 {
				size = word(data, sizes, 12+len(result)*4)
			}
			inside := false
			for _, body := range media {
				inside = inside || (offset >= body.body && offset <= body.end && size <= body.end-offset)
			}
			if size <= 0 || !inside {
				return nil, ErrInvalid
			}
			result = append(result, sample{offset, size})
			offset += size
		}
		previousEnd = offset
	}
	if len(result) != count {
		return nil, ErrInvalid
	}
	return result, nil
}

// Decode preserves sample timing and offsets, including interleaved clear
// tracks and CENC subsamples. Unsupported schemes and fragmented MP4 fail.
func Decode(input, key []byte) ([]byte, error) {
	if len(key) != 16 || len(input) > 128<<20 {
		return nil, ErrInvalid
	}
	block, _ := aes.NewCipher(key)
	data := append([]byte(nil), input...)
	top, err := boxes(data, 0, len(data))
	movie, movieErr := one(top, "moov")
	if err != nil || movieErr != nil {
		return nil, ErrInvalid
	}
	children, err := boxes(data, movie.body, movie.end)
	if err != nil {
		return nil, err
	}
	var media []box
	for _, b := range append(top, children...) {
		if b.kind == "mdat" {
			media = append(media, b)
		}
		if b.kind == "moof" || b.kind == "mvex" {
			return nil, ErrInvalid
		}
	}
	if len(media) == 0 {
		return nil, ErrInvalid
	}
	decoded := 0
	for _, track := range children {
		if track.kind != "trak" {
			continue
		}
		mdia, err := child(data, track, "mdia")
		handler, handlerErr := child(data, mdia, "hdlr")
		if err != nil || handlerErr != nil {
			return nil, ErrInvalid
		}
		if word(data, handler, 8) != 0x736f756e { // soun
			continue
		}
		minf, e1 := child(data, mdia, "minf")
		stbl, e2 := child(data, minf, "stbl")
		tables, e3 := boxes(data, stbl.body, stbl.end)
		stsd, e4 := one(tables, "stsd")
		entries, e5 := boxes(data, stsd.body+8, stsd.end)
		entry, e6 := one(entries, "enca")
		version, e7 := integer(data, entry.body+8, 2, entry.end)
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || e6 != nil || e7 != nil || version != 0 || word(data, stsd, 0) != 0 || word(data, stsd, 4) != 1 {
			return nil, ErrInvalid
		}
		entryBoxes, err := boxes(data, entry.body+28, entry.end)
		sinf, e1 := one(entryBoxes, "sinf")
		frma, e2 := child(data, sinf, "frma")
		schm, e3 := child(data, sinf, "schm")
		schi, e4 := child(data, sinf, "schi")
		tenc, e5 := child(data, schi, "tenc")
		if err != nil || e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || word(data, frma, 0) != 0x6d703461 || word(data, schm, 4) != 0x63656e63 || tenc.end-tenc.body < 24 || data[tenc.body] != 0 || data[tenc.body+6] != 1 {
			return nil, ErrInvalid
		}
		ivSize := int(data[tenc.body+7])
		senc, err := one(tables, "senc")
		flags := word(data, senc, 0)
		rows, sampleErr := samples(data, tables, media)
		if err != nil || sampleErr != nil || (ivSize != 8 && ivSize != 16) || (flags != 0 && flags != 2) || word(data, senc, 4) != len(rows) {
			return nil, ErrInvalid
		}
		cursor := senc.body + 8
		for _, s := range rows {
			if cursor > senc.end || ivSize > senc.end-cursor {
				return nil, ErrInvalid
			}
			iv := make([]byte, 16)
			copy(iv, data[cursor:cursor+ivSize])
			cursor += ivSize
			stream := cipher.NewCTR(block, iv)
			if flags == 0 {
				stream.XORKeyStream(data[s.offset:s.offset+s.size], data[s.offset:s.offset+s.size])
				continue
			}
			count, err := integer(data, cursor, 2, senc.end)
			cursor += 2
			if err != nil {
				return nil, ErrInvalid
			}
			if count == 0 {
				stream.XORKeyStream(data[s.offset:s.offset+s.size], data[s.offset:s.offset+s.size])
			}
			offset := s.offset
			for range count {
				clear, e1 := integer(data, cursor, 2, senc.end)
				amount, e2 := integer(data, cursor+2, 4, senc.end)
				cursor += 6
				if e1 != nil || e2 != nil || clear > s.offset+s.size-offset || amount > s.offset+s.size-offset-clear {
					return nil, ErrInvalid
				}
				offset += clear
				stream.XORKeyStream(data[offset:offset+amount], data[offset:offset+amount])
				offset += amount
			}
			if count > 0 && offset != s.offset+s.size {
				return nil, ErrInvalid
			}
		}
		if cursor != senc.end {
			return nil, ErrInvalid
		}
		copy(data[entry.start+4:], "mp4a")
		copy(data[sinf.start+4:], "free")
		for _, b := range tables {
			if b.kind == "senc" || b.kind == "saiz" || b.kind == "saio" {
				copy(data[b.start+4:], "free")
			}
		}
		decoded++
	}
	if decoded != 1 {
		return nil, ErrInvalid
	}
	return data, nil
}
