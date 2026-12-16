package protocol

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"reflect"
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
	if !reflect.DeepEqual(original, &got) {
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

func TestMalformedBodies(t *testing.T) {
	request, err := Marshal(&Request{Version: Version, Sequence: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range [][]byte{append(append([]byte(nil), request...), 0), append([]byte{2}, request[1:]...)} {
		if err := Unmarshal(body, new(Request)); err == nil {
			t.Fatal("accepted invalid body")
		}
	}
	request[len(request)-11] = 2
	if err := Unmarshal(request, new(Request)); err == nil {
		t.Fatal("accepted invalid bool")
	}
	if _, err := Marshal(&Request{Token: string([]byte{0xff})}); err == nil {
		t.Fatal("accepted invalid UTF-8")
	}
	if _, err := Marshal(&Response{View: &View{Candidates: make([]*Candidate, 6)}}); err == nil {
		t.Fatal("accepted too many candidates")
	}
}

func FuzzDecode(f *testing.F) {
	for _, m := range []any{&Request{Version: Version, Sequence: 1}, &Response{Version: Version, Sequence: 1, View: &View{Composition: "wq"}}} {
		body, err := Marshal(m)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(body)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, m := range []any{new(Request), new(Response)} {
			if Unmarshal(data, m) == nil {
				encoded, err := Marshal(m)
				if err != nil || !bytes.Equal(data, encoded) {
					t.Fatalf("non-canonical message: %x / %v", encoded, err)
				}
			}
		}
	})
}
