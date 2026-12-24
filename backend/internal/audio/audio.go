// Package audio recognises uploaded recordings by their content and measures how long they are.
package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"time"
)

// Info describes a recording.
type Info struct {
	ContentType string
	Extension   string
	Duration    time.Duration
}

// ErrUnsupported means the file is not a WAV, FLAC, OGG or MP3 recording we can read.
var ErrUnsupported = errors.New("unsupported audio")

// Inspect never trusts the file's name or declared type.
func Inspect(data []byte) (Info, error) {
	var seconds float64
	info := Info{}
	switch {
	case len(data) > 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE":
		info.ContentType, info.Extension = "audio/wav", "wav"
		seconds = wav(data)
	case bytes.HasPrefix(data, []byte("fLaC")):
		info.ContentType, info.Extension = "audio/flac", "flac"
		seconds = flac(data)
	case bytes.HasPrefix(data, []byte("OggS")):
		info.ContentType, info.Extension = "audio/ogg", "ogg"
		seconds = ogg(data)
	default:
		info.ContentType, info.Extension = "audio/mpeg", "mp3"
		seconds = mp3(data)
	}
	if seconds <= 0 || seconds > 24*3600 {
		return Info{}, ErrUnsupported
	}
	info.Duration = time.Duration(seconds * float64(time.Second))
	return info, nil
}

func wav(data []byte) float64 {
	var bytesPerSecond uint32
	for at := 12; at+8 <= len(data); {
		name, size := string(data[at:at+4]), int64(binary.LittleEndian.Uint32(data[at+4:]))
		body := data[at+8:]
		switch name {
		case "fmt ":
			if len(body) < 16 {
				return 0
			}
			bytesPerSecond = binary.LittleEndian.Uint32(body[8:])
		case "data":
			if bytesPerSecond == 0 {
				return 0
			}
			// Streamed files claim an unknown or huge size, so count what is really there.
			return float64(min(size, int64(len(body)))) / float64(bytesPerSecond)
		}
		at += 8 + int(min(size+size%2, int64(len(data))))
	}
	return 0
}

func flac(data []byte) float64 {
	// The first block is always STREAMINFO: rate (20 bits), channels, depth, total samples (36 bits).
	if len(data) < 26 {
		return 0
	}
	packed := binary.BigEndian.Uint64(data[18:26])
	rate, samples := packed>>44, packed&(1<<36-1)
	if rate == 0 {
		return 0
	}
	return float64(samples) / float64(rate)
}

func ogg(data []byte) float64 {
	var rate float64
	head := data[:min(len(data), 256)]
	if bytes.Contains(head, []byte("OpusHead")) {
		rate = 48_000 // Opus always counts time at 48 kHz.
	} else if at := bytes.Index(head, []byte("\x01vorbis")); at >= 0 && at+16 <= len(head) {
		rate = float64(binary.LittleEndian.Uint32(head[at+12:]))
	}
	last := bytes.LastIndex(data, []byte("OggS"))
	if rate == 0 || last < 0 || last+14 > len(data) {
		return 0
	}
	return float64(binary.LittleEndian.Uint64(data[last+6:])) / rate
}

var (
	mp3Rates    = map[byte][3]int{3: {44100, 48000, 32000}, 2: {22050, 24000, 16000}, 0: {11025, 12000, 8000}}
	mp3BitRates = map[bool][15]int{
		true:  {0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}, // MPEG 1
		false: {0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},     // MPEG 2 and 2.5
	}
)

// mp3 adds up every frame, because files with a changing bit rate cannot be measured any other way.
func mp3(data []byte) (seconds float64) {
	at := 0
	if len(data) > 10 && string(data[:3]) == "ID3" { // Skip the title and artwork.
		at = 10 + int(data[6]&0x7f)<<21 + int(data[7]&0x7f)<<14 + int(data[8]&0x7f)<<7 + int(data[9]&0x7f)
	}
	frames := 0
	for at+4 <= len(data) {
		header := data[at : at+4]
		version, layer := header[1]>>3&3, header[1]>>1&3
		bits, rateIndex := header[2]>>4, header[2]>>2&3
		if header[0] != 0xff || header[1]&0xe0 != 0xe0 || version == 1 || layer != 1 ||
			bits == 0 || bits == 15 || rateIndex == 3 {
			if frames > 0 {
				break // Tags at the end.
			}
			return 0
		}
		first := version == 3
		rate, samples := mp3Rates[version][rateIndex], 576
		if first {
			samples = 1152
		}
		padding := int(header[2] >> 1 & 1)
		at += samples/8*mp3BitRates[first][bits]*1000/rate + padding
		seconds += float64(samples) / float64(rate)
		frames++
	}
	if frames < 3 {
		return 0 // Two bytes that look like a frame can appear in any file.
	}
	return seconds
}
