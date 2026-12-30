package dicom

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/WSILabs/dicom/pkg/tag"
)

// Truncated or malformed input is an error. Upstream treated any error that
// wraps io.EOF as the end of the dataset, so a file cut inside a sequence
// returned what came before it and no error, and encapsulated PixelData
// logged a misplaced or undefined-length item and read on.
func TestParse_TruncationIsAnError(t *testing.T) {
	specimen := explicitElem(tag.SpecimenIdentifier, "LO", 6, []byte("SPEC-1"))
	openSeq := explicitElem(tag.SpecimenDescriptionSequence, "SQ", tag.VLUndefinedLength, nil)
	openItem := implicitElem(tag.Item, tag.VLUndefinedLength, nil)
	name := explicitElem(tag.PatientName, "PN", 4, []byte("ABCD"))
	for _, c := range []struct {
		name string
		data []byte
	}{
		// Cut at an element boundary inside an undefined-length item: the
		// whole sequence was dropped without an error.
		{"inside a sequence", explicitFile(name, openSeq, openItem, specimen)},
		{"inside an element", explicitFile(name)[:len(explicitFile(name))-2]},
		{"inside a tag", append(explicitFile(name), 0x10, 0x00)},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, until := range []bool{false, true} {
				var err error
				if until {
					_, err = ParseUntilEOF(bytes.NewReader(c.data), nil)
				} else {
					_, err = Parse(bytes.NewReader(c.data), int64(len(c.data)), nil)
				}
				// With a known length the bound check may refuse the element
				// first (ErrorInsufficientBytesLeft); either way it is an
				// error that doesn't wrap io.EOF.
				if err == nil || errors.Is(err, io.EOF) {
					t.Errorf("until EOF %v: err = %v, want an error that isn't io.EOF", until, err)
				}
			}
		})
	}
	// The input ending where the next element would start is the end.
	complete := explicitFile(name, openSeq, openItem, specimen,
		implicitElem(tag.ItemDelimitationItem, 0, nil), implicitElem(tag.SequenceDelimitationItem, 0, nil))
	for _, until := range []bool{false, true} {
		var ds Dataset
		var err error
		if until {
			ds, err = ParseUntilEOF(bytes.NewReader(complete), nil)
		} else {
			ds, err = Parse(bytes.NewReader(complete), int64(len(complete)), nil)
		}
		if err != nil {
			t.Errorf("complete, until EOF %v: %v", until, err)
		} else if _, err := ds.FindElementByTagNested(tag.SpecimenIdentifier); err != nil {
			t.Errorf("complete, until EOF %v: %v", until, err)
		}
	}
}

func TestParse_EncapsulatedPixelDataItems(t *testing.T) {
	px := explicitElem(tag.PixelData, "OB", tag.VLUndefinedLength, nil)
	bot := implicitElem(tag.Item, 0, nil)
	frame := implicitElem(tag.Item, 4, []byte{1, 2, 3, 4})
	end := implicitElem(tag.SequenceDelimitationItem, 0, nil)
	for _, c := range []struct {
		name    string
		data    []byte
		wantErr bool
	}{
		{"complete", explicitFile(px, bot, frame, end), false},
		// The input ends where the next item would start: the Sequence
		// Delimitation Item is missing, which is tolerated.
		{"no Sequence Delimitation Item", explicitFile(px, bot, frame), false},
		{"cut inside a frame", explicitFile(px, bot, frame)[:len(explicitFile(px, bot, frame))-2], true},
		{"a non-item tag", explicitFile(px, bot, implicitElem(tag.PatientName, 4, []byte("ABCD")), frame, end), true},
		{"an undefined-length item", explicitFile(px, bot, implicitElem(tag.Item, tag.VLUndefinedLength, nil), frame, end), true},
		{"a Sequence Delimitation Item with a length", explicitFile(px, bot, frame, implicitElem(tag.SequenceDelimitationItem, 4, []byte{0, 0, 0, 0})), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, skip := range []bool{false, true} {
				var opts []ParseOption
				if skip {
					opts = append(opts, SkipPixelData())
				}
				for _, until := range []bool{false, true} {
					var err error
					if until {
						_, err = ParseUntilEOF(bytes.NewReader(c.data), nil, opts...)
					} else {
						_, err = Parse(bytes.NewReader(c.data), int64(len(c.data)), nil, opts...)
					}
					if (err != nil) != c.wantErr {
						t.Errorf("SkipPixelData %v, until EOF %v: err = %v, want error %v", skip, until, err, c.wantErr)
					}
				}
			}
		})
	}
}
