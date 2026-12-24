package platform

// FileBookmarks keeps the right to read copied files across launches. A
// sandboxed app may read a file it got from the clipboard only until it
// quits, unless it has stored a bookmark of it.
type FileBookmarks struct{}

// Needed reports whether this process loses its access to files on quit.
func (FileBookmarks) Needed() bool { return fileBookmarksNeeded() }

// Create makes a bookmark of a file the process can read now.
func (FileBookmarks) Create(path string) ([]byte, error) { return createFileBookmark(path) }

// Open makes the bookmarked file readable until release is called. It
// returns a new bookmark when the system asks for the old one to be replaced.
func (FileBookmarks) Open(bookmark []byte) (release func(), renewed []byte, err error) {
	return openFileBookmark(bookmark)
}
