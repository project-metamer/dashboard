package tracker

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	c := exec.Command("git", append([]string{"-c", "user.name=x", "-c", "user.email=x@localhost"}, args...)...)
	c.Dir = dir
	b, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s", args, b)
	}
	return strings.TrimSpace(string(b))
}

func TestPublish(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs Git")
	}
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			root := t.TempDir()
			remote, other := filepath.Join(root, "remote.git"), filepath.Join(root, "other")
			run(t, root, "init", "-q", "--bare", "-b", "main", "--object-format="+format, remote)
			run(t, root, "clone", "-q", remote, other)
			run(t, other, "checkout", "-q", "-B", "main")
			os.WriteFile(filepath.Join(other, "code.txt"), []byte("one"), 0o644)
			run(t, other, "add", ".")
			run(t, other, "commit", "-qm", "code")
			run(t, other, "push", "-q", "origin", "main")

			s := open(t, filepath.Join(root, "app", "data"))
			d, _ := s.Get()
			d.Publish = &Publish{Repo: remote, Site: "https://example.invalid"}
			b, _ := d.bytes()
			if err := s.write(b); err != nil {
				t.Fatal(err)
			}
			do(t, s, Op{Op: "note.add", Text: "SECRET-MARKER"})
			d, err := s.Publish(context.Background(), pages)
			if err != nil {
				t.Fatal(err)
			}
			if d.Publish.Sent == "" {
				t.Error("the publish time was not saved")
			}
			// Publishing the same thing again adds nothing.
			if _, err := s.Publish(context.Background(), pages); err != nil {
				t.Fatal(err)
			}
			if n := run(t, remote, "rev-list", "--count", "main"); n != "2" {
				t.Errorf("%s commits, want 2", n)
			}
			// Code pushed from elsewhere survives the next publish.
			run(t, other, "pull", "-q", "origin", "main")
			os.WriteFile(filepath.Join(other, "code.txt"), []byte("two"), 0o644)
			run(t, other, "commit", "-qam", "more code")
			run(t, other, "push", "-q", "origin", "main")
			do(t, s, Op{Op: "step.done", ID: "s1.1.1", On: true})
			if _, err := s.Publish(context.Background(), pages); err != nil {
				t.Fatal(err)
			}
			if got := run(t, remote, "show", "main:code.txt"); got != "two" {
				t.Errorf("code.txt is %q", got)
			}
			if got := run(t, remote, "diff", "--name-only", "main~1", "main"); got != "site/state.json" {
				t.Errorf("changed %q, want only site/state.json", got)
			}
			if got := run(t, remote, "log", "-p", "main"); strings.Contains(got, "SECRET-MARKER") {
				t.Error("a private note was pushed")
			}
		})
	}
}

func TestPublishExplainsFailure(t *testing.T) {
	root := t.TempDir()
	s := open(t, filepath.Join(root, "data"))
	d, _ := s.Get()
	d.Publish = &Publish{Repo: filepath.Join(root, "missing.git")}
	b, _ := d.bytes()
	s.write(b)
	if _, err := s.Publish(context.Background(), pages); err == nil {
		t.Fatal("want an error")
	}
	if d, _ := s.Get(); d.Publish.Sent != "" {
		t.Error("a failed publish was recorded as sent")
	}
}
