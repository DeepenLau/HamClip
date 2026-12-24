//go:build darwin

package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const darwinVisionPath = "/System/Library/Frameworks/Vision.framework/Vision"

var loadVision = sync.OnceValue(func() error {
	if err := initDarwinFrontApp(); err != nil {
		return err
	}
	if _, err := purego.Dlopen(darwinVisionPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
		return fmt.Errorf("%w: load Vision: %w", ErrUnsupported, err)
	}
	return nil
})

// RecognizeText reads the text in an encoded image on this computer, a line
// for each line of the image. It cannot be stopped once it has started.
func RecognizeText(ctx context.Context, image []byte) (text string, err error) {
	if err := loadVision(); err != nil {
		return "", err
	}
	if len(image) == 0 {
		return "", errors.New("platform: empty image")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	withDarwinAutoreleasePool(func() {
		data := objc.ID(objc.GetClass("NSData")).Send(objc.RegisterName("dataWithBytes:length:"), unsafe.Pointer(&image[0]), len(image))
		noOptions := objc.ID(objc.GetClass("NSDictionary")).Send(objc.RegisterName("dictionary"))
		handler := objc.ID(objc.GetClass("VNImageRequestHandler")).
			Send(objc.RegisterName("alloc")).
			Send(objc.RegisterName("initWithData:options:"), data, noOptions).
			Send(objc.RegisterName("autorelease"))

		languages := objc.ID(objc.GetClass("NSMutableArray")).Send(objc.RegisterName("array"))
		for _, language := range []string{"zh-Hans", "zh-Hant", "en-US"} {
			languages.Send(objc.RegisterName("addObject:"), goToNSString(language))
		}
		request := objc.ID(objc.GetClass("VNRecognizeTextRequest")).
			Send(objc.RegisterName("new")).
			Send(objc.RegisterName("autorelease"))
		request.Send(objc.RegisterName("setRecognitionLanguages:"), languages)
		request.Send(objc.RegisterName("setUsesLanguageCorrection:"), true)
		request.Send(objc.RegisterName("setPreferBackgroundProcessing:"), true)

		var nsErr objc.ID
		requests := objc.ID(objc.GetClass("NSArray")).Send(objc.RegisterName("arrayWithObject:"), request)
		if !objc.Send[bool](handler, objc.RegisterName("performRequests:error:"), requests, unsafe.Pointer(&nsErr)) {
			err = fmt.Errorf("platform: Vision: %s", nsStringToGo(nsErr.Send(objc.RegisterName("localizedDescription"))))
			return
		}
		results := request.Send(objc.RegisterName("results"))
		var lines []string
		for i := range objc.Send[int](results, objc.RegisterName("count")) {
			best := results.Send(objc.RegisterName("objectAtIndex:"), i).
				Send(objc.RegisterName("topCandidates:"), 1).
				Send(objc.RegisterName("firstObject"))
			if best != 0 {
				lines = append(lines, nsStringToGo(best.Send(objc.RegisterName("string"))))
			}
		}
		text = strings.Join(lines, "\n")
	})
	return text, err
}
