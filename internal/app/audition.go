package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

var (
	// errNoOpener reports a platform this build cannot hand a file to: auditioning
	// relies on the desktop's own MIDI player.
	errNoOpener = fault.Code{
		ID:   "app.no_system_opener",
		Kind: fault.NotFound,
	}
	errEmptyAudition = fault.Code{
		ID:   "app.empty_audition",
		Kind: fault.InvalidInput,
	}
)

// audition writes a rendered song to the cache and asks the desktop to play it. The
// rendering is a MIDI file made from the ROM's own tracks, so the notes, tempo and
// loop points are the ROM's while the instruments are the desktop player's: the
// pinned editor drives a Windows build of Sappy through its window messages, which
// neither runs here nor belongs here.
//
// The file name carries a digest of the rendering, so asking for a song twice reuses
// one file and an edited song never plays the previous rendering.
func audition(name string, content []byte) (err error) {
	defer func() {
		err = fault.Wrap(err, "app.audition", fault.Context{
			Path: name,
		})
	}()
	dir, err := auditionDir()
	if err != nil {
		return err
	}
	return auditionInto(dir, name, content, openWithSystem)
}

// auditionInto is audition with the directory and the opener supplied, so a test can
// state what lands on disk without starting a player.
func auditionInto(
	dir, name string,
	content []byte,
	open func(string) error,
) error {
	if len(content) == 0 {
		return errEmptyAudition
	}
	digest := sha256.Sum256(content)
	path := filepath.Join(
		dir,
		fmt.Sprintf(
			"%s-%s.mid",
			safeStem(name),
			hex.EncodeToString(digest[:4]),
		),
	)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		return fault.Wrap(err, "app.write_audition", fault.Context{
			Path: path,
		})
	}
	return fault.Wrap(
		open(path),
		"app.open_audition",
		fault.Context{
			Path: path,
		},
	)
}

// auditionDir keeps renderings under the cache directory, beside the log and the
// developer session: a rendering is scratch, not a document the operator saves.
func auditionDir() (string, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", fault.Wrap(err, "app.audition_cache", fault.Context{})
	}
	dir := filepath.Join(root, "febuildergba-mygo", "audition")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fault.Wrap(
			err,
			"app.audition_cache",
			fault.Context{
				Path: dir,
			},
		)
	}
	return dir, nil
}

// safeStem keeps the parts of a suggested name a file system and a URL accept, so the
// player receives a plain file name rather than one escaped by the shell.
func safeStem(name string) string {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	var stem strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9', r == '-', r == '_':
			stem.WriteRune(r)
		case r == ' ':
			stem.WriteRune('-')
		}
	}
	if stem.Len() == 0 {
		return "song"
	}
	return stem.String()
}

// openWithSystem hands a file to the desktop's default application.
func openWithSystem(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return startProcess("open", path)
	case "linux":
		if command, err := exec.LookPath("xdg-open"); err == nil {
			return startProcess(command, path)
		}
	}
	return errNoOpener
}
