package library

// small read-only tag readers for the formats in a normal music folder.
// only what muon shows is read: names, numbers, length and the cover.

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Tags is what one file says about itself.
type Tags struct {
	Title, Artist, AlbumArtist, Album, Genre string
	Track, Disc, Year                        int
	Seconds                                  float64
	Picture                                  []byte // only filled when asked for
}

const maxBlock = 32 << 20 // nothing sensible is bigger than this

var errNotAudio = errors.New("not a file muon understands")

// ReadTags opens a file read-only and reads its tags. picture also loads the cover.
func ReadTags(path string, picture bool) (t Tags, err error) {
	f, err := os.Open(path)
	if err != nil {
		return t, err
	}
	defer f.Close()
	defer func() { // a broken file must not take muon down with it
		if r := recover(); r != nil {
			err = fmt.Errorf("damaged file: %v", r)
		}
	}()
	info, err := f.Stat()
	if err != nil {
		return t, err
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".flac":
		err = readFLAC(f, &t, picture)
	case ".ogg", ".opus":
		err = readOgg(f, info.Size(), &t, picture)
	case ".mp3":
		err = readMP3(f, info.Size(), &t, picture)
	case ".m4a":
		err = readMP4(f, info.Size(), &t, picture)
	case ".wav":
		err = readWAV(f, &t)
	case ".wv": // playable, but no tag reader yet
	default:
		err = errNotAudio
	}
	return t, err
}

// set puts one vorbis-style field in place. the first value wins
func (t *Tags) set(key, value string) {
	value = strings.TrimSpace(strings.TrimRight(value, "\x00"))
	if value == "" {
		return
	}
	text := func(dst *string) {
		if *dst == "" {
			*dst = value
		}
	}
	number := func(dst *int, digits int) {
		if *dst == 0 {
			*dst = leadingNumber(value, digits)
		}
	}
	switch strings.ToUpper(key) {
	case "TITLE":
		text(&t.Title)
	case "ARTIST":
		text(&t.Artist)
	case "ALBUMARTIST", "ALBUM ARTIST":
		text(&t.AlbumArtist)
	case "ALBUM":
		text(&t.Album)
	case "GENRE":
		text(&t.Genre)
	case "TRACKNUMBER":
		number(&t.Track, 4)
	case "DISCNUMBER":
		number(&t.Disc, 3)
	case "DATE", "YEAR", "ORIGINALDATE":
		number(&t.Year, 4)
	}
}

// leadingNumber turns "3/12" into 3 and "2019-05-01" into 2019.
func leadingNumber(s string, digits int) int {
	end := 0
	for end < len(s) && end < digits && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	n, _ := strconv.Atoi(s[:end])
	return n
}

func (t *Tags) vorbisComments(b []byte, picture bool) {
	next := func() ([]byte, bool) {
		if len(b) < 4 {
			return nil, false
		}
		n := int(binary.LittleEndian.Uint32(b))
		if n < 0 || n > len(b)-4 {
			return nil, false
		}
		v := b[4 : 4+n]
		b = b[4+n:]
		return v, true
	}
	if _, ok := next(); !ok || len(b) < 4 { // the encoder's name
		return
	}
	count := int(binary.LittleEndian.Uint32(b))
	b = b[4:]
	for range count {
		entry, ok := next()
		if !ok {
			return
		}
		key, value, found := strings.Cut(string(entry), "=")
		if !found {
			continue
		}
		if strings.EqualFold(key, "METADATA_BLOCK_PICTURE") {
			if picture && t.Picture == nil {
				if raw, err := base64.StdEncoding.DecodeString(value); err == nil {
					t.Picture = flacPicture(raw)
				}
			}
			continue
		}
		t.set(key, value)
	}
}

func flacPicture(b []byte) []byte {
	skip := func(n int) { b = b[n:] }
	skip(4) // picture type
	skip(4 + int(binary.BigEndian.Uint32(b)))
	skip(4 + int(binary.BigEndian.Uint32(b)))
	skip(16) // size and colours
	n := int(binary.BigEndian.Uint32(b))
	return b[4 : 4+n]
}

func readFLAC(f io.ReadSeeker, t *Tags, picture bool) error {
	if err := skipID3(f); err != nil {
		return err
	}
	head := make([]byte, 4)
	if _, err := io.ReadFull(f, head); err != nil || string(head) != "fLaC" {
		return errNotAudio
	}
	for {
		if _, err := io.ReadFull(f, head); err != nil {
			return err
		}
		kind, last := head[0]&0x7f, head[0]&0x80 != 0
		size := int(head[1])<<16 | int(head[2])<<8 | int(head[3])
		if kind == 0 || kind == 4 || (kind == 6 && picture && t.Picture == nil) {
			b := make([]byte, size)
			if _, err := io.ReadFull(f, b); err != nil {
				return err
			}
			switch kind {
			case 0: // stream info: 20 bits of rate, 36 bits of sample count
				bits := binary.BigEndian.Uint64(b[10:18])
				if rate := bits >> 44; rate > 0 {
					t.Seconds = float64(bits&(1<<36-1)) / float64(rate)
				}
			case 4:
				t.vorbisComments(b, picture)
			case 6:
				t.Picture = flacPicture(b)
			}
		} else if _, err := f.Seek(int64(size), io.SeekCurrent); err != nil {
			return err
		}
		if last {
			return nil
		}
	}
}

// readOgg handles vorbis and opus: the first packet says which, the second holds the tags.
func readOgg(f io.ReadSeeker, size int64, t *Tags, picture bool) error {
	var packets [][]byte
	var packet []byte
	var serial uint32
	head := make([]byte, 27)
	for first := true; len(packets) < 2; first = false {
		if _, err := io.ReadFull(f, head); err != nil || string(head[:4]) != "OggS" {
			return errNotAudio
		}
		table := make([]byte, head[26])
		if _, err := io.ReadFull(f, table); err != nil {
			return err
		}
		id := binary.LittleEndian.Uint32(head[14:])
		if first {
			serial = id
		}
		for _, n := range table {
			part := make([]byte, n)
			if _, err := io.ReadFull(f, part); err != nil {
				return err
			}
			if id != serial {
				continue
			}
			packet = append(packet, part...)
			if len(packet) > maxBlock {
				return errors.New("tags are too big")
			}
			if n < 255 {
				packets = append(packets, packet)
				packet = nil
			}
		}
	}

	var rate, preskip float64
	switch id, tags := packets[0], packets[1]; {
	case bytes.HasPrefix(id, []byte("OpusHead")):
		rate, preskip = 48000, float64(binary.LittleEndian.Uint16(id[10:]))
		t.vorbisComments(tags[8:], picture)
	case bytes.HasPrefix(id, []byte("\x01vorbis")):
		rate = float64(binary.LittleEndian.Uint32(id[12:]))
		t.vorbisComments(tags[7:], picture)
	default:
		return errNotAudio
	}

	// the last page says how many samples there were
	from := max(0, size-128<<10)
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return err
	}
	tail, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	for i := len(tail); rate > 0; {
		i = bytes.LastIndex(tail[:i], []byte("OggS"))
		if i < 0 {
			break
		}
		if i+27 <= len(tail) && binary.LittleEndian.Uint32(tail[i+14:]) == serial {
			if samples := int64(binary.LittleEndian.Uint64(tail[i+6:])); samples > 0 {
				t.Seconds = max(0, (float64(samples)-preskip)/rate)
				break
			}
		}
	}
	return nil
}

func synchsafe(b []byte) int {
	return int(b[0]&0x7f)<<21 | int(b[1]&0x7f)<<14 | int(b[2]&0x7f)<<7 | int(b[3]&0x7f)
}

// skipID3 leaves f just past an id3v2 tag, or at the start if there is none.
func skipID3(f io.ReadSeeker) error {
	head := make([]byte, 10)
	if _, err := io.ReadFull(f, head); err != nil {
		return err
	}
	at := int64(0)
	if string(head[:3]) == "ID3" {
		at = int64(10 + synchsafe(head[6:]))
	}
	_, err := f.Seek(at, io.SeekStart)
	return err
}

var id3Names = map[string]string{
	"TIT2": "TITLE", "TPE1": "ARTIST", "TPE2": "ALBUMARTIST", "TALB": "ALBUM", "TCON": "GENRE",
	"TRCK": "TRACKNUMBER", "TPOS": "DISCNUMBER", "TDRC": "DATE", "TYER": "DATE",
	"TT2": "TITLE", "TP1": "ARTIST", "TP2": "ALBUMARTIST", "TAL": "ALBUM", "TCO": "GENRE",
	"TRK": "TRACKNUMBER", "TPA": "DISCNUMBER", "TYE": "DATE",
}

// id3Text decodes a text frame. several values are split by zeros, the first is kept
func id3Text(encoding byte, b []byte) string {
	switch encoding {
	case 1, 2: // utf-16
		order := binary.ByteOrder(binary.BigEndian)
		if len(b) >= 2 && b[0] == 0xff && b[1] == 0xfe {
			order, b = binary.LittleEndian, b[2:]
		} else if len(b) >= 2 && b[0] == 0xfe && b[1] == 0xff {
			b = b[2:]
		}
		var units []uint16
		for ; len(b) >= 2 && order.Uint16(b) != 0; b = b[2:] {
			units = append(units, order.Uint16(b))
		}
		return string(utf16.Decode(units))
	}
	b, _, _ = bytes.Cut(b, []byte{0})
	if encoding == 3 {
		return string(b)
	}
	runes := make([]rune, len(b)) // latin-1
	for i, c := range b {
		runes[i] = rune(c)
	}
	return string(runes)
}

func unsync(b []byte) []byte { return bytes.ReplaceAll(b, []byte{0xff, 0}, []byte{0xff}) }

func readID3v2(f io.ReadSeeker, t *Tags, picture bool) (end int64, err error) {
	head := make([]byte, 10)
	if _, err := io.ReadFull(f, head); err != nil {
		return 0, err
	}
	if string(head[:3]) != "ID3" {
		return 0, nil
	}
	version, flags, size := head[3], head[5], synchsafe(head[6:])
	if size > maxBlock {
		return 0, errors.New("tags are too big")
	}
	b := make([]byte, size)
	n, _ := io.ReadFull(f, b) // a cut-off tag still has its first frames
	b = b[:n]
	if flags&0x80 != 0 && version < 4 {
		b = unsync(b)
	}
	if flags&0x40 != 0 && version > 2 && len(b) > 4 { // extended header
		skip := int(binary.BigEndian.Uint32(b)) + 4
		if version == 4 {
			skip = synchsafe(b)
		}
		b = b[min(skip, len(b)):]
	}
	idLen, headLen := 4, 10
	if version == 2 {
		idLen, headLen = 3, 6
	}
	for len(b) > headLen && b[0] != 0 {
		id := string(b[:idLen])
		var frame int
		var format byte
		switch version {
		case 2:
			frame = int(b[3])<<16 | int(b[4])<<8 | int(b[5])
		case 3:
			frame = int(binary.BigEndian.Uint32(b[4:]))
		default:
			frame, format = synchsafe(b[4:]), b[9]
		}
		if frame <= 0 || frame > len(b)-headLen {
			break
		}
		body := b[headLen : headLen+frame]
		b = b[headLen+frame:]
		if format&0x02 != 0 {
			body = unsync(body)
		}
		if format&0x01 != 0 && len(body) > 4 {
			body = body[4:]
		}
		if len(body) < 2 {
			continue
		}
		if name, ok := id3Names[id]; ok {
			value := id3Text(body[0], body[1:])
			if name == "GENRE" {
				value = id3Genre(value)
			}
			t.set(name, value)
		} else if (id == "APIC" || id == "PIC") && picture && t.Picture == nil {
			t.Picture = apic(body, id == "PIC")
		}
	}
	return int64(10 + size), nil
}

func apic(b []byte, old bool) []byte {
	encoding, rest := b[0], b[1:]
	if old {
		rest = rest[3:] // "JPG" or "PNG"
	} else {
		_, rest, _ = bytes.Cut(rest, []byte{0}) // mime type
	}
	rest = rest[1:] // picture type
	if encoding == 1 || encoding == 2 {
		for len(rest) >= 2 && (rest[0] != 0 || rest[1] != 0) {
			rest = rest[2:]
		}
		return rest[2:]
	}
	_, rest, _ = bytes.Cut(rest, []byte{0})
	return rest
}

// the old numbered genres, in order
var numberedGenres = strings.Split("Blues|Classic Rock|Country|Dance|Disco|Funk|Grunge|Hip-Hop|Jazz|Metal|New Age|Oldies|Other|Pop|R&B|Rap|Reggae|Rock|Techno|Industrial|Alternative|Ska|Death Metal|Pranks|Soundtrack|Euro-Techno|Ambient|Trip-Hop|Vocal|Jazz+Funk|Fusion|Trance|Classical|Instrumental|Acid|House|Game|Sound Clip|Gospel|Noise|Alternative Rock|Bass|Soul|Punk|Space|Meditative|Instrumental Pop|Instrumental Rock|Ethnic|Gothic|Darkwave|Techno-Industrial|Electronic|Pop-Folk|Eurodance|Dream|Southern Rock|Comedy|Cult|Gangsta|Top 40|Christian Rap|Pop/Funk|Jungle|Native American|Cabaret|New Wave|Psychedelic|Rave|Showtunes|Trailer|Lo-Fi|Tribal|Acid Punk|Acid Jazz|Polka|Retro|Musical|Rock & Roll|Hard Rock", "|")

// id3Genre turns "(17)" or "17" into "Rock".
func id3Genre(s string) string {
	number, rest, _ := strings.Cut(strings.TrimPrefix(s, "("), ")")
	if n, err := strconv.Atoi(number); err == nil && n >= 0 && n < len(numberedGenres) {
		if rest != "" {
			return rest
		}
		return numberedGenres[n]
	}
	return s
}

func readMP3(f io.ReadSeeker, size int64, t *Tags, picture bool) error {
	start, err := readID3v2(f, t, picture)
	if err != nil {
		return err
	}
	end := size

	// id3v1 at the very end fills any gaps
	old := make([]byte, 128)
	if size > 128 {
		if _, err := f.Seek(-128, io.SeekEnd); err != nil {
			return err
		}
		if _, err := io.ReadFull(f, old); err == nil && string(old[:3]) == "TAG" {
			end -= 128
			t.set("TITLE", id3Text(0, old[3:33]))
			t.set("ARTIST", id3Text(0, old[33:63]))
			t.set("ALBUM", id3Text(0, old[63:93]))
			t.set("DATE", id3Text(0, old[93:97]))
			if old[125] == 0 && old[126] != 0 {
				t.set("TRACKNUMBER", strconv.Itoa(int(old[126])))
			}
			if int(old[127]) < len(numberedGenres) {
				t.set("GENRE", numberedGenres[old[127]])
			}
		}
	}

	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return err
	}
	b := make([]byte, 64<<10)
	n, _ := io.ReadFull(f, b)
	b = b[:n]
	for i := 0; i+4 <= len(b); i++ {
		frame, ok := mpegFrame(b[i:])
		if !ok {
			continue
		}
		// vbr files say how many frames they have in the first one
		for _, mark := range []string{"Xing", "Info"} {
			if at := i + frame.side; at+12 <= len(b) && string(b[at:at+4]) == mark && b[at+7]&1 != 0 {
				t.Seconds = float64(binary.BigEndian.Uint32(b[at+8:])) * frame.samples / frame.rate
				return nil
			}
		}
		if at := i + 36; at+18 <= len(b) && string(b[at:at+4]) == "VBRI" {
			t.Seconds = float64(binary.BigEndian.Uint32(b[at+14:])) * frame.samples / frame.rate
			return nil
		}
		t.Seconds = float64(end-start-int64(i)) * 8 / frame.bitrate
		return nil
	}
	return errors.New("no mp3 audio found")
}

type mpeg struct {
	rate, bitrate, samples float64
	side                   int // where a Xing header would sit
}

// mpegFrame reads a layer III frame header.
func mpegFrame(b []byte) (mpeg, bool) {
	if b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		return mpeg{}, false
	}
	version, layer := b[1]>>3&3, b[1]>>1&3
	bi, ri, mono := int(b[2]>>4), int(b[2]>>2&3), b[3]>>6 == 3
	if version == 1 || layer != 1 || bi == 0 || bi == 15 || ri == 3 {
		return mpeg{}, false
	}
	rates := [3]float64{44100, 48000, 32000}
	kbps := [15]float64{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}
	m := mpeg{rate: rates[ri], samples: 1152, side: 36}
	if mono {
		m.side = 21
	}
	if version != 3 { // mpeg 2 and 2.5
		kbps = [15]float64{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}
		m.rate /= 2
		if version == 0 {
			m.rate /= 2
		}
		m.samples, m.side = 576, 21
		if mono {
			m.side = 13
		}
	}
	m.bitrate = kbps[bi] * 1000
	return m, true
}

var mp4Names = map[string]string{
	"\xa9nam": "TITLE", "\xa9ART": "ARTIST", "aART": "ALBUMARTIST", "\xa9alb": "ALBUM",
	"\xa9gen": "GENRE", "\xa9day": "DATE", "trkn": "TRACKNUMBER", "disk": "DISCNUMBER",
}

func readMP4(f io.ReadSeeker, size int64, t *Tags, picture bool) error {
	// find the moov atom, skipping over the audio itself
	head := make([]byte, 16)
	for at := int64(0); at+8 <= size; {
		if _, err := f.Seek(at, io.SeekStart); err != nil {
			return err
		}
		n, _ := io.ReadFull(f, head)
		if n < 8 {
			break
		}
		length, header := int64(binary.BigEndian.Uint32(head)), int64(8)
		if length == 1 {
			length, header = int64(binary.BigEndian.Uint64(head[8:])), 16
		}
		if length == 0 {
			length = size - at
		}
		if length < header {
			break
		}
		if string(head[4:8]) == "moov" {
			if length > maxBlock {
				return errors.New("tags are too big")
			}
			b := make([]byte, length-header)
			if _, err := f.Seek(at+header, io.SeekStart); err != nil {
				return err
			}
			if _, err := io.ReadFull(f, b); err != nil {
				return err
			}
			t.atoms(b, "", picture)
			return nil
		}
		at += length
	}
	return errNotAudio
}

func (t *Tags) atoms(b []byte, parent string, picture bool) {
	for len(b) >= 8 {
		n := int(binary.BigEndian.Uint32(b))
		if n < 8 || n > len(b) {
			return
		}
		name, body := string(b[4:8]), b[8:n]
		b = b[n:]
		switch {
		case name == "mvhd" && len(body) >= 32:
			scale, length := float64(binary.BigEndian.Uint32(body[12:])), float64(binary.BigEndian.Uint32(body[16:]))
			if body[0] == 1 {
				scale, length = float64(binary.BigEndian.Uint32(body[20:])), float64(binary.BigEndian.Uint64(body[24:]))
			}
			if scale > 0 {
				t.Seconds = length / scale
			}
		case name == "udta" || name == "ilst" || parent == "ilst":
			t.atoms(body, name, picture)
		case name == "meta" && len(body) > 4:
			t.atoms(body[4:], name, picture)
		case name == "data" && len(body) >= 8:
			value := body[8:]
			switch key, ok := mp4Names[parent]; {
			case parent == "covr" && picture && t.Picture == nil:
				t.Picture = value
			case (parent == "trkn" || parent == "disk") && len(value) >= 4:
				t.set(key, strconv.Itoa(int(binary.BigEndian.Uint16(value[2:]))))
			case parent == "gnre" && len(value) >= 2:
				t.set("GENRE", id3Genre(strconv.Itoa(int(binary.BigEndian.Uint16(value))-1)))
			case ok:
				t.set(key, string(value))
			}
		}
	}
}

func readWAV(f io.ReadSeeker, t *Tags) error {
	head := make([]byte, 12)
	if _, err := io.ReadFull(f, head); err != nil || string(head[:4]) != "RIFF" {
		return errNotAudio
	}
	var perSecond float64
	for {
		if _, err := io.ReadFull(f, head[:8]); err != nil {
			return nil // no more chunks
		}
		n := int64(binary.LittleEndian.Uint32(head[4:]))
		switch string(head[:4]) {
		case "fmt ":
			b := make([]byte, 12)
			if _, err := io.ReadFull(f, b); err != nil {
				return err
			}
			perSecond = float64(binary.LittleEndian.Uint32(b[8:]))
			n -= 12
		case "data":
			if perSecond > 0 {
				t.Seconds = float64(n) / perSecond
			}
		}
		if _, err := f.Seek(n+n&1, io.SeekCurrent); err != nil {
			return err
		}
	}
}
