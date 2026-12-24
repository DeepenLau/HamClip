package domain

import (
	"slices"
	"testing"
)

func queueOf(ids ...ClipItemID) *PasteQueue {
	q := &PasteQueue{}
	q.Open()
	q.Add(ids...)
	return q
}

func wantQueue(t *testing.T, q *PasteQueue, want ...ClipItemID) {
	t.Helper()
	var got []ClipItemID
	for _, e := range q.Entries() {
		got = append(got, e.ItemID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("queue = %q, want %q", got, want)
	}
}

func TestPasteQueueTakesClipsInOrder(t *testing.T) {
	q := queueOf("a", "b")
	q.Add("a")
	for _, want := range []ClipItemID{"a", "b", "a"} {
		got, ok := q.TakeNext()
		if !ok || got.ItemID != want {
			t.Fatalf("TakeNext() = %q, %v, want %q", got.ItemID, ok, want)
		}
	}
	if _, ok := q.TakeNext(); ok {
		t.Fatal("an empty queue gave a clip")
	}
	if !q.IsOpen() {
		t.Fatal("pasting the last clip closed the queue")
	}
}

func TestPasteQueueTakesOneOfTwoEqualClips(t *testing.T) {
	q := queueOf("a", "b", "a")
	last := q.Entries()[2]
	if got, ok := q.Take(last.Key); !ok || got != last {
		t.Fatalf("Take(%d) = %v, %v", last.Key, got, ok)
	}
	wantQueue(t, q, "a", "b")
	if _, ok := q.Take(last.Key); ok {
		t.Fatal("the same entry was taken twice")
	}
}

func TestPasteQueueMove(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows []int
		to   int
		want []ClipItemID
	}{
		{"down", []int{0}, 2, []ClipItemID{"b", "a", "c", "d"}},
		{"to the end", []int{1}, 4, []ClipItemID{"a", "c", "d", "b"}},
		{"up", []int{3}, 0, []ClipItemID{"d", "a", "b", "c"}},
		{"several", []int{0, 3}, 2, []ClipItemID{"b", "a", "d", "c"}},
		{"onto itself", []int{2}, 2, []ClipItemID{"a", "b", "c", "d"}},
		{"out of range", []int{0}, 9, []ClipItemID{"a", "b", "c", "d"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := queueOf("a", "b", "c", "d")
			q.Move(tc.rows, tc.to)
			wantQueue(t, q, tc.want...)
		})
	}
}

func TestPasteQueueReverseClearAndDrop(t *testing.T) {
	q := queueOf("a", "b", "c", "b")
	q.Reverse()
	wantQueue(t, q, "b", "c", "b", "a")
	q.Drop(func(id ClipItemID) bool { return id == "b" })
	wantQueue(t, q, "c", "a")
	if got := q.TakeAll(); len(got) != 2 || !q.IsOpen() || q.Len() != 0 {
		t.Fatalf("TakeAll() = %v, open %v, left %d", got, q.IsOpen(), q.Len())
	}
}

func TestPasteQueuePutsBackWhatWasNotPasted(t *testing.T) {
	q := queueOf("a", "b", "c")
	first, _ := q.TakeNext()
	second, _ := q.TakeNext()
	q.PutBack(first, second)
	wantQueue(t, q, "a", "b", "c")
}

func TestClosedPasteQueueStaysEmpty(t *testing.T) {
	q := queueOf("a")
	taken, _ := q.TakeNext()
	q.Close()
	q.Add("b")
	q.PutBack(taken)
	if q.IsOpen() || q.Len() != 0 {
		t.Fatalf("closed queue: open %v, %d entries", q.IsOpen(), q.Len())
	}
	q.Open()
	wantQueue(t, q)
}
