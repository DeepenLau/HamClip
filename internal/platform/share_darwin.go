//go:build darwin

package platform

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

const ShareSupported = true

const nsBitmapImageFileTypePNG = 4

var (
	errNothingToShare = errors.New("platform: nothing to share")

	// activeShare keeps the running service alive: AppKit does not retain
	// it while its window is open. Touched on the main thread only.
	activeShare objc.ID

	// shareReturnApp is the app that was in front before the share.
	shareReturnApp objc.ID
	shareDelegate  objc.ID

	shareIcons = map[string][]byte{}
)

// ShareServices lists the system's sharing services that take the items,
// named in the user's language. Files must exist, or AppKit offers none.
// Call it on the main thread.
func ShareServices(items []ShareItem) ([]ShareService, error) {
	if len(items) == 0 {
		return nil, nil
	}
	if err := initDarwinFrontApp(); err != nil {
		return nil, err
	}
	var out []ShareService
	withDarwinAutoreleasePool(func() {
		eachShareService(items, func(service objc.ID, title string) bool {
			icon, ok := shareIcons[title]
			if !ok {
				icon = nsImagePNG(service.Send(objc.RegisterName("image")))
				shareIcons[title] = icon
			}
			out = append(out, ShareService{Title: title, IconPNG: icon})
			return true
		})
	})
	return out, nil
}

// Share opens the named service with the items, in front of the other apps,
// and gives the front back once it is done. Call it on the main thread.
func Share(title string, items []ShareItem) error {
	if err := initDarwinFrontApp(); err != nil {
		return err
	}
	if len(items) == 0 {
		return errNothingToShare
	}
	if err := initShareDelegate(); err != nil {
		return err
	}
	found := false
	withDarwinAutoreleasePool(func() {
		array := eachShareService(items, func(service objc.ID, name string) bool {
			if name != title {
				return true
			}
			found = true
			if activeShare != 0 {
				activeShare.Send(objc.RegisterName("autorelease"))
			}
			activeShare = service.Send(objc.RegisterName("retain"))
			return false
		})
		if found {
			activeShare.Send(objc.RegisterName("setDelegate:"), shareDelegate)
			takeFrontForShare()
			activeShare.Send(objc.RegisterName("performWithItems:"), array)
		}
	})
	if !found {
		return fmt.Errorf("platform: sharing service %q is not available for these items", title)
	}
	return nil
}

func initShareDelegate() error {
	if shareDelegate != 0 {
		return nil
	}
	class, err := objc.RegisterClass("OpenPasteShareDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{
			Cmd: objc.RegisterName("sharingService:didShareItems:"),
			Fn:  func(_ objc.ID, _ objc.SEL, _, _ objc.ID) { giveFrontBack() },
		},
		{
			// Cancelling arrives here too.
			Cmd: objc.RegisterName("sharingService:didFailToShareItems:error:"),
			Fn:  func(_ objc.ID, _ objc.SEL, _, _, _ objc.ID) { giveFrontBack() },
		},
	})
	if err != nil {
		return fmt.Errorf("platform: register share delegate: %w", err)
	}
	shareDelegate = objc.ID(class).Send(objc.RegisterName("new"))
	return nil
}

func sharedNSApp() objc.ID {
	return objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication"))
}

// takeFrontForShare activates this app, which owns the service's window:
// without that the window cannot take the keyboard.
func takeFrontForShare() {
	app := sharedNSApp()
	if !objc.Send[bool](app, objc.RegisterName("isActive")) {
		front := objc.ID(objc.GetClass("NSWorkspace")).Send(selSharedWorkspace).Send(selFrontmostApplication)
		if shareReturnApp != 0 {
			shareReturnApp.Send(objc.RegisterName("release"))
		}
		shareReturnApp = front.Send(objc.RegisterName("retain"))
	}
	app.Send(objc.RegisterName("activateIgnoringOtherApps:"), true)
}

// giveFrontBack leaves the front alone when the service moved it on, as Mail
// does by opening its own window.
func giveFrontBack() {
	previous := shareReturnApp
	shareReturnApp = 0
	if previous == 0 {
		return
	}
	app := sharedNSApp()
	if objc.Send[bool](app, objc.RegisterName("isActive")) {
		app.Send(objc.RegisterName("yieldActivationToApplication:"), previous)
		previous.Send(objc.RegisterName("activateWithOptions:"), uint(0))
	}
	previous.Send(objc.RegisterName("autorelease"))
}

func eachShareService(items []ShareItem, visit func(service objc.ID, title string) bool) objc.ID {
	array := nsShareItems(items)
	services := objc.ID(objc.GetClass("NSSharingService")).Send(objc.RegisterName("sharingServicesForItems:"), array)
	count := objc.Send[uint](services, objc.RegisterName("count"))
	for i := range count {
		service := services.Send(objc.RegisterName("objectAtIndex:"), i)
		title := nsStringToGo(service.Send(objc.RegisterName("title")))
		if title == "" {
			continue
		}
		if !visit(service, title) {
			break
		}
	}
	return array
}

func nsShareItems(items []ShareItem) objc.ID {
	array := objc.ID(objc.GetClass("NSMutableArray")).Send(objc.RegisterName("array"))
	url := objc.ID(objc.GetClass("NSURL"))
	for _, item := range items {
		var obj objc.ID
		switch {
		case item.File != "":
			obj = url.Send(objc.RegisterName("fileURLWithPath:"), goToNSString(item.File))
		case item.URL != "":
			obj = url.Send(objc.RegisterName("URLWithString:"), goToNSString(item.URL))
			if obj == 0 {
				obj = goToNSString(item.URL)
			}
		default:
			obj = goToNSString(item.Text)
		}
		if obj != 0 {
			array.Send(objc.RegisterName("addObject:"), obj)
		}
	}
	return array
}

func goToNSString(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), s)
}

func nsImagePNG(img objc.ID) []byte {
	if img == 0 {
		return nil
	}
	tiff := img.Send(objc.RegisterName("TIFFRepresentation"))
	if tiff == 0 {
		return nil
	}
	rep := objc.ID(objc.GetClass("NSBitmapImageRep")).Send(objc.RegisterName("imageRepWithData:"), tiff)
	if rep == 0 {
		return nil
	}
	props := objc.ID(objc.GetClass("NSDictionary")).Send(objc.RegisterName("dictionary"))
	data := rep.Send(objc.RegisterName("representationUsingType:properties:"), uint(nsBitmapImageFileTypePNG), props)
	if data == 0 {
		return nil
	}
	n := objc.Send[uint](data, objc.RegisterName("length"))
	ptr := objc.Send[unsafe.Pointer](data, objc.RegisterName("bytes"))
	if n == 0 || ptr == nil {
		return nil
	}
	return append([]byte(nil), unsafe.Slice((*byte)(ptr), n)...)
}
