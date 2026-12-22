package app

import "errors"

var (
	// ErrBase is the wrap target for message-only failures with no deeper cause.
	ErrBase = errors.New("app error")
	// ErrAPKTooLarge marks a patched APK over the configured size cap.
	// It is a package skip, not a plumbing failure.
	ErrAPKTooLarge = errors.New("apk too large")
	// errStopWalk ends the version walk after a version has already staged (INV-05).
	errStopWalk = errors.New("do not try another version")
)
