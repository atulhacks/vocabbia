// Package audiotest makes recordings for tests.
package audiotest

import (
	"encoding/binary"
	"time"
)

// WAV returns silence: mono, 16 bit, 8 kHz.
func WAV(length time.Duration) []byte {
	size := int(length.Seconds()*8_000) * 2
	out := []byte("RIFF\x00\x00\x00\x00WAVEfmt ")
	out = binary.LittleEndian.AppendUint32(out, 16)
	out = binary.LittleEndian.AppendUint16(out, 1)
	out = binary.LittleEndian.AppendUint16(out, 1)
	out = binary.LittleEndian.AppendUint32(out, 8_000)
	out = binary.LittleEndian.AppendUint32(out, 16_000)
	out = binary.LittleEndian.AppendUint16(out, 2)
	out = binary.LittleEndian.AppendUint16(out, 16)
	out = append(out, "data"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(size))
	return append(out, make([]byte, size)...)
}
