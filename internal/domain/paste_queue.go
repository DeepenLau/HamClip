package domain

import "slices"

const (
	DefaultPasteQueueShortcut = "CmdOrCtrl+Shift+C"
	// PasteShortcut is the system's own paste key, which an open queue
	// borrows while it holds something to paste.
	PasteShortcut = "CmdOrCtrl+V"
)

// PasteAllShortcut pastes the whole queue at once. On macOS it adds both
// other modifiers to paste; Windows has no fourth one to spare for it.
func PasteAllShortcut(goos string) string {
	if goos == "darwin" {
		return "Ctrl+Alt+Cmd+V"
	}
	return "Ctrl+Alt+Shift+V"
}

// QueuedClip is one clip waiting in a PasteQueue. The same clip may wait more
// than once, so Key and not ItemID tells entries apart.
type QueuedClip struct {
	Key    int
	ItemID ClipItemID
}

// PasteQueue holds the clips to paste one after the other. The zero value is
// a closed queue, and a closed queue is always empty.
type PasteQueue struct {
	open    bool
	entries []QueuedClip
	lastKey int
}

func (q *PasteQueue) IsOpen() bool { return q.open }

func (q *PasteQueue) Len() int { return len(q.entries) }

// Entries returns the clips in the order they will be pasted.
func (q *PasteQueue) Entries() []QueuedClip { return slices.Clone(q.entries) }

func (q *PasteQueue) Open() { q.open = true }

func (q *PasteQueue) Close() {
	q.open = false
	q.entries = nil
}

// Add puts clips at the end of an open queue.
func (q *PasteQueue) Add(ids ...ClipItemID) {
	if !q.open {
		return
	}
	for _, id := range ids {
		if id == "" {
			continue
		}
		q.lastKey++
		q.entries = append(q.entries, QueuedClip{Key: q.lastKey, ItemID: id})
	}
}

// TakeNext removes the clip to paste next.
func (q *PasteQueue) TakeNext() (QueuedClip, bool) {
	if len(q.entries) == 0 {
		return QueuedClip{}, false
	}
	return q.Take(q.entries[0].Key)
}

// Take removes the entry of key, out of turn.
func (q *PasteQueue) Take(key int) (QueuedClip, bool) {
	i := slices.IndexFunc(q.entries, func(e QueuedClip) bool { return e.Key == key })
	if i < 0 {
		return QueuedClip{}, false
	}
	taken := q.entries[i]
	q.entries = slices.Delete(slices.Clone(q.entries), i, i+1)
	return taken, true
}

// TakeAll empties the queue and leaves it open.
func (q *PasteQueue) TakeAll() []QueuedClip {
	all := q.entries
	q.entries = nil
	return all
}

// PutBack returns taken entries to the front, for a paste that did not happen.
func (q *PasteQueue) PutBack(taken ...QueuedClip) {
	if q.open {
		q.entries = slices.Concat(taken, q.entries)
	}
}

// Move puts the entries at rows before the entry at index to, or at the end
// when to is the number of entries.
func (q *PasteQueue) Move(rows []int, to int) {
	if to < 0 || to > len(q.entries) {
		return
	}
	var moved, before, after []QueuedClip
	for i, e := range q.entries {
		switch {
		case slices.Contains(rows, i):
			moved = append(moved, e)
		case i < to:
			before = append(before, e)
		default:
			after = append(after, e)
		}
	}
	q.entries = slices.Concat(before, moved, after)
}

func (q *PasteQueue) Reverse() {
	q.entries = slices.Clone(q.entries)
	slices.Reverse(q.entries)
}

// Drop removes every entry of the given clips.
func (q *PasteQueue) Drop(gone func(ClipItemID) bool) {
	q.entries = slices.DeleteFunc(slices.Clone(q.entries), func(e QueuedClip) bool { return gone(e.ItemID) })
}
