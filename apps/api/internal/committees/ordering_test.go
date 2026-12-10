package committees

import (
	"slices"
	"testing"
)

func TestSortBoardPositions(t *testing.T) {
	// The board query returns ids alphabetically. dsek.cpu.mastare is a
	// board position that boardOrder doesn't list.
	queryOrder := []string{
		"dsek.aktu.mastare", "dsek.cafe.mastare", "dsek.cpu.mastare",
		"dsek.infu.mastare", "dsek.km.mastare", "dsek.nari.mastare",
		"dsek.noll.stab.oph", "dsek.ordf", "dsek.sex.mastare",
		"dsek.skattm.mastare", "dsek.srd.ordf", "dsek.vice_ordf",
	}

	tcs := []struct {
		name  string
		input []string
		want  []string
	}{
		{
			name:  "sorts the listed positions and puts an unlisted one last",
			input: slices.Clone(queryOrder),
			want: []string{
				"dsek.ordf", "dsek.vice_ordf", "dsek.skattm.mastare",
				"dsek.infu.mastare", "dsek.srd.ordf", "dsek.cafe.mastare",
				"dsek.nari.mastare", "dsek.km.mastare", "dsek.aktu.mastare",
				"dsek.sex.mastare", "dsek.noll.stab.oph", "dsek.cpu.mastare",
			},
		},
		{
			name:  "keeps several unlisted positions in their original order",
			input: []string{"dsek.new.b", "dsek.ordf", "dsek.new.a"},
			want:  []string{"dsek.ordf", "dsek.new.b", "dsek.new.a"},
		},
	}

	for _, tc := range tcs {
		t.Run(tc.name, func(t *testing.T) {
			SortBoardPositions(tc.input, func(id string) string { return id })
			if !slices.Equal(tc.input, tc.want) {
				t.Errorf("got %v, want %v", tc.input, tc.want)
			}
		})
	}
}

func TestSortCommitteePositions(t *testing.T) {
	positions := []string{
		"dsek.cafe.funk", "dsek.cafe.new", "dsek.cafe.mastare",
	}
	SortCommitteePositions(positions, "cafe", func(id string) string { return id })
	want := []string{
		"dsek.cafe.mastare", "dsek.cafe.funk", "dsek.cafe.new",
	}

	if !slices.Equal(positions, want) {
		t.Errorf("got %v, want %v", positions, want)
	}
}
