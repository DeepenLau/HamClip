//go:build darwin

package platform

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

const (
	darwinSandboxEntitlement = "com.apple.security.app-sandbox"

	nsBookmarkCreationWithSecurityScope   uint = 1 << 11
	nsBookmarkCreationReadOnly            uint = 1 << 12
	nsBookmarkResolutionWithoutUI         uint = 1 << 8
	nsBookmarkResolutionWithoutMounting   uint = 1 << 9
	nsBookmarkResolutionWithSecurityScope uint = 1 << 10
)

var fileBookmarksNeeded = sync.OnceValue(func() bool {
	if initDarwinFrontApp() != nil || initDarwinSecTask() != nil {
		return false
	}
	var sandboxed bool
	withDarwinAutoreleasePool(func() {
		task := secTaskCreateFromSelf(0)
		if task == 0 {
			return
		}
		defer cfReleaseEntitlement(task)
		value := secTaskCopyValueForEntitlement(task, uintptr(goToNSString(darwinSandboxEntitlement)), nil)
		if value == 0 {
			return
		}
		defer cfReleaseEntitlement(value)
		sandboxed = objc.Send[bool](objc.ID(value), objc.RegisterName("boolValue"))
	})
	return sandboxed
})

func createFileBookmark(path string) ([]byte, error) {
	if err := initDarwinFrontApp(); err != nil {
		return nil, err
	}
	var data []byte
	var err error
	withDarwinAutoreleasePool(func() {
		url := objc.ID(objc.GetClass("NSURL")).Send(objc.RegisterName("fileURLWithPath:"), goToNSString(path))
		data, err = bookmarkURL(url)
	})
	return data, err
}

// bookmarkURL asks for the access the process has: some files come from the
// clipboard only for reading.
func bookmarkURL(url objc.ID) ([]byte, error) {
	var failure objc.ID
	for _, options := range []uint{
		nsBookmarkCreationWithSecurityScope,
		nsBookmarkCreationWithSecurityScope | nsBookmarkCreationReadOnly,
	} {
		failure = 0
		data := url.Send(
			objc.RegisterName("bookmarkDataWithOptions:includingResourceValuesForKeys:relativeToURL:error:"),
			options, objc.ID(0), objc.ID(0), unsafe.Pointer(&failure),
		)
		if data != 0 {
			return nsDataToGo(data), nil
		}
	}
	return nil, fmt.Errorf("platform: bookmark file: %s", nsErrorText(failure))
}

func openFileBookmark(bookmark []byte) (release func(), renewed []byte, err error) {
	if len(bookmark) == 0 {
		return nil, nil, errors.New("platform: empty file bookmark")
	}
	if err := initDarwinFrontApp(); err != nil {
		return nil, nil, err
	}
	withDarwinAutoreleasePool(func() {
		data := objc.ID(objc.GetClass("NSData")).Send(
			objc.RegisterName("dataWithBytes:length:"), unsafe.Pointer(&bookmark[0]), uint(len(bookmark)),
		)
		var stale bool
		var failure objc.ID
		url := objc.ID(objc.GetClass("NSURL")).Send(
			objc.RegisterName("URLByResolvingBookmarkData:options:relativeToURL:bookmarkDataIsStale:error:"),
			data,
			nsBookmarkResolutionWithSecurityScope|nsBookmarkResolutionWithoutUI|nsBookmarkResolutionWithoutMounting,
			objc.ID(0), unsafe.Pointer(&stale), unsafe.Pointer(&failure),
		)
		if url == 0 {
			err = fmt.Errorf("platform: open file bookmark: %s", nsErrorText(failure))
			return
		}
		if !objc.Send[bool](url, objc.RegisterName("startAccessingSecurityScopedResource")) {
			err = errors.New("platform: the system refused access to a bookmarked file")
			return
		}
		url.Send(objc.RegisterName("retain"))
		release = sync.OnceFunc(func() {
			url.Send(objc.RegisterName("stopAccessingSecurityScopedResource"))
			url.Send(objc.RegisterName("release"))
		})
		if stale {
			// The old bookmark still works, so failing to renew it can wait.
			renewed, _ = bookmarkURL(url)
		}
	})
	return release, renewed, err
}

func nsDataToGo(data objc.ID) []byte {
	length := objc.Send[uint](data, objc.RegisterName("length"))
	if length == 0 {
		return nil
	}
	bytes := objc.Send[unsafe.Pointer](data, objc.RegisterName("bytes"))
	return append([]byte(nil), unsafe.Slice((*byte)(bytes), length)...)
}

func nsErrorText(err objc.ID) string {
	if err == 0 {
		return "unknown error"
	}
	return nsStringToGo(err.Send(objc.RegisterName("localizedDescription")))
}
