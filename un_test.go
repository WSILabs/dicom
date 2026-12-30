package dicom

import (
	"bytes"
	"testing"

	"github.com/WSILabs/dicom/pkg/tag"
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

// A delimiter's length is 0 (PS3.5 7.5), and a 2-byte length can't be
// undefined: the parser read both as value lengths.
func TestParse_DelimiterLengthAndFFFF(t *testing.T) {
	itemOpen := implicitElem(tag.Item, tag.VLUndefinedLength, nil)
	specimen := explicitElem(tag.SpecimenIdentifier, "LO", 6, []byte("SPEC-1"))
	seq := explicitElem(tag.SpecimenDescriptionSequence, "SQ", tag.VLUndefinedLength, nil)
	for _, c := range []struct {
		name    string
		data    []byte
		wantErr bool
	}{
		{"zero-length delimiters", explicitFile(seq, itemOpen, specimen,
			implicitElem(tag.ItemDelimitationItem, 0, nil), implicitElem(tag.SequenceDelimitationItem, 0, nil)), false},
		{"Item Delimitation Item with a length", explicitFile(seq, itemOpen, specimen,
			implicitElem(tag.ItemDelimitationItem, 4, []byte{0, 0, 0, 0}), implicitElem(tag.SequenceDelimitationItem, 0, nil)), true},
		{"Sequence Delimitation Item with a length", explicitFile(seq, itemOpen, specimen,
			implicitElem(tag.ItemDelimitationItem, 0, nil), implicitElem(tag.SequenceDelimitationItem, 4, []byte{0, 0, 0, 0})), true},
		// Read as Explicit VR, these bytes are VR "OB" and a 4-byte length
		// taken from what follows.
		{"Item Delimitation Item read as OB", explicitFile(seq, itemOpen, specimen,
			cat([]byte{0xFE, 0xFF, 0x0D, 0xE0, 'O', 'B', 0, 0}, implicitElem(tag.SequenceDelimitationItem, 0, nil))), true},
		{"implicit, delimiter with a length", implicitFile(implicitElem(tag.SpecimenDescriptionSequence, tag.VLUndefinedLength, nil),
			itemOpen, implicitElem(tag.ItemDelimitationItem, 0, nil), implicitElem(tag.SequenceDelimitationItem, 0, []byte{}),
			implicitElem(tag.PatientName, 4, []byte("ABCD")), implicitElem(tag.SequenceDelimitationItem, 2, []byte{0, 0})), true},
		{"2-byte length 0xFFFF", explicitFile(explicitElem(tag.StudyDescription, "LO", 0xFFFF, bytes.Repeat([]byte{'a'}, 0xFFFF))), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse(bytes.NewReader(c.data), int64(len(c.data)), nil)
			if (err != nil) != c.wantErr {
				t.Errorf("err = %v, want error %v", err, c.wantErr)
			}
		})
	}
}
