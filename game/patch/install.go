package patch

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// ErrInstall marks an unusable install operation.
var ErrInstall = fault.Code{
	ID:   "game.invalid_patch_install",
	Kind: fault.InvalidInput,
}

// ErrUnsupportedInstall marks a recognized installer operation that this
// build does not implement yet.
var ErrUnsupportedInstall = fault.Code{
	ID:   "game.unsupported_patch_install",
	Kind: fault.Unsupported,
}

// Source injects the session's range write protection for installs and the
// ROM-derived macros an assembly payload resolves.
type Source struct {
	ProtectRange func(data []byte, owner romwrite.Owner, region romwrite.Range) error
	Prelude      func(data []byte) Prelude
	// Original returns the unmodified image when the operator supplied one; the
	// UNINSTALL operations restore bytes from it.
	Original func() ([]byte, bool)
	// Loaded holds the installs earlier sessions stored beside the ROM, oldest
	// first. They are listed and revertable exactly like the ones this session
	// applies.
	Loaded []InstallRecord
	// Remember stores one applied install beside the ROM. A failure is reported
	// after the edit stands, because the bytes are already written.
	Remember func(InstallRecord) error
}

// Editor owns patch install drafts against one document.
type Editor struct {
	context *edit.Context
	catalog Catalog
	source  Source
	texts   text.Format
	// records remembers the installs this session applied, so the same settings
	// can be reverted later without an unmodified ROM.
	records []InstallRecord
}

func NewEditor(
	context *edit.Context,
	catalog Catalog,
	source Source,
	texts text.Format,
) *Editor {
	return &Editor{
		context: context,
		catalog: catalog,
		source:  source,
		texts:   texts,
		records: slices.Clone(source.Loaded),
	}
}

// installDisplayBytes bounds the byte excerpts kept for the preview.
const installDisplayBytes = 32

// installPreviewMoves bounds the moves returned for display. Large text installs
// plan thousands of writes; the commit keeps all of them, while the preview lists
// the leading ones and reports the total.
const installPreviewMoves = 128

func displayExcerpt(data []byte) []byte {
	if len(data) > installDisplayBytes {
		data = data[:installDisplayBytes]
	}
	return append([]byte(nil), data...)
}
