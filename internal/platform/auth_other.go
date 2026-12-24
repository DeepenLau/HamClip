//go:build !darwin && !windows

package platform

import "context"

func Authenticate(context.Context, string) error { return ErrUnsupported }
