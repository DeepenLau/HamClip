//go:build !darwin

package platform

const ShareSupported = false

func ShareServices([]ShareItem) ([]ShareService, error) { return nil, ErrUnsupported }

func Share(string, []ShareItem) error { return ErrUnsupported }
