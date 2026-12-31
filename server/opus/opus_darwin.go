// Package opus wraps libopus (BSD); on the Mac it is linked into the program (third_party/opus).
// One Encoder or Decoder per stream, never shared between goroutines.
package opus

/*
#cgo CFLAGS: -I${SRCDIR}/../../third_party/opus/include
#cgo LDFLAGS: ${SRCDIR}/../../third_party/opus/lib/libopus.a -lm
#include <opus.h>
static int setInt(OpusEncoder *e, int request, int value) { return opus_encoder_ctl(e, request, value); }
static int lookahead(OpusEncoder *e, opus_int32 *value) { return opus_encoder_ctl(e, OPUS_GET_LOOKAHEAD(value)); }
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
)

const maxPacket = 1275 * 3 // generous: one frame is at most 1275 bytes; 60 ms may hold several

// Version returns the libopus version string (e.g. "libopus 1.6.1").
func Version() string { return C.GoString(C.opus_get_version_string()) }

func opusErr(what string, code C.int) error {
	return fmt.Errorf("opus: %s failed: %s (%d)", what, C.GoString(C.opus_strerror(code)), int(code))
}

// Config describes an encoder.
type Config struct {
	Rate        int     // 8000, 12000, 16000, 24000 or 48000
	Channels    int     // 1 or 2
	Application string  // "lowdelay" | "audio" | "voip"
	BitrateBps  int     // e.g. 160000
	FrameMs     float64 // 2.5, 5, 10, 20, 40, 60
	VBR         bool
	Complexity  int // 0-10 (0 is accepted; use 10 for the default)
}

// Encoder is one libopus encoder.
type Encoder struct {
	st       *C.OpusEncoder
	channels int
	frame    int
	lookahd  int
}

// NewEncoder creates and configures an encoder.
func NewEncoder(c Config) (*Encoder, error) {
	applications := map[string]C.int{"lowdelay": C.OPUS_APPLICATION_RESTRICTED_LOWDELAY, "audio": C.OPUS_APPLICATION_AUDIO, "voip": C.OPUS_APPLICATION_VOIP}
	application, ok := applications[c.Application]
	if !ok {
		return nil, fmt.Errorf("opus: unknown application %q (lowdelay, audio, voip)", c.Application)
	}
	if c.Channels != 1 && c.Channels != 2 {
		return nil, fmt.Errorf("opus: channels %d not supported (1 or 2)", c.Channels)
	}
	if c.BitrateBps < 500 || c.BitrateBps > 512000*c.Channels {
		return nil, fmt.Errorf("opus: bitrate %d bit/s out of range (500 .. %d)", c.BitrateBps, 512000*c.Channels)
	}
	switch c.FrameMs {
	case 2.5, 5, 10, 20, 40, 60:
	default:
		return nil, fmt.Errorf("opus: frame length %v ms not supported (2.5, 5, 10, 20, 40, 60)", c.FrameMs)
	}
	var code C.int
	st := C.opus_encoder_create(C.opus_int32(c.Rate), C.int(c.Channels), application, &code)
	if st == nil || code != 0 {
		return nil, opusErr("encoder_create", code)
	}
	e := &Encoder{st: st, channels: c.Channels, frame: int(math.Round(c.FrameMs * float64(c.Rate) / 1000))}
	vbr := 0
	if c.VBR {
		vbr = 1
	}
	for _, s := range []struct {
		name           string
		request, value int
	}{
		{"set bitrate", C.OPUS_SET_BITRATE_REQUEST, c.BitrateBps},
		{"set vbr", C.OPUS_SET_VBR_REQUEST, vbr},
		{"set complexity", C.OPUS_SET_COMPLEXITY_REQUEST, c.Complexity},
	} {
		if r := C.setInt(st, C.int(s.request), C.int(s.value)); r != 0 {
			e.Close()
			return nil, opusErr(s.name, r)
		}
	}
	var ahead C.opus_int32
	if C.lookahead(st, &ahead) == 0 {
		e.lookahd = int(ahead)
	}
	return e, nil
}

// FrameSamples returns the samples per channel in one frame.
func (e *Encoder) FrameSamples() int { return e.frame }

// Lookahead returns the encoder delay in samples per channel (OPUS_GET_LOOKAHEAD).
func (e *Encoder) Lookahead() int { return e.lookahd }

// EncodeFloat encodes one frame (len(pcm) == FrameSamples()*Channels, interleaved) into a NEW slice.
func (e *Encoder) EncodeFloat(pcm []float32) ([]byte, error) {
	if e == nil || e.st == nil {
		return nil, errors.New("opus: encoder closed")
	}
	if len(pcm) != e.frame*e.channels {
		return nil, fmt.Errorf("opus: pcm has %d samples, want %d (%d per channel x %d channels)", len(pcm), e.frame*e.channels, e.frame, e.channels)
	}
	var buffer [maxPacket]byte
	n := C.opus_encode_float(e.st, (*C.float)(&pcm[0]), C.int(e.frame), (*C.uchar)(&buffer[0]), maxPacket)
	if n < 0 {
		return nil, opusErr("encode_float", C.int(n))
	}
	return append([]byte(nil), buffer[:n]...), nil
}

// Close frees the encoder; calling it again is harmless.
func (e *Encoder) Close() {
	if e != nil && e.st != nil {
		C.opus_encoder_destroy(e.st)
		e.st = nil
	}
}

// Decoder is one libopus decoder.
type Decoder struct {
	st       *C.OpusDecoder
	channels int
}

// NewDecoder creates a decoder.
func NewDecoder(rate, channels int) (*Decoder, error) {
	var code C.int
	st := C.opus_decoder_create(C.opus_int32(rate), C.int(channels), &code)
	if st == nil || code != 0 {
		return nil, opusErr("decoder_create", code)
	}
	return &Decoder{st: st, channels: channels}, nil
}

// DecodeFloat decodes one packet into out (interleaved) and returns samples per channel.
func (d *Decoder) DecodeFloat(packet []byte, out []float32) (int, error) {
	if d == nil || d.st == nil {
		return 0, errors.New("opus: decoder closed")
	}
	if len(packet) == 0 || len(out) < d.channels {
		return 0, errors.New("opus: empty packet or output buffer")
	}
	n := C.opus_decode_float(d.st, (*C.uchar)(&packet[0]), C.opus_int32(len(packet)), (*C.float)(&out[0]), C.int(len(out)/d.channels), 0)
	if n < 0 {
		return 0, opusErr("decode_float", n)
	}
	return int(n), nil
}

// Close frees the decoder; calling it again is harmless.
func (d *Decoder) Close() {
	if d != nil && d.st != nil {
		C.opus_decoder_destroy(d.st)
		d.st = nil
	}
}
