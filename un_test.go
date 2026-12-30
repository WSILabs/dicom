package dicom

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/WSILabs/dicom/pkg/tag"
	"github.com/WSILabs/dicom/pkg/uid"
)

// A UN of undefined length holds Implicit VR Little Endian whatever the
// transfer syntax (PS3.5 6.2.2). Read as the file's syntax, an Explicit VR
// file misread its contents and lost what followed.
func TestParse_UndefinedLengthUNIsImplicit(t *testing.T) {
	itemOpen := implicitElem(tag.Item, tag.VLUndefinedLength, nil)
	itemEnd := implicitElem(tag.ItemDelimitationItem, 0, nil)
	seqEnd := implicitElem(tag.SequenceDelimitationItem, 0, nil)
	name := explicitElem(tag.PatientName, "PN", 4, []byte("ABCD"))

	// A private UN, as a node that doesn't know a private sequence stores it.
	private := cat(
		explicitElem(privateUnknownTag, "UN", tag.VLUndefinedLength, nil),
		itemOpen, implicitElem(privateBytesTag, 4, []byte("priv")), itemEnd, seqEnd,
	)
	// A standard sequence written as UN by a converter with an old
	// dictionary: Shared Functional Groups > Pixel Measures > Pixel Spacing.
	pixelSpacing := []byte(`0.0005\0.0005`)
	standard := cat(
		explicitElem(tag.SharedFunctionalGroupsSequence, "UN", tag.VLUndefinedLength, nil),
		itemOpen,
		implicitElem(tag.PixelMeasuresSequence, tag.VLUndefinedLength, nil),
		itemOpen, implicitElem(tag.PixelSpacing, uint32(len(pixelSpacing)), pixelSpacing), itemEnd, seqEnd,
		itemEnd, seqEnd,
	)
	// One nested in an Explicit VR sequence's item.
	nested := cat(
		explicitElem(tag.SpecimenDescriptionSequence, "SQ", tag.VLUndefinedLength, nil),
		itemOpen,
		explicitElem(privateUnknownTag, "UN", tag.VLUndefinedLength, nil),
		itemOpen, implicitElem(privateBytesTag, 4, []byte("priv")), itemEnd, seqEnd,
		explicitElem(tag.SpecimenIdentifier, "LO", 6, []byte("SPEC-1")),
		itemEnd, seqEnd,
	)
	for _, c := range []struct {
		name  string
		data  []byte
		check func(t *testing.T, ds Dataset)
	}{
		{"private", explicitFile(private, name), func(t *testing.T, ds Dataset) {
			e, err := ds.FindElementByTagNested(privateBytesTag)
			if err != nil || !bytes.Equal(e.Value.GetValue().([]byte), []byte("priv")) {
				t.Errorf("element inside the UN: %v, %v", e, err)
			}
		}},
		{"standard sequence as UN", explicitFile(standard, name), func(t *testing.T, ds Dataset) {
			e, err := ds.FindElementByTagNested(tag.PixelSpacing)
			if err != nil {
				t.Fatalf("Pixel Spacing inside the UN: %v", err)
			}
			if got := MustGetStrings(e.Value); len(got) != 2 || got[0] != "0.0005" {
				t.Errorf("Pixel Spacing = %q", got)
			}
		}},
		{"nested in a sequence", explicitFile(nested, name), func(t *testing.T, ds Dataset) {
			e, err := ds.FindElementByTagNested(tag.SpecimenIdentifier)
			if err != nil || MustGetStrings(e.Value)[0] != "SPEC-1" {
				t.Errorf("element after the nested UN: %v, %v", e, err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, until := range []bool{false, true} {
				var ds Dataset
				var err error
				if until {
					ds, err = ParseUntilEOF(bytes.NewReader(c.data), nil)
				} else {
					ds, err = Parse(bytes.NewReader(c.data), int64(len(c.data)), nil)
				}
				if err != nil {
					t.Fatalf("until EOF %v: %v", until, err)
				}
				c.check(t, ds)
				// The file's syntax is back after the UN.
				if e, err := ds.FindElementByTag(tag.PatientName); err != nil || MustGetStrings(e.Value)[0] != "ABCD" {
					t.Errorf("until EOF %v: element after the UN: %v, %v", until, e, err)
				}
			}
		})
	}
}

// A delimiter's length is 0 (PS3.5 7.5); another is ignored, as pydicom
// does, where it was read as a value length. A 2-byte length can't be
// undefined, and 0xFFFF is an error.
func TestParse_DelimiterLengthAndFFFF(t *testing.T) {
	itemOpen := implicitElem(tag.Item, tag.VLUndefinedLength, nil)
	specimen := explicitElem(tag.SpecimenIdentifier, "LO", 6, []byte("SPEC-1"))
	seq := explicitElem(tag.SpecimenDescriptionSequence, "SQ", tag.VLUndefinedLength, nil)
	name := explicitElem(tag.PatientName, "PN", 4, []byte("ABCD"))
	implicitSeq := implicitElem(tag.SpecimenDescriptionSequence, tag.VLUndefinedLength, nil)
	implicitSpecimen := implicitElem(tag.SpecimenIdentifier, 6, []byte("SPEC-1"))
	for _, c := range []struct {
		name    string
		data    []byte
		wantErr string // "" for none
	}{
		{"zero-length delimiters", explicitFile(seq, itemOpen, specimen,
			implicitElem(tag.ItemDelimitationItem, 0, nil), implicitElem(tag.SequenceDelimitationItem, 0, nil), name), ""},
		// The length is ignored and nothing is read for it.
		{"Item Delimitation Item with a length", explicitFile(seq, itemOpen, specimen,
			implicitElem(tag.ItemDelimitationItem, 0x1000, nil), implicitElem(tag.SequenceDelimitationItem, 0, nil), name), ""},
		{"Sequence Delimitation Item with a length", explicitFile(seq, itemOpen, specimen,
			implicitElem(tag.ItemDelimitationItem, 0, nil), implicitElem(tag.SequenceDelimitationItem, 0x1000, nil), name), ""},
		// Read as Explicit VR, these bytes were VR "OB" and a 4-byte length
		// taken from the next tag: 3.7 GB.
		{"Item Delimitation Item read as OB", explicitFile(seq, itemOpen, specimen,
			cat([]byte{0xFE, 0xFF, 0x0D, 0xE0, 'O', 'B', 0, 0}, implicitElem(tag.SequenceDelimitationItem, 0, nil)), name), ""},
		{"implicit, delimiters with a length", implicitFile(implicitSeq, itemOpen, implicitSpecimen,
			implicitElem(tag.ItemDelimitationItem, 0x1000, nil), implicitElem(tag.SequenceDelimitationItem, 0x1000, nil),
			implicitElem(tag.PatientName, 4, []byte("ABCD"))), ""},
		{"2-byte length 0xFFFF", explicitFile(explicitElem(tag.StudyDescription, "LO", 0xFFFF, bytes.Repeat([]byte{'a'}, 0xFFFF))), "2-byte value length 0xFFFF"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ds, err := Parse(bytes.NewReader(c.data), int64(len(c.data)), nil)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Errorf("err = %v, want one containing %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if e, err := ds.FindElementByTagNested(tag.SpecimenIdentifier); err != nil || MustGetStrings(e.Value)[0] != "SPEC-1" {
				t.Errorf("element in the sequence: %v, %v", e, err)
			}
			if e, err := ds.FindElementByTag(tag.PatientName); err != nil || MustGetStrings(e.Value)[0] != "ABCD" {
				t.Errorf("element after the sequence: %v, %v", e, err)
			}
		})
	}
}

// Big Endian and deflated files: a UN of undefined length is read as Implicit
// VR Little Endian in both, and the file's syntax resumes after it.
func TestParse_UndefinedLengthUNOtherSyntaxes(t *testing.T) {
	itemOpen := implicitElem(tag.Item, tag.VLUndefinedLength, nil)
	un := cat(
		explicitElem(privateUnknownTag, "UN", tag.VLUndefinedLength, nil),
		itemOpen, implicitElem(privateBytesTag, 4, []byte("priv")),
		implicitElem(tag.ItemDelimitationItem, 0, nil), implicitElem(tag.SequenceDelimitationItem, 0, nil),
	)
	name := explicitElem(tag.PatientName, "PN", 4, []byte("ABCD"))
	data := deflatedFile(un, name)
	ds, err := Parse(bytes.NewReader(data), int64(len(data)), nil)
	if err != nil {
		t.Fatalf("deflated: %v", err)
	}
	if e, err := ds.FindElementByTagNested(privateBytesTag); err != nil || string(e.Value.GetValue().([]byte)) != "priv" {
		t.Errorf("deflated, inside the UN: %v, %v", e, err)
	}
	if e, err := ds.FindElementByTag(tag.PatientName); err != nil || MustGetStrings(e.Value)[0] != "ABCD" {
		t.Errorf("deflated, after the UN: %v, %v", e, err)
	}

	// Big Endian: the UN header and the element after it are Big Endian;
	// its contents stay Little Endian (PS3.5 6.2.2).
	be := func(g, e uint16, vr string, length uint32, value []byte) []byte {
		b := binary.BigEndian.AppendUint16(nil, g)
		b = binary.BigEndian.AppendUint16(b, e)
		b = append(b, vr...)
		if longVRs[vr] {
			b = append(b, 0, 0)
			b = binary.BigEndian.AppendUint32(b, length)
		} else {
			b = binary.BigEndian.AppendUint16(b, uint16(length))
		}
		return append(b, value...)
	}
	body := cat(
		be(privateUnknownTag.Group, privateUnknownTag.Element, "UN", tag.VLUndefinedLength, nil),
		itemOpen, implicitElem(privateBytesTag, 4, []byte("priv")),
		implicitElem(tag.ItemDelimitationItem, 0, nil), implicitElem(tag.SequenceDelimitationItem, 0, nil),
		be(tag.Rows.Group, tag.Rows.Element, "US", 2, []byte{0x01, 0x02}),
	)
	data = dicomFile(uid.ExplicitVRBigEndian, body)
	ds, err = Parse(bytes.NewReader(data), int64(len(data)), nil)
	if err != nil {
		t.Fatalf("big endian: %v", err)
	}
	if e, err := ds.FindElementByTagNested(privateBytesTag); err != nil || string(e.Value.GetValue().([]byte)) != "priv" {
		t.Errorf("big endian, inside the UN: %v, %v", e, err)
	}
	if e, err := ds.FindElementByTag(tag.Rows); err != nil || MustGetInts(e.Value)[0] != 0x0102 {
		t.Errorf("big endian, after the UN: %v, %v", e, err)
	}
}

// What the parser reads from a UN sequence, Write writes back so that it reads
// the same: the contents as Implicit VR Little Endian.
func TestWrite_UndefinedLengthUNRoundTrip(t *testing.T) {
	itemOpen := implicitElem(tag.Item, tag.VLUndefinedLength, nil)
	data := explicitFile(
		explicitElem(privateUnknownTag, "UN", tag.VLUndefinedLength, nil),
		itemOpen, implicitElem(privateBytesTag, 4, []byte("priv")),
		implicitElem(tag.ItemDelimitationItem, 0, nil), implicitElem(tag.SequenceDelimitationItem, 0, nil),
		explicitElem(tag.PatientName, "PN", 4, []byte("ABCD")),
	)
	ds, err := Parse(bytes.NewReader(data), int64(len(data)), nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Write(&out, ds, SkipVRVerification()); err != nil {
		t.Fatalf("Write: %v", err)
	}
	back, err := Parse(bytes.NewReader(out.Bytes()), int64(out.Len()), nil)
	if err != nil {
		t.Fatalf("Parse of what Write wrote: %v", err)
	}
	if e, err := back.FindElementByTagNested(privateBytesTag); err != nil || string(e.Value.GetValue().([]byte)) != "priv" {
		t.Errorf("inside the UN: %v, %v", e, err)
	}
	if e, err := back.FindElementByTag(tag.PatientName); err != nil || MustGetStrings(e.Value)[0] != "ABCD" {
		t.Errorf("after the UN: %v, %v", e, err)
	}
}
