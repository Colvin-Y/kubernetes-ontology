package buildinfo

import "strings"

var (
	Version = "dev"
	Commit  = ""
	Date    = ""
)

func Summary(binaryName string) string {
	parts := []string{binaryName, VersionString()}
	if Commit != "" {
		parts = append(parts, "commit "+Commit)
	}
	if Date != "" {
		parts = append(parts, "built "+Date)
	}
	return strings.Join(parts, " ")
}

func VersionString() string {
	version := strings.TrimSpace(Version)
	if version == "" {
		return "dev"
	}
	return version
}
