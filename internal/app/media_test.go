package app

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func mediaBox(typ string, body []byte) []byte {
	p := make([]byte, 8)
	binary.BigEndian.PutUint32(p, uint32(len(body)+8))
	copy(p[4:], typ)
	return append(p, body...)
}
func sampleMP4(handler string) []byte {
	hdlr := mediaBox("hdlr", append(make([]byte, 8), []byte(handler)...))
	return bytes.Join([][]byte{
		mediaBox("ftyp", []byte("isom\x00\x00\x00\x00isommp42")),
		mediaBox("mdat", make([]byte, 20)),
		mediaBox("moov", mediaBox("trak", mediaBox("mdia", hdlr))),
	}, nil)
}
func TestInspectPlayableMedia(t *testing.T) {
	ogg := append([]byte("OggS"), make([]byte, 22)...)
	ogg = append(ogg, 1, 8)
	ogg = append(ogg, []byte("OpusHead")...)
	// Track metadata nested under Segment -> Tracks -> TrackEntry -> TrackType.
	webmAudio := append([]byte{0x1a, 0x45, 0xdf, 0xa3, 0x80, 0x18, 0x53, 0x80, 0x67, 0x8a, 0x16, 0x54, 0xae, 0x6b, 0x85, 0xae, 0x83}, 0x83, 0x81, 0x02)
	webmVideo := append([]byte{}, webmAudio...)
	webmVideo[len(webmVideo)-1] = 1
	for _, tc := range []struct {
		name       string
		data       []byte
		voice      bool
		kind, mime string
		ok         bool
	}{
		{"safe ordinary WAV", []byte("RIFF\x24\x00\x00\x00WAVEfmt "), false, "file", "audio/wav", true},
		{"recorded WAV", []byte("RIFF\x24\x00\x00\x00WAVEfmt "), true, "voice", "audio/wav", true},
		{"MP4 audio moov at end", sampleMP4("soun"), true, "voice", "audio/mp4", true},
		{"MP4 video", sampleMP4("vide"), false, "file", "video/mp4", true},
		{"MP4 video not voice", sampleMP4("vide"), true, "", "", false},
		{"M4A audio", mediaBox("ftyp", []byte("M4A \x00\x00\x00\x00M4A ")), false, "file", "audio/mp4", true},
		{"WebM audio-only", webmAudio, false, "file", "audio/webm", true},
		{"WebM video", webmVideo, false, "file", "video/webm", true},
		{"Ogg Opus", ogg, false, "file", "audio/ogg", true},
		{"MP3 tagged", []byte("ID3abc"), false, "file", "audio/mpeg", true},
		{"MP3 untagged", []byte{0xff, 0xfb, 0x90, 0x64, 0x00, 0x00}, false, "file", "audio/mpeg", true},
		{"AAC", []byte{0xff, 0xf1, 0x58, 0x40, 0x07, 0xff, 0xfc}, false, "file", "audio/aac", true},
		{"FLAC", []byte("fLaC\x00"), false, "file", "audio/flac", true},
		{"AVIF", mediaBox("ftyp", []byte("avif\x00\x00\x00\x00avif")), false, "image", "image/avif", true},
		{"HTML always download", []byte("<script>alert(1)</script>"), false, "file", "application/octet-stream", true},
		{"SVG always download", []byte("<svg xmlns='http://www.w3.org/2000/svg'><script>alert(1)</script></svg>"), false, "file", "application/octet-stream", true},
		{"HTML not voice", []byte("<html>bad</html>"), true, "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k, m, ok := inspectUpload(tc.data, tc.voice)
			if k != tc.kind || m != tc.mime || ok != tc.ok {
				t.Fatalf("got %q %q %v; want %q %q %v", k, m, ok, tc.kind, tc.mime, tc.ok)
			}
		})
	}
}
