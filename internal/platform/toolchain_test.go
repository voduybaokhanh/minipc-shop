package platform

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// `go get` can silently raise the `go` directive in go.mod (a newer dependency may require it).
// Docker builds then fail on a golang:<older> base image while local builds still pass, so
// this test fails first, on the dev machine, and says which file to change.
func TestGoDirectiveNotAboveDockerfileToolchain(t *testing.T) {
	root := repoRoot(t)

	modRe := regexp.MustCompile(`(?m)^go (\d+)\.(\d+)`)
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	m := modRe.FindSubmatch(mod)
	if m == nil {
		t.Fatalf("go.mod has no `go X.Y` directive")
	}
	modMinor, _ := strconv.Atoi(string(m[2]))

	dockerfiles, _ := filepath.Glob(filepath.Join(root, "deploy", "Dockerfile*"))
	nested, _ := filepath.Glob(filepath.Join(root, "deploy", "*", "Dockerfile*"))
	dockerfiles = append(dockerfiles, nested...)

	fromRe := regexp.MustCompile(`(?m)^FROM golang:(\d+)\.(\d+)`)
	checked := 0
	for _, f := range dockerfiles {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		fm := fromRe.FindSubmatch(body)
		if fm == nil {
			continue
		}
		checked++
		dockerMinor, _ := strconv.Atoi(string(fm[2]))
		if string(fm[1]) != string(m[1]) || modMinor > dockerMinor {
			t.Errorf("go.mod requires go %s.%s but %s builds with golang:%s.%s: "+
				"pin the dependency that raised the `go` directive, or bump the Dockerfile base image",
				m[1], m[2], f, fm[1], fm[2])
		}
	}
	if checked == 0 {
		t.Fatalf("no `FROM golang:X.Y` line found under deploy/: update this test if the Dockerfiles moved")
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("go.mod not found above %s", dir)
		}
		dir = parent
	}
}
