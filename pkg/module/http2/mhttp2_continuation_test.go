/*
 * Licensed to the Apache Software Foundation (ASF) under one or more
 * contributor license agreements.  See the NOTICE file distributed with
 * this work for additional information regarding copyright ownership.
 * The ASF licenses this file to You under the Apache License, Version 2.0
 * (the "License"); you may not use this file except in compliance with
 * the License.  You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package http2

import (
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"testing"
	"time"

	"mosn.io/mosn/pkg/module/http2/hpack"
	"mosn.io/pkg/buffer"
)

func vfEncodeFrame(ftype FrameType, flags Flags, streamID uint32, payload []byte) []byte {
	out := make([]byte, frameHeaderLen+len(payload))
	out[0] = byte(len(payload) >> 16)
	out[1] = byte(len(payload) >> 8)
	out[2] = byte(len(payload))
	out[3] = byte(ftype)
	out[4] = byte(flags)
	binary.BigEndian.PutUint32(out[5:9], streamID)
	copy(out[frameHeaderLen:], payload)
	return out
}

func vfTestHeaderBlock(t *testing.T) []byte {
	t.Helper()
	var buf bytesBuffer
	enc := hpack.NewEncoder(&buf)
	for _, hf := range []hpack.HeaderField{
		{Name: ":method", Value: "GET"},
		{Name: ":scheme", Value: "http"},
		{Name: ":path", Value: "/"},
		{Name: ":authority", Value: "example.com"},
	} {
		if err := enc.WriteField(hf); err != nil {
			t.Fatalf("encode header field: %v", err)
		}
	}
	return append([]byte(nil), buf.b...)
}

type bytesBuffer struct {
	b []byte
}

func (b *bytesBuffer) Write(p []byte) (int, error) {
	b.b = append(b.b, p...)
	return len(p), nil
}

func vfNewTestMFramer(maxHeaderListSize uint32) *MFramer {
	fr := new(MFramer)
	fr.Framer.ReadMetaHeaders = hpack.NewDecoder(initialHeaderTableSize, nil)
	fr.Framer.MaxHeaderListSize = maxHeaderListSize
	fr.Framer.SetMaxReadFrameSize(defaultMaxReadFrameSize)
	return fr
}

func TestMFramerContinuationWithoutEndHeadersTerminates(t *testing.T) {
	data := buffer.NewIoBuffer(0)
	data.Write(vfEncodeFrame(FrameHeaders, 0, 1, vfTestHeaderBlock(t)))
	data.Write(vfEncodeFrame(FrameContinuation, 0, 1, make([]byte, 16384)))

	fr := vfNewTestMFramer(http.DefaultMaxHeaderBytes)
	start := time.Now()
	_, _, err := fr.ReadFrame(context.Background(), data, 0)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("ReadFrame took %v, want a bounded return", elapsed)
	}
	if !errors.Is(err, ErrAGAIN) {
		t.Fatalf("ReadFrame error = %v, want ErrAGAIN", err)
	}
}

func TestMFramerReadMetaFrameWithMultipleContinuations(t *testing.T) {
	block := vfTestHeaderBlock(t)
	if len(block) < 3 {
		t.Fatalf("unexpected short header block: %d", len(block))
	}
	part1 := block[:len(block)/3]
	part2 := block[len(block)/3 : 2*len(block)/3]
	part3 := block[2*len(block)/3:]

	data := buffer.NewIoBuffer(0)
	data.Write(vfEncodeFrame(FrameHeaders, 0, 1, part1))
	data.Write(vfEncodeFrame(FrameContinuation, 0, 1, part2))
	data.Write(vfEncodeFrame(FrameContinuation, FlagContinuationEndHeaders, 1, part3))

	fr := vfNewTestMFramer(http.DefaultMaxHeaderBytes)
	f, size, err := fr.ReadFrame(context.Background(), data, 0)
	if err != nil {
		t.Fatalf("ReadFrame error: %v", err)
	}
	mh, ok := f.(*MetaHeadersFrame)
	if !ok {
		t.Fatalf("ReadFrame returned %T, want *MetaHeadersFrame", f)
	}
	if len(mh.Fields) != 4 {
		t.Fatalf("decoded %d header fields, want 4", len(mh.Fields))
	}
	wantSize := 3*frameHeaderLen + len(block)
	if size != wantSize {
		t.Fatalf("ReadFrame size = %d, want %d", size, wantSize)
	}
	if data.Len() != 0 {
		t.Fatalf("ReadFrame left %d unconsumed bytes, want 0", data.Len())
	}
}

func TestMFramerRejectsTooManyContinuations(t *testing.T) {
	data := buffer.NewIoBuffer(0)
	data.Write(vfEncodeFrame(FrameHeaders, 0, 1, vfTestHeaderBlock(t)))
	for i := 0; i < maxHeaderContinuations+2; i++ {
		data.Write(vfEncodeFrame(FrameContinuation, 0, 1, nil))
	}

	fr := vfNewTestMFramer(http.DefaultMaxHeaderBytes)
	_, _, err := fr.ReadFrame(context.Background(), data, 0)
	var ce ConnectionError
	if !errors.As(err, &ce) || ce != ConnectionError(ErrCodeEnhanceYourCalm) {
		t.Fatalf("ReadFrame error = %v, want ConnectionError(ENHANCE_YOUR_CALM)", err)
	}
}

func TestMFramerRejectsOversizedHeaderBlock(t *testing.T) {
	const maxHeaderListSize = 1024
	data := buffer.NewIoBuffer(0)
	data.Write(vfEncodeFrame(FrameHeaders, 0, 1, vfTestHeaderBlock(t)))
	data.Write(vfEncodeFrame(FrameContinuation, 0, 1, make([]byte, 2*maxHeaderListSize)))

	fr := vfNewTestMFramer(maxHeaderListSize)
	_, _, err := fr.ReadFrame(context.Background(), data, 0)
	var ce ConnectionError
	if !errors.As(err, &ce) || ce != ConnectionError(ErrCodeProtocol) {
		t.Fatalf("ReadFrame error = %v, want ConnectionError(PROTOCOL_ERROR)", err)
	}
}
