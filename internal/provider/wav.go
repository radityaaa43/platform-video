package provider

import (
	"encoding/binary"
	"errors"
	"math"
)

// WAVDurationMs reads the fmt and data chunks of a RIFF/WAVE file.
func WAVDurationMs(b []byte) (int64, error) {
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return 0, errors.New("not a WAV file")
	}
	var byteRate uint32
	for off := 12; off+8 <= len(b); {
		id, size := string(b[off:off+4]), binary.LittleEndian.Uint32(b[off+4:off+8])
		body := off + 8
		switch id {
		case "fmt ":
			if body+12 > len(b) {
				return 0, errors.New("short fmt chunk")
			}
			byteRate = binary.LittleEndian.Uint32(b[body+8 : body+12])
		case "data":
			if byteRate == 0 {
				return 0, errors.New("data chunk before fmt chunk")
			}
			// Streamed WAVs may carry a placeholder size; trust the bytes present.
			n := min(int64(size), int64(len(b)-body))
			return n * 1000 / int64(byteRate), nil
		}
		off = body + int(size) + int(size&1)
	}
	return 0, errors.New("no data chunk")
}

// SilentWAV returns a 16 kHz mono 16-bit PCM WAV of the given length.
func SilentWAV(ms int64) []byte {
	const rate, bytesPerSample = 16000, 2
	n := uint32(ms * rate / 1000 * bytesPerSample)
	b := make([]byte, 44+n)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], 36+n)
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1) // PCM
	binary.LittleEndian.PutUint16(b[22:], 1) // mono
	binary.LittleEndian.PutUint32(b[24:], rate)
	binary.LittleEndian.PutUint32(b[28:], rate*bytesPerSample)
	binary.LittleEndian.PutUint16(b[32:], bytesPerSample)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], n)
	return b
}

// toneWAV is SilentWAV carrying a 220 Hz tone at -20 dBFS: the fake voice's stand-in for speech, so assembly has sound to
// normalize and measure.
func toneWAV(ms int64) []byte {
	b := SilentWAV(ms)
	for i := 44; i+1 < len(b); i += 2 {
		binary.LittleEndian.PutUint16(b[i:], uint16(int16(3277*math.Sin(2*math.Pi*220*float64((i-44)/2)/16000))))
	}
	return b
}
