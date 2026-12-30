package imap_test

import (
	"mokapi/imap"
	"testing"

	"github.com/stretchr/testify/require"
)

// RFC 3501 sequence-set: "*" is the largest number in use, so the parsed set has to keep it
// and must not turn it into 0.
func TestServer_Fetch_SequenceSetKeepsStar(t *testing.T) {
	testcases := []struct {
		request  string
		expected string
	}{
		{request: "FETCH * (UID)", expected: "*"},
		{request: "FETCH *:4 (UID)", expected: "*:4"},
		{request: "FETCH 1,* (UID)", expected: "1,*"},
		{request: "FETCH 559:* (UID)", expected: "559:*"},
		{request: "UID FETCH * (FLAGS)", expected: "*"},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.request, func(t *testing.T) {
			got := parsedFetchRequest(t, tc.request)
			require.Equal(t, tc.expected, got.Sequence.String())
		})
	}
}

func TestIdSet_Contains_Star(t *testing.T) {
	star := imap.SeqNum{Star: true}
	num := func(n uint32) imap.SeqNum { return imap.SeqNum{Value: n} }
	rng := func(a, b imap.SeqNum) *imap.Range { return &imap.Range{Start: a, End: b} }

	testcases := []struct {
		name     string
		set      imap.Set
		largest  uint32
		in       []uint32
		notIn    []uint32
		expected string
	}{
		{name: "*", set: rng(star, star), largest: 3, in: []uint32{3}, notIn: []uint32{1, 2, 4}, expected: "*"},
		{name: "*:2", set: rng(star, num(2)), largest: 3, in: []uint32{2, 3}, notIn: []uint32{1, 4}, expected: "*:2"},
		{name: "9:*", set: rng(num(9), star), largest: 3, in: []uint32{3, 9}, notIn: []uint32{2, 10}, expected: "9:*"},
		{name: "2:*", set: rng(num(2), star), largest: 5, in: []uint32{2, 5}, notIn: []uint32{1, 6}, expected: "2:*"},
		{name: "5:2", set: rng(num(5), num(2)), largest: 9, in: []uint32{2, 5}, notIn: []uint32{1, 6}, expected: "5:2"},
		{name: "number", set: imap.IdNum(4), largest: 2, in: []uint32{4}, notIn: []uint32{2}, expected: "4"},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			for _, n := range tc.in {
				require.True(t, tc.set.Contains(n, tc.largest), n)
			}
			for _, n := range tc.notIn {
				require.False(t, tc.set.Contains(n, tc.largest), n)
			}
			require.Equal(t, tc.expected, tc.set.String())
		})
	}
}

func TestIdSet_Nums_StaysFalseWithStar(t *testing.T) {
	for _, request := range []string{"FETCH * (UID)", "FETCH 1:* (UID)", "FETCH 1,* (UID)"} {
		t.Run(request, func(t *testing.T) {
			got := parsedFetchRequest(t, request)
			_, ok := got.Sequence.Nums()
			require.False(t, ok)
		})
	}
}
