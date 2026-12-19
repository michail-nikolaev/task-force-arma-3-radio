package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestMain keeps the tests' log out of the folder a player's Arma logs to.
func TestMain(m *testing.M) {
	logPath = func() string { return "" }
	os.Exit(m.Run())
}

// TestVersionCarriesMarker holds the prefix the TBDSpeak client recognises its
// extension by. It is spelled out here rather than taken from version.go, so
// that changing it there fails.
func TestVersionCarriesMarker(t *testing.T) {
	if want := "TBDSpeak-TFAR "; !strings.HasPrefix(version, want) {
		t.Fatalf("version = %q, must start with %q; see the comment above versionPrefix", version, want)
	}
}

// TestBuildVersionIsAConstantNumber pins the other half of the contract: the
// version is a hand-maintained number, not something a build script stamps,
// so two builds of the same source carry the same string and the same hash —
// which is what lets a BattlEye-whitelisted DLL stay whitelisted.
func TestBuildVersionIsAConstantNumber(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(buildVersion) {
		t.Fatalf("buildVersion = %q, want a plain major.minor.patch", buildVersion)
	}
}
