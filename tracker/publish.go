package tracker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

var publishing sync.Mutex

// Publish sends the public site to its Git repository. It works in its own
// copy of the repository, and only ever adds the site folder.
func (s *Store) Publish(ctx context.Context, web fs.FS) (*Doc, error) {
	if !publishing.TryLock() {
		return nil, errors.New("it is already publishing")
	}
	defer publishing.Unlock()
	d, err := s.Get()
	if err != nil {
		return nil, err
	}
	if d.Publish == nil || d.Publish.Repo == "" {
		return nil, errors.New("no repository is set for the website")
	}
	c, err := s.siteChat()
	if err != nil {
		return nil, err
	}
	dir, err := s.beside("website-copy")
	if err != nil {
		return nil, err
	}
	// Long enough to finish a GitHub sign-in in the browser.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
	defer cancel()

	if _, err := os.Stat(filepath.Join(dir, ".git")); errors.Is(err, fs.ErrNotExist) {
		if err := git(ctx, "", "clone", "--quiet", "--branch", "main", "--config", "core.autocrlf=false", d.Publish.Repo, dir); err != nil {
			return nil, err
		}
	}
	for try := 1; ; try++ {
		// Start from what is online, so changes made elsewhere are kept.
		if err := git(ctx, dir, "fetch", "--quiet", d.Publish.Repo, "main"); err != nil {
			return nil, err
		}
		if err := git(ctx, dir, "reset", "--quiet", "--hard", "FETCH_HEAD"); err != nil {
			return nil, err
		}
		if err := writeSite(d, c, web, filepath.Join(dir, "site"), s.now()); err != nil {
			return nil, err
		}
		if err := git(ctx, dir, "add", "--", "site"); err != nil {
			return nil, err
		}
		if git(ctx, dir, "diff", "--cached", "--quiet") == nil {
			break // Already online.
		}
		if err := git(ctx, dir, "-c", "user.name="+d.Owner, "-c", "user.email=tracker@localhost", "-c", "commit.gpgsign=false",
			"commit", "--quiet", "-m", "Update the website"); err != nil {
			return nil, err
		}
		err := git(ctx, dir, "push", "--quiet", d.Publish.Repo, "HEAD:main")
		if err == nil {
			break
		}
		// Someone else may have pushed in between. Try once more from the top.
		if try == 2 {
			return nil, err
		}
	}
	return s.Do(Op{Op: "published"})
}

// Live reports whether the website shows what was last published.
func (s *Store) Live(ctx context.Context) bool {
	d, err := s.Get()
	if err != nil || d.Publish == nil {
		return false
	}
	dir, err := s.beside("website-copy")
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	site := strings.TrimRight(d.Publish.Site, "/")
	if want, err := os.ReadFile(filepath.Join(dir, "site", "chat.json")); err == nil && !online(ctx, site+"/chat.json", want) {
		return false
	}
	want, err := os.ReadFile(filepath.Join(dir, "site", "state.json"))
	return err == nil && online(ctx, site+"/state.json", want)
}

// online reports whether the address serves exactly these bytes.
func online(ctx context.Context, address string, want []byte) bool {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return false
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	got, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	return err == nil && res.StatusCode == http.StatusOK && bytes.Equal(got, want)
}

func gitPath() (string, error) {
	if p, err := exec.LookPath("git"); err == nil {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{filepath.Join(home, "scoop", "shims", "git.exe"), `C:\Program Files\Git\cmd\git.exe`} {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("Git was not found on this computer. Install it from https://git-scm.com, then try again")
}

func git(ctx context.Context, dir string, args ...string) error {
	path, err := gitPath()
	if err != nil {
		return err
	}
	// Git distrusts folders on drives that do not record an owner.
	first := []string{"-c", "safe.directory=*"}
	if runtime.GOOS == "windows" {
		ask := exec.CommandContext(ctx, path, "config", "--get", "credential.helper")
		hideWindow(ask)
		if b, _ := ask.Output(); len(bytes.TrimSpace(b)) == 0 {
			// This comes with Git for Windows and signs in through the browser.
			first = append(first, "-c", "credential.helper=manager")
		}
	}
	c := exec.CommandContext(ctx, path, append(first, args...)...)
	c.Dir = dir
	// There is no terminal to type into: sign-in must use its own window.
	c.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	hideWindow(c)
	var out bytes.Buffer
	c.Stdout, c.Stderr = &out, &out
	err = c.Run()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return errors.New("it took too long. If a GitHub sign-in window opened, finish it, then try again")
	}
	text := strings.TrimSpace(out.String())
	for _, sign := range []string{"could not read Username", "Authentication failed", "Permission to", "error: 403"} {
		if strings.Contains(text, sign) {
			return fmt.Errorf("GitHub did not accept the sign-in on this computer. Git said: %s", text)
		}
	}
	return fmt.Errorf("Git could not finish: %s", text)
}
