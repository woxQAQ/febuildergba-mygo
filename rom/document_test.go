package rom_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// These tests protect the core guarantees of the ROM document model,
// including persistence and saved-content workflows.

// ROM-INV-1: revision 单调递增
//
// 每次 Apply/Undo/Redo 都必须增加 revision。这确保 stale 检测正确工作。
// 如果 revision 可以回退或停滞，基于旧 revision 的操作可能会被错误接受。
func TestDocument_RevisionMonotonic(t *testing.T) {
	d := newTestDocument(t, 0x100)

	revisions := []uint64{
		d.State().Revision,
	}

	// Apply 应该增加 revision
	_ = d.Apply(
		revisions[len(revisions)-1],
		"write1",
		[]rom.Change{
			{
				Offset: 0x10,
				Data: []byte{
					0x42,
				},
			},
		},
	)
	revisions = append(revisions, d.State().Revision)
	if revisions[1] <= revisions[0] {
		t.Errorf(
			"Apply did not increase revision: %d -> %d",
			revisions[0],
			revisions[1],
		)
	}

	// Undo 应该增加 revision（虽然回退状态，但 revision 仍前进）
	d.Undo()
	revisions = append(revisions, d.State().Revision)
	if revisions[2] <= revisions[1] {
		t.Errorf(
			"Undo did not increase revision: %d -> %d",
			revisions[1],
			revisions[2],
		)
	}

	// Redo 应该增加 revision
	d.Redo()
	revisions = append(revisions, d.State().Revision)
	if revisions[3] <= revisions[2] {
		t.Errorf(
			"Redo did not increase revision: %d -> %d",
			revisions[2],
			revisions[3],
		)
	}

	// 验证单调性：每个 revision 都严格大于前一个
	for i := 1; i < len(revisions); i++ {
		if revisions[i] <= revisions[i-1] {
			t.Errorf(
				"Revision not monotonic: [%d]=%d <= [%d]=%d",
				i,
				revisions[i],
				i-1,
				revisions[i-1],
			)
		}
	}
}

// ROM-INV-3: Dirty 对应与最近成功保存内容的差异。
//
// 保存、撤销和重做共同决定当前内容是否仍有未保存修改。
func TestDocument_SavedState(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.gba")
	if err := os.WriteFile(
		path,
		bytes.Repeat([]byte{
			0x00,
		}, 0x100),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	d, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	// 初始状态：未修改
	if d.State().Dirty {
		t.Error("New document should not be dirty")
	}

	// Apply 后：有修改
	rev := d.State().Revision
	_ = d.Apply(rev, "change", []rom.Change{
		{
			Offset: 0x10,
			Data: []byte{
				0x42,
			},
		},
	})
	if !d.State().Dirty {
		t.Error("Document should be dirty after Apply")
	}

	// Undo 后：回到初始状态，应该不 dirty
	d.Undo()
	if d.State().Dirty {
		t.Error("Document should not be dirty after undoing to initial state")
	}

	// Redo 后：又有修改
	d.Redo()
	if !d.State().Dirty {
		t.Error("Document should be dirty after redoing change")
	}

	// 保存后：不 dirty
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	if d.State().Dirty {
		t.Error("Document should not be dirty after save")
	}

	// 新的修改：又 dirty
	rev = d.State().Revision
	_ = d.Apply(
		rev,
		"change2",
		[]rom.Change{
			{
				Offset: 0x20,
				Data: []byte{
					0x99,
				},
			},
		},
	)
	if !d.State().Dirty {
		t.Error("Document should be dirty after new change")
	}
}

// ROM-INV-4: Undo 完全恢复字节
//
// Undo 必须精确恢复修改前的字节，不能有任何偏差。
// 这是撤销功能的核心保证：用户必须能无损回滚操作。
func TestDocument_UndoRestoresBytes(t *testing.T) {
	d := newTestDocument(t, 0x100)

	// 记录初始快照
	original := d.Snapshot().Data

	// 修改多个区域
	rev := d.State().Revision
	changes := []rom.Change{
		{
			Offset: 0x10,
			Data: []byte{
				0xAA,
				0xBB,
				0xCC,
			},
		},
		{
			Offset: 0x50,
			Data: []byte{
				0x11,
				0x22,
			},
		},
		{
			Offset: 0x90,
			Data: []byte{
				0xFF,
			},
		},
	}
	if err := d.Apply(rev, "multi", changes); err != nil {
		t.Fatal(err)
	}

	// 验证修改生效
	modified := d.Snapshot().Data
	if bytes.Equal(original, modified) {
		t.Fatal("Apply did not change data")
	}

	// Undo
	if !d.Undo() {
		t.Fatal("Undo returned false")
	}

	// 验证完全恢复
	restored := d.Snapshot().Data
	if !bytes.Equal(original, restored) {
		t.Errorf(
			"Undo did not restore bytes:\noriginal: %x\nrestored: %x",
			original[:0x100],
			restored[:0x100],
		)
	}
}

// ROM-INV-5: 重叠写入被拒绝
//
// 同一次 Apply 中的多个 Change 不能重叠，这会导致模糊的语义。
// 例如：rom.Change{0x10, [0xAA]} 和 rom.Change{0x10, [0xBB]} 重叠，应该被拒绝。
func TestDocument_OverlappingWrites(t *testing.T) {
	d := newTestDocument(t, 0x100)

	tests := []struct {
		name    string
		changes []rom.Change
		wantErr bool
	}{
		{
			name: "non-overlapping",
			changes: []rom.Change{
				{
					Offset: 0x10,
					Data: []byte{
						0xAA,
					},
				},
				{
					Offset: 0x20,
					Data: []byte{
						0xBB,
					},
				},
			},
			wantErr: false,
		},
		{
			name: "adjacent (should succeed)",
			changes: []rom.Change{
				{
					Offset: 0x10,
					Data: []byte{
						0xAA,
						0xBB,
					},
				},
				{
					Offset: 0x12,
					Data: []byte{
						0xCC,
					},
				},
			},
			wantErr: false,
		},
		{
			name: "exact overlap",
			changes: []rom.Change{
				{
					Offset: 0x10,
					Data: []byte{
						0xAA,
					},
				},
				{
					Offset: 0x10,
					Data: []byte{
						0xBB,
					},
				},
			},
			wantErr: true,
		},
		{
			name: "partial overlap",
			changes: []rom.Change{
				{
					Offset: 0x10,
					Data: []byte{
						0xAA,
						0xBB,
						0xCC,
					},
				},
				{
					Offset: 0x12,
					Data: []byte{
						0xDD,
						0xEE,
					},
				},
			},
			wantErr: true,
		},
		{
			name: "contained",
			changes: []rom.Change{
				{
					Offset: 0x10,
					Data: []byte{
						0xAA,
						0xBB,
						0xCC,
						0xDD,
					},
				},
				{
					Offset: 0x11,
					Data: []byte{
						0xFF,
					},
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rev := d.State().Revision
			err := d.Apply(rev, tt.name, tt.changes)
			if (err != nil) != tt.wantErr {
				t.Errorf("Apply() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// ROM-INV-6: Stale revision 被拒绝
//
// 基于过期 revision 的修改必须被拒绝，防止竞态和数据不一致。
// 这是并发安全和长任务保护的基础。
func TestDocument_StaleRevision(t *testing.T) {
	d := newTestDocument(t, 0x100)

	// 记录初始 revision
	rev1 := d.State().Revision

	// 第一次修改
	if err := d.Apply(
		rev1,
		"op1",
		[]rom.Change{
			{
				Offset: 0x10,
				Data: []byte{
					0x01,
				},
			},
		},
	); err != nil {
		t.Fatal(err)
	}

	// 尝试基于过期的 rev1 再次修改：应该被拒绝
	err := d.Apply(
		rev1,
		"op2",
		[]rom.Change{
			{
				Offset: 0x20,
				Data: []byte{
					0x02,
				},
			},
		},
	)
	if !errors.Is(err, rom.ErrStale) {
		t.Errorf("Expected rom.ErrStale when using old revision, got: %v", err)
	}

	// 使用当前 revision 应该成功
	rev2 := d.State().Revision
	if err := d.Apply(
		rev2,
		"op3",
		[]rom.Change{
			{
				Offset: 0x30,
				Data: []byte{
					0x03,
				},
			},
		},
	); err != nil {
		t.Errorf("Apply with current revision should succeed: %v", err)
	}
}

// Concurrent snapshots must remain consistent while edits are applied.
func TestDocument_ConcurrentSnapshots(t *testing.T) {
	d := newTestDocument(t, 0x10000)

	// 启动多个 goroutine 并发读取快照
	var wg sync.WaitGroup
	const readers = 10
	errors := make(chan error, readers)

	for range readers {
		wg.Go(func() {
			for range 100 {
				snap := d.Snapshot()
				if len(snap.Data) != 0x10000 {
					errors <- rom.ErrSize
					return
				}
			}
		})
	}

	// 同时执行一些写操作
	for i := range 50 {
		rev := d.State().Revision
		offset := i * 0x100
		_ = d.Apply(
			rev,
			"write",
			[]rom.Change{
				{
					Offset: offset,
					Data: []byte{
						byte(i),
					},
				},
			},
		)
	}

	wg.Wait()
	close(errors)

	for err := range errors {
		t.Errorf("Concurrent read failed: %v", err)
	}
}

// 边界条件测试

func TestDocument_EmptyChanges(t *testing.T) {
	d := newTestDocument(t, 0x100)
	rev := d.State().Revision

	// 空 changes 应该成功但不记录操作
	err := d.Apply(rev, "noop", []rom.Change{})
	if err != nil {
		t.Errorf("Empty changes should succeed: %v", err)
	}

	// 不应该产生可撤销的操作
	if d.State().CanUndo {
		t.Error("Empty changes should not create undo point")
	}
}

func TestDocument_IdenticalWrite(t *testing.T) {
	d := newTestDocument(t, 0x100)

	// 写入相同的值（no-op）
	rev := d.State().Revision
	original := d.Snapshot().Data[0x10]
	err := d.Apply(
		rev,
		"same",
		[]rom.Change{
			{
				Offset: 0x10,
				Data: []byte{
					original,
				},
			},
		},
	)
	if err != nil {
		t.Errorf("Identical write should succeed: %v", err)
	}

	// 不应该产生可撤销的操作
	if d.State().CanUndo {
		t.Error("Identical write should not create undo point")
	}
}

func TestDocument_OutOfBounds(t *testing.T) {
	d := newTestDocument(t, 0x100)
	rev := d.State().Revision

	tests := []struct {
		name   string
		change rom.Change
	}{
		{"negative offset", rom.Change{
			Offset: -1,
			Data: []byte{
				0x42,
			},
		}},
		{"offset beyond size", rom.Change{
			Offset: 0x101,
			Data: []byte{
				0x42,
			},
		}},
		{
			"length overflow",
			rom.Change{
				Offset: 0x90,
				Data: bytes.Repeat([]byte{
					0x42,
				}, 0x100),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := d.Apply(rev, tt.name, []rom.Change{
				tt.change,
			})
			if err == nil || !errors.Is(err, rom.ErrRange) {
				t.Errorf("Expected rom.ErrRange, got: %v", err)
			}
		})
	}
}

func TestDocument_UndoRedoEmpty(t *testing.T) {
	d := newTestDocument(t, 0x100)

	// 初始状态不能 undo
	if d.Undo() {
		t.Error("Undo on empty history should return false")
	}

	// 初始状态不能 redo
	if d.Redo() {
		t.Error("Redo on empty history should return false")
	}

	// Apply 一次修改
	rev := d.State().Revision
	_ = d.Apply(rev, "op", []rom.Change{
		{
			Offset: 0x10,
			Data: []byte{
				0x42,
			},
		},
	})

	// 现在可以 undo
	if !d.Undo() {
		t.Error("Should be able to undo after apply")
	}

	// Undo 后不能再 undo
	if d.Undo() {
		t.Error("Should not be able to undo twice")
	}

	// 但可以 redo
	if !d.Redo() {
		t.Error("Should be able to redo after undo")
	}

	// Redo 后不能再 redo
	if d.Redo() {
		t.Error("Should not be able to redo twice")
	}
}

// Helper: 创建测试文档
func newTestDocument(t *testing.T, size int) *rom.Document {
	t.Helper()
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.gba")
	if err := os.WriteFile(
		path,
		bytes.Repeat([]byte{
			0x00,
		}, size),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	d, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestExpandedEditHistory(t *testing.T) {
	doc := newTestDocument(t, 16)
	before := doc.Snapshot()
	edit := rom.Edit{
		Size: 24,
		Changes: []rom.Change{
			{
				Offset: 4,
				Data: []byte{
					0x20,
					0,
					0,
					8,
				},
			},
			{
				Offset: 14,
				Data: []byte{
					1,
					2,
					3,
					4,
				},
			}, // Crosses the old end of file.
			{
				Offset: 20,
				Data: []byte{
					5,
					6,
				},
			},
		},
	}
	if err := doc.ApplyEdit(before.Revision, "move", edit); err != nil {
		t.Fatal(err)
	}
	after := doc.Snapshot()
	if len(after.Data) != 24 ||
		!bytes.Equal(after.Data[14:20], []byte{
			1,
			2,
			3,
			4,
			0xFF,
			0xFF,
		}) ||
		!bytes.Equal(after.Data[20:], []byte{
			5,
			6,
			0xFF,
			0xFF,
		}) {
		t.Fatalf("expanded bytes: %x", after.Data)
	}
	// History owns its bytes, independently of the caller's buffers.
	edit.Changes[0].Data[0] = 0xFF
	if err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	if !doc.Undo() || !bytes.Equal(before.Data, doc.Snapshot().Data) ||
		!doc.State().Dirty {
		t.Fatal("undo lost original bytes, size or saved state")
	}
	if !doc.Redo() || !bytes.Equal(after.Data, doc.Snapshot().Data) ||
		doc.State().Dirty {
		t.Fatal("redo lost expansion or saved state")
	}
	if !doc.Undo() {
		t.Fatal("cannot undo again")
	}
	if err := doc.Apply(
		doc.State().Revision,
		"branch",
		[]rom.Change{
			{
				Offset: 1,
				Data: []byte{
					9,
				},
			},
		},
	); err != nil {
		t.Fatal(err)
	}
	if doc.State().CanRedo || doc.State().Size != len(before.Data) {
		t.Fatal("discarded expansion survived history branch")
	}
}

func TestInvalidExpansionIsAtomic(t *testing.T) {
	doc := newTestDocument(t, 16)
	before := doc.Snapshot()
	for _, edit := range []rom.Edit{
		{
			Size: 15,
		},
		{
			Size: rom.MaxSize + 1,
		},
		{
			Size: 24,
			Changes: []rom.Change{
				{
					Offset: 4,
					Data: []byte{
						1,
					},
				},
				{
					Offset: 24,
					Data: []byte{
						2,
					},
				},
			},
		},
		{
			Size: 24,
			Changes: []rom.Change{
				{
					Offset: 16,
					Data: []byte{
						1,
						2,
					},
				},
				{
					Offset: 17,
					Data: []byte{
						3,
					},
				},
			},
		},
	} {
		if err := doc.ApplyEdit(before.Revision, "invalid", edit); err == nil {
			t.Fatal("invalid edit accepted")
		}
		if doc.State().Revision != before.Revision || doc.State().CanUndo ||
			doc.State().Dirty ||
			!bytes.Equal(before.Data, doc.Snapshot().Data) {
			t.Fatal("failed edit changed bytes, size or history")
		}
	}
	if err := doc.ApplyEdit(
		before.Revision+1,
		"stale",
		rom.Edit{
			Size: 24,
		},
	); !errors.Is(
		err,
		rom.ErrStale,
	) {
		t.Fatalf("stale expansion: %v", err)
	}
	if err := doc.ApplyEdit(
		before.Revision,
		"resize",
		rom.Edit{
			Size: 24,
		},
	); err != nil {
		t.Fatal(err)
	}
	if !doc.Undo() || !bytes.Equal(before.Data, doc.Snapshot().Data) {
		t.Fatal("expansion without writes did not undo")
	}
}

func TestSaveFailureCanBeDiagnosedAndRecovered(t *testing.T) {
	path := filepath.Join(t.TempDir(), "document.gba")
	original := make([]byte, 4096)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	path = doc.State().Path
	if err := doc.Apply(
		doc.State().Revision,
		"edit",
		[]rom.Change{
			{
				Offset: 0x200,
				Data: []byte{
					0xAA,
				},
			},
		},
	); err != nil {
		t.Fatal(err)
	}
	before := doc.Snapshot()

	// A regular file occupying the backup directory prevents publication.
	backupPath := path + ".backups"
	if err := os.WriteFile(backupPath, []byte("blocked"), 0o600); err != nil {
		t.Fatal(err)
	}
	err = doc.Save()
	if fault.CodeOf(err).Kind != fault.IO {
		t.Fatalf("backup failure category: %v", err)
	}
	pathErr, ok := errors.AsType[*fs.PathError](err)
	if !ok || pathErr.Path != backupPath {
		t.Fatalf("lost backup filesystem cause: %v", err)
	}
	var backup bool
	for frame := range fault.Frames(err) {
		if frame.Op == "rom.backup" && frame.Context.Path == path {
			backup = true
		}
	}
	if !backup {
		t.Fatalf("backup stage is missing: %v", err)
	}
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(onDisk, original) || !doc.State().Dirty ||
		doc.State().Revision != before.Revision || !bytes.Equal(doc.Snapshot().Data, before.Data) {
		t.Fatal("failed save changed the file or checkpoint")
	}
	leftovers, err := filepath.Glob(
		filepath.Join(filepath.Dir(path), ".febuilder-save-*"),
	)
	if err != nil || len(leftovers) != 0 {
		t.Fatalf("failed save left temporary files: %v, %v", leftovers, err)
	}
	if err := os.Remove(backupPath); err != nil {
		t.Fatal(err)
	}
	if err := doc.Save(); err != nil {
		t.Fatalf("save did not recover after fixing backup directory: %v", err)
	}
	if doc.State().Dirty {
		t.Fatal("successful retry did not publish the checkpoint")
	}
	backups, err := filepath.Glob(filepath.Join(backupPath, "*.gba"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("missing backup: %v, %v", backups, err)
	}
	backupData, err := os.ReadFile(backups[0])
	if err != nil || !bytes.Equal(backupData, original) {
		t.Fatalf("backup lost original data: %v", err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	err = doc.Save()
	if fault.CodeOf(err) != rom.ErrExternalChange ||
		!errors.Is(err, rom.ErrExternalChange) ||
		!errors.Is(err, fs.ErrNotExist) {
		t.Fatalf(
			"deleted source must report a conflict while retaining ENOENT: %v",
			err,
		)
	}
	recoveredPath := filepath.Join(filepath.Dir(path), "recovered.gba")
	if err := doc.SaveAs(recoveredPath, false); err != nil {
		t.Fatal(err)
	}
	reopened, err := rom.Open(recoveredPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reopened.Snapshot().Data, before.Data) ||
		doc.State().Dirty {
		t.Fatal("save-as recovery lost the edited snapshot")
	}
}

// These existing file-workflow checks use the production document save path.
// Session editing and version coverage live beside the game package.
func TestDocument_PersistAfterSaveAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.gba")
	if err := testutil.NewMinimalFE8U().Save(path); err != nil {
		t.Fatal(err)
	}
	doc, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Apply(
		doc.State().Revision,
		"edit",
		[]rom.Change{
			{
				Offset: 0x200,
				Data: []byte{
					0xAA,
					0xBB,
					0xCC,
				},
			},
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	reopened, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(doc.Snapshot().Data, reopened.Snapshot().Data) ||
		doc.State().Dirty {
		t.Fatal("save and reopen lost document contents or saved state")
	}
}

func TestDocument_UndoBeforeSaveDoesNotPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.gba")
	if err := testutil.NewMinimalFE8U().Save(path); err != nil {
		t.Fatal(err)
	}
	doc, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	original := doc.Snapshot().Data
	if err := doc.Apply(
		doc.State().Revision,
		"temporary edit",
		[]rom.Change{
			{
				Offset: 0x200,
				Data: []byte{
					0xFF,
				},
			},
		},
	); err != nil {
		t.Fatal(err)
	}
	if !doc.Undo() {
		t.Fatal("cannot undo")
	}
	if err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	reopened, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, reopened.Snapshot().Data) {
		t.Fatal("undone bytes persisted")
	}
}

func TestDocument_DetectsExternalChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.gba")
	if err := testutil.NewMinimalFE8U().Save(path); err != nil {
		t.Fatal(err)
	}
	doc, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := doc.ExternalChanged(); err != nil || changed {
		t.Fatalf("new document reports external change: %v, %v", changed, err)
	}
	data := doc.Snapshot().Data
	data[0x200] = 0x99
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if changed, err := doc.ExternalChanged(); err != nil || !changed {
		t.Fatalf("external change missed: %v, %v", changed, err)
	}
}

func TestSavedContentAfterManualRevert(t *testing.T) {
	original := []byte{
		0x10,
		0x20,
		0x30,
		0x40,
		0x50,
		0x60,
		0x70,
		0x80,
	}
	doc := openContentDocument(t, original)
	initial := doc.Snapshot()

	applyContent(t, doc, "first edit", 2, []byte{
		0xAA,
		0xBB,
		0xCC,
	})
	assertContentState(
		t,
		doc,
		[]byte{
			0x10,
			0x20,
			0xAA,
			0xBB,
			0xCC,
			0x60,
			0x70,
			0x80,
		},
		true,
	)
	applyContent(t, doc, "overlapping edit", 3, []byte{
		0xDD,
		0xEE,
	})
	applyContent(t, doc, "restore part", 2, original[2:4])
	assertContentState(
		t,
		doc,
		[]byte{
			0x10,
			0x20,
			0x30,
			0x40,
			0xEE,
			0x60,
			0x70,
			0x80,
		},
		true,
	)
	applyContent(t, doc, "restore remainder", 4, original[4:5])
	assertContentState(t, doc, original, false)
	state := doc.State()
	if !state.CanUndo || state.CanRedo ||
		state.UndoLabel != "restore remainder" ||
		state.Revision <= initial.Revision {
		t.Fatalf("restoring saved bytes lost edit history: %+v", state)
	}
	if err := doc.Apply(
		initial.Revision,
		"stale",
		[]rom.Change{
			{
				Offset: 0,
				Data: []byte{
					0xFF,
				},
			},
		},
	); !errors.Is(
		err,
		rom.ErrStale,
	) {
		t.Fatalf("restoring bytes accepted an outdated edit: %v", err)
	}
	if !doc.Undo() {
		t.Fatal("cannot undo manual restoration")
	}
	assertContentState(
		t,
		doc,
		[]byte{
			0x10,
			0x20,
			0x30,
			0x40,
			0xEE,
			0x60,
			0x70,
			0x80,
		},
		true,
	)
	if !doc.Redo() {
		t.Fatal("cannot redo manual restoration")
	}
	assertContentState(t, doc, original, false)
	if !doc.Undo() {
		t.Fatal("cannot undo before branching")
	}
	applyContent(t, doc, "restore on new branch", 4, original[4:5])
	assertContentState(t, doc, original, false)
	if doc.State().CanRedo {
		t.Fatal("discarded history survived the new branch")
	}
	if err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(
		doc.State().Path + ".backups",
	); !errors.Is(
		err,
		os.ErrNotExist,
	) {
		t.Fatalf("unchanged content created a backup: %v", err)
	}
}

func TestSavedContentFollowsSuccessfulSave(t *testing.T) {
	for _, saveAs := range []bool{
		false,
		true,
	} {
		name := "save"
		if saveAs {
			name = "save as"
		}
		t.Run(name, func(t *testing.T) {
			original := []byte{
				0x10,
				0x20,
				0x30,
				0x40,
			}
			saved := []byte{
				0x10,
				0xAA,
				0x30,
				0x40,
			}
			doc := openContentDocument(t, original)
			applyContent(t, doc, "saved edit", 1, []byte{
				0xAA,
			})
			var err error
			if saveAs {
				err = doc.SaveAs(filepath.Join(t.TempDir(), "copy.gba"), false)
			} else {
				err = doc.Save()
			}
			if err != nil {
				t.Fatal(err)
			}
			assertContentState(t, doc, saved, false)
			applyContent(t, doc, "temporary edit", 1, []byte{
				0xBB,
			})
			assertContentState(t, doc, []byte{
				0x10,
				0xBB,
				0x30,
				0x40,
			}, true)
			applyContent(t, doc, "restore saved value", 1, []byte{
				0xAA,
			})
			assertContentState(t, doc, saved, false)
			applyContent(t, doc, "restore original value", 1, original[1:2])
			assertContentState(t, doc, original, true)
			if !doc.Undo() {
				t.Fatal("cannot return to saved content")
			}
			assertContentState(t, doc, saved, false)
			if err := doc.Save(); err != nil {
				t.Fatal(err)
			}
			if !doc.Redo() {
				t.Fatal("saving discarded redo history")
			}
			assertContentState(t, doc, original, true)
			reopened, err := rom.Open(doc.State().Path)
			if err != nil {
				t.Fatal(err)
			}
			assertContentState(t, reopened, saved, false)
		})
	}
}

func TestSavedContentWithExpansionAndHistoryBranch(t *testing.T) {
	original := []byte{
		0x10,
		0x20,
		0x30,
		0x40,
	}
	expanded := []byte{
		0x10,
		0x20,
		0xAA,
		0xBB,
		0xCC,
		0xDD,
		0xFF,
		0xFF,
	}
	doc := openContentDocument(t, original)
	if err := doc.ApplyEdit(doc.State().Revision, "expand and write", rom.Edit{
		Size: 8,
		Changes: []rom.Change{
			{
				Offset: 2,
				Data: []byte{
					0xAA,
					0xBB,
					0xCC,
					0xDD,
				},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	assertContentState(t, doc, expanded, true)
	if err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	assertContentState(t, doc, expanded, false)
	if !doc.Undo() {
		t.Fatal("cannot undo saved expansion")
	}
	assertContentState(t, doc, original, true)
	if err := doc.ApplyEdit(
		doc.State().Revision,
		"expand on new branch",
		rom.Edit{
			Size: 8,
		},
	); err != nil {
		t.Fatal(err)
	}
	assertContentState(
		t,
		doc,
		[]byte{
			0x10,
			0x20,
			0x30,
			0x40,
			0xFF,
			0xFF,
			0xFF,
			0xFF,
		},
		true,
	)
	applyContent(t, doc, "restore expanded content", 2, expanded[2:6])
	assertContentState(t, doc, expanded, false)
	if !doc.Undo() {
		t.Fatal("cannot undo content restoration")
	}
	if !doc.Undo() {
		t.Fatal("cannot undo the new expansion branch")
	}
	assertContentState(t, doc, original, true)
	if err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	assertContentState(t, doc, original, false)
	if !doc.Redo() {
		t.Fatal("cannot redo expansion after saving shorter content")
	}
	assertContentState(
		t,
		doc,
		[]byte{
			0x10,
			0x20,
			0x30,
			0x40,
			0xFF,
			0xFF,
			0xFF,
			0xFF,
		},
		true,
	)
	if !doc.Undo() {
		t.Fatal("cannot undo expansion to shorter checkpoint")
	}
	assertContentState(t, doc, original, false)
}

func TestSavedContentWithConcurrentEditing(t *testing.T) {
	doc := openContentDocument(t, bytes.Repeat([]byte{
		0x10,
	}, 256<<10))
	edits := make(chan error, 1)
	go func() {
		for i := range 128 {
			if err := doc.Apply(
				doc.State().Revision,
				"concurrent edit",
				[]rom.Change{
					{
						Offset: i,
						Data: []byte{
							byte(i % 2),
						},
					},
				},
			); err != nil {
				edits <- err
				return
			}
		}
		edits <- nil
	}()
	for range 8 {
		if err := doc.Save(); err != nil {
			t.Error(err)
		}
	}
	if err := <-edits; err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(doc.State().Path)
	if err != nil {
		t.Fatal(err)
	}
	current := doc.Snapshot().Data
	assertContentState(t, doc, current, !bytes.Equal(current, saved))
	applyContent(t, doc, "restore actual saved snapshot", 0, saved)
	assertContentState(t, doc, saved, false)
}

func openContentDocument(t *testing.T, data []byte) *rom.Document {
	t.Helper()
	path := filepath.Join(t.TempDir(), "content.gba")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func applyContent(
	t *testing.T,
	doc *rom.Document,
	label string,
	offset int,
	data []byte,
) {
	t.Helper()
	if err := doc.Apply(
		doc.State().Revision,
		label,
		[]rom.Change{
			{
				Offset: offset,
				Data:   data,
			},
		},
	); err != nil {
		t.Fatal(err)
	}
}

func assertContentState(
	t *testing.T,
	doc *rom.Document,
	want []byte,
	dirty bool,
) {
	t.Helper()
	state := doc.State()
	if state.Dirty != dirty || state.Size != len(want) ||
		!bytes.Equal(doc.Snapshot().Data, want) {
		t.Fatalf(
			"content = %x, state = %+v; want %x, dirty = %v",
			doc.Snapshot().Data,
			state,
			want,
			dirty,
		)
	}
}
