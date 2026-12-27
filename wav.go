package main

import (
	"encoding/binary"
	"time"
)

const (
	sampleRate     = 16000
	bytesPerSecond = sampleRate * 2
)

var (
	errInvalidWAV     = &apiError{"invalid_audio", "The body is not a valid WAV file"}
	errUnsupportedWAV = &apiError{"unsupported_audio", "The WAV must be 16-bit PCM, 16000 Hz, one channel"}
)

// wavDuration checks that a file is in the format that the engine needs.
func wavDuration(file []byte) (time.Duration, error) {
	if len(file) < 12 || string(file[:4]) != "RIFF" || string(file[8:12]) != "WAVE" {
		return 0, errInvalidWAV
	}
	valid := false
	for rest := file[12:]; len(rest) >= 8; {
		name, size := string(rest[:4]), int(binary.LittleEndian.Uint32(rest[4:]))
		rest = rest[8:]
		body := rest[:min(size, len(rest))]
		switch name {
		case "fmt ":
			if len(body) < 16 {
				return 0, errInvalidWAV
			}
			if !supportedFormat(body) {
				return 0, errUnsupportedWAV
			}
			valid = true
		case "data":
			// A size over the length of the file is normal in a WAV that was
			// written as it was recorded.
			if !valid {
				return 0, errInvalidWAV
			}
			return time.Duration(len(body)) * time.Second / bytesPerSecond, nil
		}
		rest = rest[min(size+size%2, len(rest)):]
	}
	return 0, errInvalidWAV
}

func supportedFormat(format []byte) bool {
	const pcm, extensible = 1, 0xFFFE
	encoding := binary.LittleEndian.Uint16(format)
	if encoding == extensible && len(format) >= 40 {
		encoding = binary.LittleEndian.Uint16(format[24:]) // the real one
	}
	return encoding == pcm &&
		binary.LittleEndian.Uint16(format[2:]) == 1 &&
		binary.LittleEndian.Uint32(format[4:]) == sampleRate &&
		binary.LittleEndian.Uint16(format[14:]) == 16
}
