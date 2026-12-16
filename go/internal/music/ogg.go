// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package music

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
)

// DemuxOgg reads an Ogg stream from r and sends each complete Opus
// packet (as a fresh copy) to out. Packets beginning with "OpusHead"
// or "OpusTags" are skipped. It returns on EOF, including EOF in the
// middle of a page or packet, dropping any partial packet.
//
// Page CRCs and granule positions are intentionally not verified:
// ffmpeg produces the stream and a bad checksum would only corrupt
// audio that is already being sent. DemuxOgg blocks sending on out;
// when the reader is an ffmpeg stdout pipe killed via context
// cancellation, the read side reaches EOF and DemuxOgg exits (the
// player drains out after cancellation so a blocked send also
// unblocks - see chanProvider.finish).
func DemuxOgg(r io.Reader, out chan<- []byte) {
	br := bufio.NewReader(r)

	var pending []byte // packet bytes carried across segments/pages
	for {
		segments, payload, err := readOggPage(br)
		if err != nil {
			return
		}
		offset := 0
		for _, segLen := range segments {
			n := int(segLen)
			pending = append(pending, payload[offset:offset+n]...)
			offset += n
			if segLen == 255 {
				// Packet continues in the next segment or page.
				continue
			}
			packet := pending
			pending = nil
			if isOpusHeaderPacket(packet) {
				continue
			}
			frame := make([]byte, len(packet))
			copy(frame, packet)
			out <- frame
		}
	}
}

func isOpusHeaderPacket(packet []byte) bool {
	return bytes.HasPrefix(packet, []byte("OpusHead")) ||
		bytes.HasPrefix(packet, []byte("OpusTags"))
}

// readOggPage syncs to the next "OggS" capture pattern and reads one
// page: segments table plus payload. It returns io.EOF when the
// stream ends before a page starts.
func readOggPage(br *bufio.Reader) (segments []byte, payload []byte, err error) {
	if err := syncToOggS(br); err != nil {
		return nil, nil, err
	}

	// 23 bytes after the capture pattern: version(1), header type(1),
	// granule position(8), serial(4), sequence(4), CRC(4),
	// segment count(1).
	var rest [23]byte
	if _, err := io.ReadFull(br, rest[:]); err != nil {
		return nil, nil, err
	}
	if rest[0] != 0 {
		return nil, nil, fmt.Errorf("music: ogg page version %d", rest[0])
	}

	segments = make([]byte, int(rest[22]))
	if _, err := io.ReadFull(br, segments); err != nil {
		return nil, nil, err
	}

	total := 0
	for _, n := range segments {
		total += int(n)
	}
	payload = make([]byte, total)
	if _, err := io.ReadFull(br, payload); err != nil {
		return nil, nil, err
	}
	return segments, payload, nil
}

func syncToOggS(br *bufio.Reader) error {
	const capture = "OggS"
	matched := 0
	for matched < len(capture) {
		b, err := br.ReadByte()
		if err != nil {
			return err
		}
		switch {
		case b == capture[matched]:
			matched++
		case b == capture[0]:
			matched = 1
		default:
			matched = 0
		}
	}
	return nil
}
