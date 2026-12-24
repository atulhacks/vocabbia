package audio_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"github.com/atulhacks/vocabbia/backend/internal/audio"
	"github.com/atulhacks/vocabbia/backend/internal/audio/audiotest"
)

func TestInspect(t *testing.T) {
	opus := append([]byte("OggS\x00\x02"), make([]byte, 22)...)
	opus = append(opus, "OpusHead"...)
	opus = append(opus, "OggS\x00\x04"...)
	opus = binary.LittleEndian.AppendUint64(opus, 48_000*12)

	flac := append([]byte("fLaC\x00\x00\x00\x22"), make([]byte, 10)...)
	flac = binary.BigEndian.AppendUint64(flac, 44_100<<44|44_100*20)

	// 100 frames of 128 kbit/s, 44.1 kHz MP3, after an ID3 tag.
	mp3 := append([]byte("ID3\x03\x00\x00\x00\x00\x00\x05"), "title"...)
	for range 100 {
		mp3 = append(mp3, 0xff, 0xfb, 0x90, 0x00)
		mp3 = append(mp3, make([]byte, 413)...)
	}
	streamed := audiotest.WAV(15 * time.Second)
	binary.LittleEndian.PutUint32(streamed[40:], 0xffffffff)

	for _, test := range []struct {
		name string
		data []byte
		kind string
		want time.Duration
	}{
		{"wav", audiotest.WAV(15 * time.Second), "audio/wav", 15 * time.Second},
		{"wav that claims to be endless", streamed, "audio/wav", 15 * time.Second},
		{"opus", opus, "audio/ogg", 12 * time.Second},
		{"flac", flac, "audio/flac", 20 * time.Second},
		{"mp3", mp3, "audio/mpeg", 2612 * time.Millisecond},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := audio.Inspect(test.data)
			if err != nil || got.ContentType != test.kind || (got.Duration-test.want).Abs() > time.Millisecond {
				t.Errorf("got %+v, %v", got, err)
			}
		})
	}
	for name, data := range map[string][]byte{
		"empty": nil, "text": []byte("hello, I am not a recording at all"),
		"html": bytes.Repeat([]byte("<html>"), 50), "cut off wav": []byte("RIFF\x00\x00\x00\x00WAVEfmt "),
		"cut off flac": []byte("fLaC"), "cut off ogg": []byte("OggS"), "one lucky frame": {0xff, 0xfb, 0x90, 0},
	} {
		if _, err := audio.Inspect(data); !errors.Is(err, audio.ErrUnsupported) {
			t.Errorf("%s was accepted: %v", name, err)
		}
	}
}

func FuzzInspect(f *testing.F) {
	f.Add(audiotest.WAV(time.Millisecond))
	f.Add([]byte("OggSOpusHead"))
	f.Add([]byte("fLaC"))
	f.Add([]byte("ID3\xff\xfb\x90"))
	f.Fuzz(func(_ *testing.T, data []byte) { _, _ = audio.Inspect(data) }) // It must never crash.
}
