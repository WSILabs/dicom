package dicom

import (
	"runtime"
	"testing"
	"time"

	"github.com/WSILabs/dicom/pkg/tag"
)

// FindElementByTagNested leaves no goroutine behind when it finds its tag;
// ranging over FlatIterator and returning left one per call, holding the
// Dataset.
func TestFindElementByTagNestedLeaksNoGoroutine(t *testing.T) {
	ds := Dataset{Elements: []*Element{
		mustNewElement(tag.SpecimenDescriptionSequence, [][]*Element{{
			mustNewElement(tag.SpecimenIdentifier, []string{"SPEC-1"}),
		}}),
		mustNewElement(tag.PatientName, []string{"Bob"}),
	}}
	before := runtime.NumGoroutine()
	for range 20 {
		if _, err := ds.FindElementByTagNested(tag.SpecimenIdentifier); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if grew := runtime.NumGoroutine() - before; grew > 2 {
		t.Errorf("%d goroutines more after 20 calls", grew)
	}
}

// It finds what FlatIterator reaches first.
func TestFindElementByTagNestedOrder(t *testing.T) {
	nested := mustNewElement(tag.SpecimenIdentifier, []string{"NESTED"})
	top := mustNewElement(tag.SpecimenIdentifier, []string{"TOP"})
	ds := Dataset{Elements: []*Element{
		mustNewElement(tag.SpecimenDescriptionSequence, [][]*Element{{nested}}),
		top,
	}}
	var first *Element
	it := ds.FlatStatefulIterator()
	for it.HasNext() {
		if e := it.Next(); e.Tag == tag.SpecimenIdentifier {
			first = e
			break
		}
	}
	got, err := ds.FindElementByTagNested(tag.SpecimenIdentifier)
	if err != nil || got != first || MustGetStrings(got.Value)[0] != "NESTED" {
		t.Errorf("got %v (%v), want the nested element", got, err)
	}
	if _, err := ds.FindElementByTagNested(tag.PatientName); err == nil {
		t.Error("found an absent tag")
	}
}
