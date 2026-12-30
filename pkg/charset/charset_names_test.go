package charset

import "testing"

// Every character set the table names has a decoder; Thai (ISO_IR 166)
// panicked, Latin-9 (ISO_IR 203) was unknown.
func TestEveryNameHasADecoder(t *testing.T) {
	for name := range htmlEncodingNames {
		if _, err := ParseSpecificCharacterSet([]string{name}); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestThaiAndLatin9(t *testing.T) {
	for _, c := range []struct {
		name string
		in   []byte
		want string
	}{
		{"ISO_IR 166", []byte{0xA1}, "\u0e01"}, // THAI CHARACTER KO KAI
		{"ISO_IR 203", []byte{0xA4}, "\u20ac"}, // EURO SIGN
	} {
		cs, err := ParseSpecificCharacterSet([]string{c.name})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got, err := cs.Ideographic.Bytes(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: % x decodes to %q (%v), want %q", c.name, c.in, got, err, c.want)
		}
	}
}
