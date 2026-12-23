package platform

// ShareItem is one thing to share; exactly one field is set.
type ShareItem struct {
	Text string
	URL  string
	File string
}

type ShareService struct {
	Title   string
	IconPNG []byte
}
