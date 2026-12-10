//go:build dot

package update

// releases is where the Echo Dot's releases are published: a project of its own, so a Dot release never
// becomes the Show's "latest", and the Show's never the Dot's.
// echo-jarvis-os: our fork's releases, signed with our key (trust.go).
const releases = "https://github.com/fschubi/techo5-dot/releases"
