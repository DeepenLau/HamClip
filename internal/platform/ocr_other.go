//go:build !darwin && !windows

package platform

import "context"

func RecognizeText(context.Context, []byte) (string, error) {
	return "", ErrUnsupported
}
