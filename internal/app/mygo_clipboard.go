package app

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

type MyGoClipboard struct{}

func NewMyGoClipboard() *MyGoClipboard {
	return &MyGoClipboard{}
}

func (*MyGoClipboard) Formats() []string {
	portable := mygo.Clipboard.Formats()
	native := mygo.Clipboard.AvailableFormats()

	seen := make(map[string]struct{}, len(portable)+len(native))
	out := make([]string, 0, len(portable)+len(native))

	add := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		if _, dup := seen[trimmed]; dup {
			return
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}

	for _, f := range portable {
		add(string(f))
	}
	for _, f := range native {
		add(f)
	}
	return out
}

func (*MyGoClipboard) ReadFormat(format string) ([]byte, error) {
	return mygo.Clipboard.ReadFormat(transfer.Format(format))
}

func (*MyGoClipboard) ReadText() string {
	return mygo.Clipboard.ReadText()
}

func (*MyGoClipboard) ReadHTML() string {
	return mygo.Clipboard.ReadHTML()
}

func (*MyGoClipboard) ReadImage() []byte {
	return mygo.Clipboard.ReadImage()
}

func (*MyGoClipboard) ReadFiles() ([]string, error) {
	return mygo.Clipboard.ReadFiles()
}

func SubscribeMyGoClipboard(fn func()) func() {
	return mygo.Clipboard.OnChanged(fn)
}

func MyGoFileIconLoader(appPath string, size int) ([]byte, error) {
	return mygo.Shell.FileIcon(appPath, size)
}
