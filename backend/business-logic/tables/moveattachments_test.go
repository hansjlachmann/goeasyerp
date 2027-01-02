package tables

import (
	"slices"
	"testing"
)

// Numbers in a row are a range; a filter that would be longer than the field is split, and each
// part says how many it finds
func TestEntryNoFilters(t *testing.T) {
	for _, c := range []struct {
		entryNos []int
		maxLen   int
		want     []EntryNoFilter
	}{
		{nil, 20, nil},
		{[]int{7}, 20, []EntryNoFilter{{"7", 1}}},
		{[]int{18, 12, 14, 13}, 20, []EntryNoFilter{{"12..14|18", 4}}},
		{[]int{1, 3, 5, 6, 9}, 7, []EntryNoFilter{{"1|3", 2}, {"5..6|9", 3}}},
	} {
		if got := EntryNoFilters(c.entryNos, c.maxLen); !slices.Equal(got, c.want) {
			t.Errorf("%v in %d characters: %v, want %v", c.entryNos, c.maxLen, got, c.want)
		}
	}
}
