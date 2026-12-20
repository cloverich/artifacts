package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// sonyDecryptLUT decodes Sony MakerNote tag 0x9050 bytes.
// Sony encrypts each byte p < 249 as c = (p^3) mod 249 (leaving 249..255 unchanged).
// Because 249 = 3 * 83, phi(249) = 164, and gcd(3, 164) = 1, the map is a bijection
// whose inverse is lut[(p^3) mod 249] = p (equivalently c^55 mod 249).
var sonyDecryptLUT = func() [256]byte {
	var lut [256]byte
	for i := 0; i < 256; i++ {
		if i < 249 {
			lut[(i*i*i)%249] = byte(i)
		} else {
			lut[i] = byte(i)
		}
	}
	return lut
}()

type tagLayout struct {
	Name    string
	Primary int
	Echoes  []int
}

var (
	layout9050a = tagLayout{Name: "Tag9050a", Primary: 0x0032}
	layout9050b = tagLayout{Name: "Tag9050b", Primary: 0x003a, Echoes: []int{0x0050, 0x019f}}
	layout9050c = tagLayout{Name: "Tag9050c", Primary: 0x003a, Echoes: []int{0x0050}}
	layout9050d = tagLayout{Name: "Tag9050d", Primary: 0x000a}
)

var modelLayouts = map[string]tagLayout{
	// Tag9050a — NEX, early Alpha E-mount, SLT
	"NEX-3": layout9050a, "NEX-3N": layout9050a, "NEX-5": layout9050a, "NEX-5N": layout9050a,
	"NEX-5R": layout9050a, "NEX-5T": layout9050a, "NEX-6": layout9050a, "NEX-7": layout9050a,
	"NEX-C3": layout9050a, "NEX-F3": layout9050a,
	"ILCE-3000": layout9050a, "ILCE-3500": layout9050a, "ILCE-5000": layout9050a,
	"ILCE-5100": layout9050a, "ILCE-6000": layout9050a,
	"ILCE-7": layout9050a, "ILCE-7M2": layout9050a, "ILCE-7R": layout9050a, "ILCE-7S": layout9050a,
	"ILCA-68": layout9050a, "ILCA-77M2": layout9050a,
	"SLT-A33": layout9050a, "SLT-A35": layout9050a, "SLT-A37": layout9050a,
	"SLT-A55V": layout9050a, "SLT-A57": layout9050a, "SLT-A58": layout9050a,
	"SLT-A65V": layout9050a, "SLT-A77V": layout9050a, "SLT-A99V": layout9050a,

	// Tag9050b — BIONZ X generation (2015–2021)
	"ILCE-6100": layout9050b, "ILCE-6300": layout9050b, "ILCE-6400": layout9050b,
	"ILCE-6500": layout9050b, "ILCE-6600": layout9050b,
	"ILCE-7C": layout9050b, "ILCE-7M3": layout9050b,
	"ILCE-7RM2": layout9050b, "ILCE-7RM3": layout9050b, "ILCE-7RM3A": layout9050b,
	"ILCE-7RM4": layout9050b, "ILCE-7RM4A": layout9050b, "ILCE-7SM2": layout9050b,
	"ILCE-9": layout9050b, "ILCE-9M2": layout9050b, "ILCA-99M2": layout9050b,
	"ZV-E10": layout9050b, "DSC-RX1RM2": layout9050b,

	// Tag9050c — early BIONZ XR generation
	"ILCE-1": layout9050c, "ILCE-7M4": layout9050c, "ILCE-7RM5": layout9050c,
	"ILCE-7SM3": layout9050c, "ILME-FX3": layout9050c, "ILME-FX30": layout9050c,

	// Tag9050d — 2023+ BIONZ XR generation
	"ILCE-6700": layout9050d, "ILCE-7CM2": layout9050d, "ILCE-7CR": layout9050d,
	"ILCE-9M3": layout9050d, "ILCE-1M2": layout9050d, "ZV-E1": layout9050d, "ZV-E10M2": layout9050d,
}

var ratedShutterLife = map[string]uint32{
	"ILCE-6000": 100000, "ILCE-6100": 200000, "ILCE-6300": 200000,
	"ILCE-6400": 200000, "ILCE-6500": 200000, "ILCE-6600": 200000, "ILCE-6700": 200000,
	"ILCE-7": 200000, "ILCE-7M2": 200000, "ILCE-7M3": 200000, "ILCE-7M4": 200000,
	"ILCE-7C": 200000, "ILCE-7CM2": 200000, "ILCE-7CR": 200000,
	"ILCE-7RM2": 500000, "ILCE-7RM3": 500000, "ILCE-7RM3A": 500000,
	"ILCE-7RM4": 500000, "ILCE-7RM4A": 500000, "ILCE-7RM5": 500000,
	"ILCE-7SM2": 500000, "ILCE-7SM3": 500000,
	"ILCE-9": 500000, "ILCE-9M2": 500000, "ILCE-1": 500000, "ILCE-1M2": 500000,
}

type CounterReading struct {
	OffsetHex string `json:"offset"`
	Label     string `json:"label"`
	Value     uint32 `json:"value"`
}

type Result struct {
	File              string           `json:"file"`
	Container         string           `json:"container"`
	Make              string           `json:"make,omitempty"`
	Model             string           `json:"model,omitempty"`
	Software          string           `json:"software,omitempty"`
	DateTimeOriginal  string           `json:"date_time_original,omitempty"`
	LensModel         string           `json:"lens_model,omitempty"`
	ExposureTime      string           `json:"exposure_time,omitempty"`
	FNumber           string           `json:"f_number,omitempty"`
	ISO               uint32           `json:"iso,omitempty"`
	FocalLength       string           `json:"focal_length,omitempty"`
	EFCS              string           `json:"efcs,omitempty"`
	Tag9050Layout     string           `json:"tag9050_layout"`
	Tag9050Offset     int              `json:"tag9050_file_offset"`
	Tag9050Length     int              `json:"tag9050_length"`
	ShutterCount      uint32           `json:"shutter_count"`
	RatedShutterLife  uint32           `json:"rated_shutter_life,omitempty"`
	EchoCounters      []CounterReading `json:"echo_counters,omitempty"`
	RawTag9050Bytes   []byte           `json:"-"`
	DecryptedTag9050  []byte           `json:"-"`
}

type ifdEntry struct {
	tag       uint16
	typ       uint16
	count     uint32
	valOrOff  uint32
	valField  int
}

func main() {
	jsonOut := flag.Bool("json", false, "output JSON")
	hexOut := flag.Bool("hex", false, "show encrypted vs decrypted Tag 0x9050 bytes around the counter")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [flags] <photo.ARW|JPG|HIF> [...]\n\n", filepath.Base(os.Args[0]))
		fmt.Fprintln(os.Stderr, "Reads the Sony mechanical shutter count from unedited ARW, JPEG, or HIF files.")
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}

	var results []*Result
	var hadErr bool
	for _, path := range flag.Args() {
		res, err := parseFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
			hadErr = true
			continue
		}
		results = append(results, res)
	}

	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if len(results) == 1 {
			_ = enc.Encode(results[0])
		} else {
			_ = enc.Encode(results)
		}
	} else {
		for i, res := range results {
			if i > 0 {
				fmt.Println()
			}
			printResult(os.Stdout, res, *hexOut)
		}
	}

	if hadErr {
		os.Exit(1)
	}
}

func parseFile(path string) (*Result, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	// Fast path: EXIF + MakerNote usually sit in the first ~100 KiB even on 25-100 MiB RAWs.
	const headRead = 4 << 20
	head, err := io.ReadAll(io.LimitReader(f, headRead))
	if err != nil {
		return nil, err
	}
	res, err := ParseBytes(head)
	if err == nil {
		res.File = path
		return res, nil
	}

	// Fallback: if EXIF sits deeper in the file (e.g. trailing HIF meta box), read the rest.
	rest, readErr := io.ReadAll(f)
	if readErr != nil || len(rest) == 0 {
		return nil, err
	}
	full := append(head, rest...)
	res, err = ParseBytes(full)
	if err != nil {
		return nil, err
	}
	res.File = path
	return res, nil
}

func ParseBytes(data []byte) (*Result, error) {
	tiffBase, container, err := findTIFF(data)
	if err != nil {
		return nil, err
	}
	tiff := data[tiffBase:]
	if len(tiff) < 8 {
		return nil, errors.New("truncated TIFF header")
	}

	var order binary.ByteOrder
	switch string(tiff[0:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return nil, errors.New("invalid TIFF byte-order marker")
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return nil, errors.New("invalid TIFF magic number")
	}

	ifd0Off := int(order.Uint32(tiff[4:8]))
	ifd0, err := readIFD(tiff, order, ifd0Off)
	if err != nil {
		return nil, fmt.Errorf("reading IFD0: %w", err)
	}

	res := &Result{
		Container: container,
		Make:      readASCII(tiff, ifd0[0x010f]),
		Model:     readASCII(tiff, ifd0[0x0110]),
		Software:  readASCII(tiff, ifd0[0x0131]),
	}

	exifPtr, ok := ifd0[0x8769]
	if !ok {
		return nil, errors.New("missing ExifIFD (0x8769) — file may be stripped")
	}
	exifIFD, err := readIFD(tiff, order, int(exifPtr.valOrOff))
	if err != nil {
		return nil, fmt.Errorf("reading ExifIFD: %w", err)
	}

	res.DateTimeOriginal = readASCII(tiff, exifIFD[0x9003])
	if res.DateTimeOriginal == "" {
		res.DateTimeOriginal = readASCII(tiff, ifd0[0x0132])
	}
	res.LensModel = readASCII(tiff, exifIFD[0xa434])
	res.ExposureTime = formatExposure(tiff, order, exifIFD[0x829a])
	res.FNumber = formatFNumber(tiff, order, exifIFD[0x829d])
	if iso, ok := readUint(tiff, order, exifIFD[0x8827]); ok {
		res.ISO = iso
	}
	res.FocalLength = formatFocalLength(tiff, order, exifIFD[0x920a], exifIFD[0xa405])

	mnEntry, ok := exifIFD[0x927c]
	if !ok {
		return nil, errors.New("missing MakerNote (0x927c) — photo editors strip Sony MakerNotes on export")
	}
	mnOff := int(mnEntry.valOrOff)
	if mnOff < 0 || mnOff+12 > len(tiff) {
		return nil, errors.New("MakerNote offset out of bounds")
	}

	mnIFDOff := mnOff
	if bytes.HasPrefix(tiff[mnOff:], []byte("SONY DSC \x00\x00\x00")) || bytes.HasPrefix(tiff[mnOff:], []byte("SONY CAM \x00\x00\x00")) {
		mnIFDOff += 12
	}

	mnIFD, err := readIFD(tiff, order, mnIFDOff)
	if err != nil {
		return nil, fmt.Errorf("reading Sony MakerNote IFD: %w", err)
	}

	if efcs, ok := readUint(tiff, order, mnIFD[0x201a]); ok {
		if efcs == 1 {
			res.EFCS = "On"
		} else if efcs == 0 {
			res.EFCS = "Off"
		}
	}

	tag9050, ok := mnIFD[0x9050]
	if !ok {
		return nil, errors.New("missing Sony Tag 0x9050 — camera model may not record shutter count or metadata was stripped")
	}

	rawOff := int(tag9050.valOrOff)
	rawLen := int(tag9050.count)
	if rawOff < 0 || rawLen <= 0 || rawOff+rawLen > len(tiff) {
		// Fallback: some tools rewrite MakerNote offsets relative to MakerNote start
		altOff := mnOff + rawOff
		if altOff >= 0 && altOff+rawLen <= len(tiff) {
			rawOff = altOff
		} else {
			return nil, errors.New("Sony Tag 0x9050 data out of bounds")
		}
	}

	raw := append([]byte(nil), tiff[rawOff:rawOff+rawLen]...)
	dec := decryptSony9050(raw)

	res.Tag9050Offset = tiffBase + rawOff
	res.Tag9050Length = rawLen
	res.RawTag9050Bytes = raw
	res.DecryptedTag9050 = dec

	layout, known := modelLayouts[strings.TrimSpace(res.Model)]
	if !known {
		layout = guessLayout(dec)
	}
	res.Tag9050Layout = layout.Name

	if layout.Primary+4 > len(dec) {
		return nil, fmt.Errorf("Tag 0x9050 (%d bytes) too short for %s offset 0x%04x", len(dec), layout.Name, layout.Primary)
	}
	res.ShutterCount = binary.LittleEndian.Uint32(dec[layout.Primary : layout.Primary+4])

	for idx, off := range layout.Echoes {
		if off+4 <= len(dec) {
			res.EchoCounters = append(res.EchoCounters, CounterReading{
				OffsetHex: fmt.Sprintf("0x%04x", off),
				Label:     fmt.Sprintf("ShutterCount%d", idx+2),
				Value:     binary.LittleEndian.Uint32(dec[off : off+4]),
			})
		}
	}
	if rated, ok := ratedShutterLife[strings.TrimSpace(res.Model)]; ok {
		res.RatedShutterLife = rated
	}
	return res, nil
}

func decryptSony9050(raw []byte) []byte {
	out := make([]byte, len(raw))
	for i, b := range raw {
		out[i] = sonyDecryptLUT[b]
	}
	return out
}

func guessLayout(dec []byte) tagLayout {
	// Prefer Tag9050b if 0x003a matches 0x0050 and is non-zero.
	if len(dec) >= 0x54 {
		a := binary.LittleEndian.Uint32(dec[0x3a:0x3e])
		b := binary.LittleEndian.Uint32(dec[0x50:0x54])
		if a > 0 && a == b {
			return tagLayout{Name: "Tag9050b (inferred)", Primary: 0x003a, Echoes: []int{0x0050, 0x019f}}
		}
		if a > 0 && a < 5_000_000 {
			return tagLayout{Name: "Tag9050b/c (inferred)", Primary: 0x003a}
		}
	}
	if len(dec) >= 0x36 {
		if v := binary.LittleEndian.Uint32(dec[0x32:0x36]); v > 0 && v < 5_000_000 {
			return tagLayout{Name: "Tag9050a (inferred)", Primary: 0x0032}
		}
	}
	if len(dec) >= 0x0e {
		if v := binary.LittleEndian.Uint32(dec[0x0a:0x0e]); v > 0 && v < 5_000_000 {
			return tagLayout{Name: "Tag9050d (inferred)", Primary: 0x000a}
		}
	}
	return tagLayout{Name: "Tag9050b (fallback)", Primary: 0x003a}
}

func findTIFF(data []byte) (int, string, error) {
	if len(data) < 12 {
		return 0, "", errors.New("file too small")
	}
	// TIFF / Sony ARW
	if (data[0] == 'I' && data[1] == 'I' && data[2] == 0x2a && data[3] == 0x00) ||
		(data[0] == 'M' && data[1] == 'M' && data[2] == 0x00 && data[3] == 0x2a) {
		return 0, "ARW / TIFF", nil
	}
	// JPEG
	if data[0] == 0xff && data[1] == 0xd8 {
		pos := 2
		for pos+4 <= len(data) {
			if data[pos] != 0xff {
				break
			}
			for pos < len(data) && data[pos] == 0xff {
				pos++
			}
			if pos >= len(data) {
				break
			}
			marker := data[pos]
			pos++
			if marker == 0xd9 || marker == 0xda { // EOI or SOS
				break
			}
			if pos+2 > len(data) {
				break
			}
			segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
			if segLen < 2 || pos+segLen > len(data) {
				break
			}
			payload := data[pos+2 : pos+segLen]
			if marker == 0xe1 && len(payload) > 14 && bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
				return pos + 2 + 6, "JPEG", nil
			}
			pos += segLen
		}
		return 0, "", errors.New("JPEG has no EXIF APP1 segment")
	}
	// HEIF / Sony HIF (ISO BMFF)
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		needle := []byte("Exif\x00\x00")
		for idx := 0; idx < len(data)-14; {
			found := bytes.Index(data[idx:], needle)
			if found == -1 {
				break
			}
			cand := idx + found + len(needle)
			if cand+8 <= len(data) &&
				((data[cand] == 'I' && data[cand+1] == 'I' && data[cand+2] == 0x2a && data[cand+3] == 0x00) ||
					(data[cand] == 'M' && data[cand+1] == 'M' && data[cand+2] == 0x00 && data[cand+3] == 0x2a)) {
				return cand, "HIF / HEIF", nil
			}
			idx = cand
		}
		return 0, "", errors.New("HEIF/HIF has no embedded EXIF TIFF block in first 4 MiB")
	}
	return 0, "", errors.New("unsupported file format (expected Sony ARW, JPEG, or HIF)")
}

func readIFD(buf []byte, order binary.ByteOrder, offset int) (map[uint16]ifdEntry, error) {
	if offset < 0 || offset+2 > len(buf) {
		return nil, fmt.Errorf("IFD offset %d out of bounds", offset)
	}
	count := int(order.Uint16(buf[offset : offset+2]))
	if count == 0 || count > 2048 || offset+2+count*12 > len(buf) {
		return nil, fmt.Errorf("invalid IFD entry count %d at offset %d", count, offset)
	}
	entries := make(map[uint16]ifdEntry, count)
	for i := 0; i < count; i++ {
		off := offset + 2 + i*12
		e := ifdEntry{
			tag:      order.Uint16(buf[off : off+2]),
			typ:      order.Uint16(buf[off+2 : off+4]),
			count:    order.Uint32(buf[off+4 : off+8]),
			valOrOff: order.Uint32(buf[off+8 : off+12]),
			valField: off + 8,
		}
		entries[e.tag] = e
	}
	return entries, nil
}

func readASCII(buf []byte, e ifdEntry) string {
	if e.count == 0 {
		return ""
	}
	var start int
	if e.count <= 4 {
		start = e.valField
	} else {
		start = int(e.valOrOff)
	}
	end := start + int(e.count)
	if start < 0 || end > len(buf) {
		return ""
	}
	return strings.TrimSpace(strings.TrimRight(string(buf[start:end]), "\x00"))
}

func readUint(buf []byte, order binary.ByteOrder, e ifdEntry) (uint32, bool) {
	if e.count == 0 {
		return 0, false
	}
	switch e.typ {
	case 3: // SHORT
		return uint32(order.Uint16(buf[e.valField : e.valField+2])), true
	case 4: // LONG
		return order.Uint32(buf[e.valField : e.valField+4]), true
	default:
		return 0, false
	}
}

func readRational(buf []byte, order binary.ByteOrder, e ifdEntry) (uint32, uint32, bool) {
	if e.count == 0 || e.typ != 5 {
		return 0, 0, false
	}
	off := int(e.valOrOff)
	if off < 0 || off+8 > len(buf) {
		return 0, 0, false
	}
	num := order.Uint32(buf[off : off+4])
	den := order.Uint32(buf[off+4 : off+8])
	if den == 0 {
		return 0, 0, false
	}
	return num, den, true
}

func formatExposure(buf []byte, order binary.ByteOrder, e ifdEntry) string {
	num, den, ok := readRational(buf, order, e)
	if !ok {
		return ""
	}
	if num == 0 {
		return "0s"
	}
	if num < den && den%num == 0 {
		return fmt.Sprintf("1/%ds", den/num)
	}
	sec := float64(num) / float64(den)
	if sec < 1 {
		return fmt.Sprintf("1/%.0fs", 1/sec)
	}
	return fmt.Sprintf("%.1fs", sec)
}

func formatFNumber(buf []byte, order binary.ByteOrder, e ifdEntry) string {
	num, den, ok := readRational(buf, order, e)
	if !ok {
		return ""
	}
	return fmt.Sprintf("f/%.1f", float64(num)/float64(den))
}

func formatFocalLength(buf []byte, order binary.ByteOrder, fl, fl35 ifdEntry) string {
	num, den, ok := readRational(buf, order, fl)
	if !ok {
		return ""
	}
	mm := float64(num) / float64(den)
	out := fmt.Sprintf("%.1fmm", mm)
	if eq, ok := readUint(buf, order, fl35); ok && eq > 0 {
		out += fmt.Sprintf(" (%dmm eq.)", eq)
	}
	return out
}

func formatInt(n uint32) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
	}
	for i := rem; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func printResult(w io.Writer, res *Result, showHex bool) {
	fmt.Fprintf(w, "File:          %s (%s)\n", res.File, res.Container)
	if res.Model != "" {
		cam := res.Model
		if res.Software != "" && res.Software != res.Model {
			cam += " (" + res.Software + ")"
		}
		fmt.Fprintf(w, "Camera:        %s\n", cam)
	}
	if res.LensModel != "" {
		fmt.Fprintf(w, "Lens:          %s\n", res.LensModel)
	}
	if res.DateTimeOriginal != "" {
		fmt.Fprintf(w, "Shot:          %s\n", res.DateTimeOriginal)
	}
	var shot []string
	if res.FocalLength != "" {
		shot = append(shot, res.FocalLength)
	}
	if res.FNumber != "" {
		shot = append(shot, res.FNumber)
	}
	if res.ExposureTime != "" {
		shot = append(shot, res.ExposureTime)
	}
	if res.ISO > 0 {
		shot = append(shot, fmt.Sprintf("ISO %d", res.ISO))
	}
	if res.EFCS != "" {
		shot = append(shot, "EFCS "+res.EFCS)
	}
	if len(shot) > 0 {
		fmt.Fprintf(w, "Exposure:      %s\n", strings.Join(shot, " · "))
	}

	lifeNote := ""
	if res.RatedShutterLife > 0 {
		pct := float64(res.ShutterCount) / float64(res.RatedShutterLife) * 100
		lifeNote = fmt.Sprintf(" (%.1f%% of %s rated)", pct, formatInt(res.RatedShutterLife))
	}
	fmt.Fprintf(w, "Shutter Count: %s%s\n", formatInt(res.ShutterCount), lifeNote)
	fmt.Fprintf(w, "Source:        MakerNote Tag 0x9050 -> %s @ offset %d (%d bytes)\n",
		res.Tag9050Layout, res.Tag9050Offset, res.Tag9050Length)

	if len(res.EchoCounters) > 0 {
		parts := make([]string, 0, len(res.EchoCounters))
		for _, c := range res.EchoCounters {
			parts = append(parts, fmt.Sprintf("%s@%s=%s", c.Label, c.OffsetHex, formatInt(c.Value)))
		}
		fmt.Fprintf(w, "Echoes:        %s\n", strings.Join(parts, ", "))
	}

	if showHex && len(res.RawTag9050Bytes) >= 0x40 {
		layout, ok := modelLayouts[strings.TrimSpace(res.Model)]
		off := 0x003a
		if ok {
			off = layout.Primary
		}
		if off+4 <= len(res.RawTag9050Bytes) {
			fmt.Fprintf(w, "Cipher bytes:  0x%04x raw=% x -> inv(p^3 mod 249) -> dec=% x -> %d\n",
				off, res.RawTag9050Bytes[off:off+4], res.DecryptedTag9050[off:off+4], res.ShutterCount)
		}
	}
}
