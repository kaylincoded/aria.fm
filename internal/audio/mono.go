package audio

import "encoding/binary"

// Mono audio (aria.fm-0hrx.17): the same sound in both ears, for a listener
// with one earbud in or hearing in one ear. The two channels of each frame
// are replaced by their mean, so nothing panned hard to one side is lost.

// bytesPerFrame is one frame of s16le stereo: a left and a right sample.
const bytesPerFrame = ChannelCount * 2

// downmixS16LE replaces both samples of every whole frame in b with their
// mean, in place. The mean of two 16-bit samples is a 16-bit sample, so
// nothing clips and no gain is given up; it rounds toward negative
// infinity, half a step at most. Bytes past the last whole frame are left
// as they are.
func downmixS16LE(b []byte) {
	for i := 0; i+bytesPerFrame <= len(b); i += bytesPerFrame {
		l := int32(int16(binary.LittleEndian.Uint16(b[i:])))
		r := int32(int16(binary.LittleEndian.Uint16(b[i+2:])))
		m := uint16(int16((l + r) >> 1))
		binary.LittleEndian.PutUint16(b[i:], m)
		binary.LittleEndian.PutUint16(b[i+2:], m)
	}
}

// SetMono switches the downmix on or off. Safe against in-flight Write
// calls: it takes effect on the next buffer.
func (p *Player) SetMono(on bool) { p.mono.Store(on) }
