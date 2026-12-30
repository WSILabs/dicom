package dicom

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/WSILabs/dicom/pkg/tag"
	"github.com/WSILabs/dicom/pkg/uid"
)

// explicitLE encodes one Explicit VR Little Endian element by hand, with the
// header layout PS3.5 Table 7.1-1 gives its VR.
func explicitLE(t tag.Tag, vr string, value []byte) []byte {
	b := binary.LittleEndian.AppendUint16(nil, t.Group)
	b = binary.LittleEndian.AppendUint16(b, t.Element)
	b = append(b, vr...)
	switch vr {
	case "OB", "OD", "OF", "OL", "OV", "OW", "SQ", "SV", "UC", "UN", "UR", "UT", "UV":
		b = append(b, 0, 0)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(value)))
	default:
		b = binary.LittleEndian.AppendUint16(b, uint16(len(value)))
	}
	return append(b, value...)
}

func uint64s(v ...uint64) []byte {
	var b []byte
	for _, x := range v {
		b = binary.LittleEndian.AppendUint64(b, x)
	}
	return b
}

// TestParseVeryLongVRs reads OV, SV and UV elements, each followed by a short
// element: with a 2-byte length the parser reads the real length as the next
// tag and loses sync. The Extended Offset Table is the common case: it is OV
// and holds offsets past 4 GiB in large whole-slide images.
func TestParseVeryLongVRs(t *testing.T) {
	ts := []byte(uid.ExplicitVRLittleEndian + "\x00")
	meta := explicitLE(tag.TransferSyntaxUID, "UI", ts)
	var file []byte
	file = append(file, make([]byte, 128)...)
	file = append(file, "DICM"...)
	file = append(file, explicitLE(tag.FileMetaInformationGroupLength, "UL", binary.LittleEndian.AppendUint32(nil, uint32(len(meta))))...)
	file = append(file, meta...)

	type veryLong struct {
		tag   tag.Tag
		vr    string
		value []byte
		after tag.Tag // a short-VR element written right after it
		text  string
	}
	cases := []veryLong{
		{tag.SelectorOVValue, "OV", uint64s(0x0123456789ABCDEF), tag.StudyDescription, "after OV"},
		{tag.SelectorSVValue, "SV", uint64s(0xFFFFFFFFFFFFFFFF, 1<<40), tag.SeriesDescription, "after SV"},
		{tag.SelectorUVValue, "UV", uint64s(1<<63, 7), tag.PatientComments, "after UV"},
		{tag.ExtendedOffsetTable, "OV", uint64s(0, 0x95380000, 0x1_0000_0010), tag.StudyComments, "after EOT"},
		{tag.ExtendedOffsetTableLengths, "OV", uint64s(0x9A08, 0x10, 0x20), tag.ImageComments, "after EOT lengths"},
	}
	for _, c := range cases {
		file = append(file, explicitLE(c.tag, c.vr, c.value)...)
		file = append(file, explicitLE(c.after, "LO", []byte(c.text))...)
	}

	ds, err := Parse(bytes.NewReader(file), int64(len(file)), nil)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	for _, c := range cases {
		e, err := ds.FindElementByTag(c.tag)
		if err != nil {
			t.Errorf("%s %v: %v", c.vr, c.tag, err)
			continue
		}
		if e.RawValueRepresentation != c.vr {
			t.Errorf("%v: VR %s, want %s", c.tag, e.RawValueRepresentation, c.vr)
		}
		if got, ok := e.Value.GetValue().([]byte); !ok || !bytes.Equal(got, c.value) {
			t.Errorf("%v: value %v, want bytes %x", c.tag, e.Value.GetValue(), c.value)
		}
		a, err := ds.FindElementByTag(c.after)
		if err != nil {
			t.Errorf("element after %s %v: %v", c.vr, c.tag, err)
			continue
		}
		if got := MustGetStrings(a.Value); len(got) != 1 || got[0] != c.text {
			t.Errorf("element after %s %v: %q, want %q", c.vr, c.tag, got, c.text)
		}
	}
	if n := len(ds.Elements); n != 2+2*len(cases) {
		t.Errorf("%d elements, want %d (meta 2 + %d)", n, 2+2*len(cases), 2*len(cases))
	}
}

// TestWriteVeryLongVRs checks the bytes Write produces for OV, SV and UV: two
// reserved bytes and a 4-byte length, as PS3.5 Table 7.1-1 requires. A round
// trip can't show this, since a reader and writer that both used a 2-byte
// length would agree.
func TestWriteVeryLongVRs(t *testing.T) {
	values := map[string]struct {
		tag   tag.Tag
		value []byte
	}{
		"OV": {tag.ExtendedOffsetTable, uint64s(0, 0x95380000)},
		"SV": {tag.SelectorSVValue, uint64s(0xFFFFFFFFFFFFFFFF)},
		"UV": {tag.EncapsulatedPixelDataValueTotalLength, uint64s(0x1_0000_0000)},
	}
	for vr, v := range values {
		t.Run(vr, func(t *testing.T) {
			ds := Dataset{Elements: []*Element{
				mustNewElement(tag.MediaStorageSOPClassUID, []string{"1.2.840.10008.5.1.4.1.1.77.1.6"}),
				mustNewElement(tag.MediaStorageSOPInstanceUID, []string{"1.2.3.4.5.6.7"}),
				mustNewElement(tag.TransferSyntaxUID, []string{uid.ExplicitVRLittleEndian}),
				mustNewElement(v.tag, v.value),
			}}
			var out bytes.Buffer
			if err := Write(&out, ds); err != nil {
				t.Fatalf("Write: %v", err)
			}
			want := explicitLE(v.tag, vr, v.value)
			if !bytes.Contains(out.Bytes(), want) {
				t.Errorf("output lacks % x", want)
			}
		})
	}
}
