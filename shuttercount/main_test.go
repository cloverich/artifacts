package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func encryptByte(b byte) byte {
	if b >= 249 {
		return b
	}
	// Sony's actual forward cipher: c = (p^3) mod 249.
	p := int(b)
	return byte((p * p * p) % 249)
}

func encryptSony9050(plain []byte) []byte {
	out := make([]byte, len(plain))
	for i, b := range plain {
		out[i] = encryptByte(b)
	}
	return out
}

func buildSyntheticSonyTIFF(model string, plain9050 []byte, withSonyHeader bool) []byte {
	var buf bytes.Buffer
	buf.WriteString("II")
	_ = binary.Write(&buf, binary.LittleEndian, uint16(42))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(8)) // IFD0 at 8

	// IFD0: Make, Model, ExifIFD
	modelBytes := append([]byte(model), 0)
	makeBytes := []byte("SONY\x00")
	// Layout:
	// 8: IFD0 (2 + 3*12 + 4 = 42 bytes -> ends at 50)
	// 50: Make (5 bytes -> padded to 56)
	// 56: Model (len -> padded)
	makeOff := uint32(50)
	modelOff := uint32(56)
	exifOff := modelOff + uint32(len(modelBytes))
	if exifOff%2 == 1 {
		exifOff++
	}
	// ExifIFD: 1 entry (MakerNote) -> 2 + 12 + 4 = 18 bytes
	mnOff := exifOff + 18
	mnHeaderLen := uint32(0)
	if withSonyHeader {
		mnHeaderLen = 12
	}
	// MakerNote IFD: 2 entries (0x201a EFCS, 0x9050) -> 2 + 24 + 4 = 30 bytes
	tag9050Off := mnOff + mnHeaderLen + 30

	writeEntry := func(tag, typ uint16, cnt, val uint32) {
		_ = binary.Write(&buf, binary.LittleEndian, tag)
		_ = binary.Write(&buf, binary.LittleEndian, typ)
		_ = binary.Write(&buf, binary.LittleEndian, cnt)
		_ = binary.Write(&buf, binary.LittleEndian, val)
	}

	// IFD0
	_ = binary.Write(&buf, binary.LittleEndian, uint16(3))
	writeEntry(0x010f, 2, uint32(len(makeBytes)), makeOff)
	writeEntry(0x0110, 2, uint32(len(modelBytes)), modelOff)
	writeEntry(0x8769, 4, 1, exifOff)
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))

	buf.Write(makeBytes)
	buf.WriteByte(0) // align to 56
	buf.Write(modelBytes)
	if uint32(buf.Len()) < exifOff {
		buf.WriteByte(0)
	}

	// ExifIFD
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	writeEntry(0x927c, 7, mnHeaderLen+30+uint32(len(plain9050)), mnOff)
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))

	// MakerNote
	if withSonyHeader {
		buf.WriteString("SONY DSC \x00\x00\x00")
	}
	_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
	writeEntry(0x201a, 4, 1, 1) // EFCS On
	writeEntry(0x9050, 7, uint32(len(plain9050)), tag9050Off)
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))

	buf.Write(encryptSony9050(plain9050))
	return buf.Bytes()
}

func wrapJPEG(tiff []byte) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0xff, 0xd8, 0xff, 0xe1})
	segLen := uint16(2 + 6 + len(tiff))
	_ = binary.Write(&buf, binary.BigEndian, segLen)
	buf.WriteString("Exif\x00\x00")
	buf.Write(tiff)
	buf.Write([]byte{0xff, 0xd9})
	return buf.Bytes()
}

func TestSonyCipherBijection(t *testing.T) {
	for i := 0; i < 256; i++ {
		b := byte(i)
		if got := sonyDecryptLUT[encryptByte(b)]; got != b {
			t.Fatalf("round-trip failed for 0x%02x: got 0x%02x", b, got)
		}
	}
	// Regression check against known Sony Tag 0x9050 ciphertext bytes:
	// 0x13^3 mod 249 = 0x88, 0x19^3 mod 249 = 0xbb -> little-endian 0x00001913 = 6419.
	if got := sonyDecryptLUT[0x88]; got != 0x13 {
		t.Fatalf("sonyDecryptLUT[0x88] = 0x%02x, want 0x13", got)
	}
	if got := sonyDecryptLUT[0xbb]; got != 0x19 {
		t.Fatalf("sonyDecryptLUT[0xbb] = 0x%02x, want 0x19", got)
	}
}

func TestParseLayoutsAndContainers(t *testing.T) {
	cases := []struct {
		name           string
		model          string
		offset         int
		echoOffsets    []int
		wantCount      uint32
		wantLayout     string
		jpeg           bool
		withSonyHeader bool
	}{
		{"a6400 ARW Tag9050b", "ILCE-6400", 0x003a, []int{0x0050, 0x019f}, 6419, "Tag9050b", false, false},
		{"a6000 JPEG Tag9050a", "ILCE-6000", 0x0032, nil, 12345, "Tag9050a", true, true},
		{"a7M4 ARW Tag9050c", "ILCE-7M4", 0x003a, []int{0x0050}, 9876, "Tag9050c", false, false},
		{"a6700 JPEG Tag9050d", "ILCE-6700", 0x000a, nil, 4321, "Tag9050d", true, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plain := make([]byte, 0x200)
			binary.LittleEndian.PutUint32(plain[tc.offset:tc.offset+4], tc.wantCount)
			for _, echo := range tc.echoOffsets {
				binary.LittleEndian.PutUint32(plain[echo:echo+4], tc.wantCount)
			}
			raw := buildSyntheticSonyTIFF(tc.model, plain, tc.withSonyHeader)
			if tc.jpeg {
				raw = wrapJPEG(raw)
			}
			res, err := ParseBytes(raw)
			if err != nil {
				t.Fatalf("ParseBytes failed: %v", err)
			}
			if res.ShutterCount != tc.wantCount {
				t.Fatalf("ShutterCount = %d, want %d", res.ShutterCount, tc.wantCount)
			}
			if res.Tag9050Layout != tc.wantLayout {
				t.Fatalf("Layout = %q, want %q", res.Tag9050Layout, tc.wantLayout)
			}
			if res.EFCS != "On" {
				t.Fatalf("EFCS = %q, want On", res.EFCS)
			}
		})
	}
}
