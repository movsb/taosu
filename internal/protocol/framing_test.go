package protocol

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"google.golang.org/protobuf/proto"
)

type shortWriter struct{ bytes.Buffer }

func (w *shortWriter) Write(p []byte) (int, error) { return w.Buffer.Write(p[:1]) }
func TestFragmentedFrames(t *testing.T) {
	original := &Response{Version: Version, Sequence: 7, Commit: "你😀", View: &View{Composition: "wq"}}
	var writer shortWriter
	if err := WriteFrame(&writer, original); err != nil {
		t.Fatal(err)
	}
	reader := &oneByteReader{data: writer.Bytes()}
	var got Response
	if err := ReadFrame(reader, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(original, &got) {
		t.Fatalf("%v", &got)
	}
	for n := 0; n < len(writer.Bytes()); n++ {
		if err := ReadFrame(bytes.NewReader(writer.Bytes()[:n]), new(Response)); err == nil {
			t.Fatalf("accepted truncated frame of length %d", n)
		}
	}
}

type oneByteReader struct{ data []byte }

func (r *oneByteReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	p[0], r.data = r.data[0], r.data[1:]
	return 1, nil
}
func TestRejectInvalidSizes(t *testing.T) {
	for _, n := range []uint32{0, MaxFrameSize + 1, ^uint32(0)} {
		var header [4]byte
		binary.BigEndian.PutUint32(header[:], n)
		if err := ReadFrame(bytes.NewReader(header[:]), new(Request)); err == nil {
			t.Fatalf("accepted size %d", n)
		}
	}
}
