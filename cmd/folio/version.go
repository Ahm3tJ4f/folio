package main

import (
	"regexp"
	"runtime/debug"
	"strings"
)

// pseudoVersion matches the versions that Go makes for a commit that has no
// tag, such as v0.0.0-20261213122108-d963597926f6.
var pseudoVersion = regexp.MustCompile(`-(\d{14})-([0-9a-f]{12})(\+dirty)?$`)

// buildVersion returns the version of folio. A release gets its version
// from goreleaser, or from "go install ...@v1.2.3". A build from source
// gives the commit that it was built from, its date, and "dirty" if the
// files had changes that were not committed.
func buildVersion() string {
	if Version != "" {
		if len(CommitSHA) >= 7 {
			return Version + " (" + CommitSHA[:7] + ")"
		}
		return Version
	}

	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	return versionOf(info)
}

// versionOf returns the version of folio from the information that Go puts
// in the binary.
func versionOf(info *debug.BuildInfo) string {
	main := info.Main.Version
	if main != "" && main != "(devel)" && !pseudoVersion.MatchString(main) {
		return strings.TrimPrefix(main, "v")
	}

	var revision, date string
	dirty := strings.HasSuffix(main, "+dirty")
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.time":
			date, _, _ = strings.Cut(s.Value, "T")
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if revision == "" {
		if m := pseudoVersion.FindStringSubmatch(main); m != nil {
			revision = m[2]
			date = m[1][:4] + "-" + m[1][4:6] + "-" + m[1][6:8]
		}
	}
	if revision == "" {
		return "dev"
	}

	version := "dev-" + revision[:min(7, len(revision))]
	if dirty {
		version += "-dirty"
	}
	if date != "" {
		version += " (" + date + ")"
	}
	return version
}
