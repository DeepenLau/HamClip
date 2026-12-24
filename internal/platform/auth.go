package platform

import "errors"

// ErrAuthRefused means the user cancelled or was not recognized.
var ErrAuthRefused = errors.New("platform: authentication refused")
