package main

import (
	"testing"
	"testing/fstest"
)

func TestConvertDefinition(t *testing.T) {
	legacy := `# comment
// comment
NAME=原型 // trailing
NAME.en=english name
NAME.zh=中文名称
TYPE=EA
AUTHOR=alice
TAG=#ENGINE
INFO=详情 // {U} clipped
INFO.zh=中文说明
IF:0x200=0x01 0x02
PATCHED_IF:$FGREP4 code.dmp=0xDE 0xAD
CONFLICT_IF:0x208=0x00
`
	def, err := convert(nil, "FE8U/dir", "FE8U/dir/PATCH_x.txt", []byte(legacy))
	if err != nil {
		t.Fatal(err)
	}
	if def.Type != "EA" || def.Author != "alice" || def.Tags != "#ENGINE" {
		t.Fatal("plain fields lost", def)
	}
	if def.Name["ja"] != "原型" || def.Name["en"] != "english name" ||
		def.Name["zh"] != "中文名称" {
		t.Fatal("name languages lost", def.Name)
	}
	if def.Info["ja"] != "详情" || def.Info["zh"] != "中文说明" {
		t.Fatal("info clip or language lost", def.Info)
	}
	if len(def.Conditions) != 3 {
		t.Fatal("conditions lost", def.Conditions)
	}
	if def.Conditions[0].Kind != "if" ||
		def.Conditions[1].Kind != "installedIf" ||
		def.Conditions[2].Kind != "conflictIf" {
		t.Fatal("condition kinds changed", def.Conditions)
	}
	if def.Conditions[1].Address != "$FGREP4 code.dmp" ||
		def.Conditions[1].Bytes != "0xDE 0xAD" {
		t.Fatal("condition content changed", def.Conditions[1])
	}
}

func TestConvertRequiresType(t *testing.T) {
	if _, err := convert(
		nil,
		"FE8U",
		"FE8U/PATCH_x.txt",
		[]byte("NAME=x\n"),
	); err == nil {
		t.Fatal("typeless definition converted")
	}
}

func TestSanitizeFGrep(t *testing.T) {
	got := sanitizeFGrep("$FGREP4 In Sorrow's/code.dmp", nil)
	if got != "$FGREP4 In Sorrows/code.dmp" {
		t.Fatal(got)
	}
	if got := sanitizeFGrep(
		"$GREP4 0x01 0x02",
		nil,
	); got != "$GREP4 0x01 0x02" {
		t.Fatal(got)
	}
	if got := sanitizeFGrep("0x400", nil); got != "0x400" {
		t.Fatal(got)
	}
}

// TestConvertSpellsReferencesLikeTheTree rewrites payload and FGREP references to
// the names the tree stores. The pinned references and file names disagree in
// case, which the legacy loader tolerated on case-insensitive filesystems.
func TestConvertSpellsReferencesLikeTheTree(t *testing.T) {
	tree := fstest.MapFS{
		"FE8J/skill/0x0EA8.txt":    &fstest.MapFile{Data: []byte("text")},
		"FE8J/skill/asm/Hook.BIN":  &fstest.MapFile{Data: []byte{1}},
		"FE8J/Shared/payload.bin":  &fstest.MapFile{Data: []byte{2}},
		"FE8U/other/elsewhere.bin": &fstest.MapFile{Data: []byte{3}},
	}
	legacy := `TYPE=BIN
PATCHED_IF:$FGREP4 ASM/hook.bin=0x01
TEXT:0x0EA8=0x0ea8.TXT
BIN:0x100=../Shared/PAYLOAD.BIN
BIN:0x104=../../FE8U/other/elsewhere.bin
BIN:0x108=0x200
`
	def, err := convert(
		newTreeNames(tree),
		"FE8J/skill",
		"FE8J/skill/PATCH_x.txt",
		[]byte(legacy),
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := def.Conditions[0].Address; got != "$FGREP4 asm/Hook.BIN" {
		t.Fatalf("FGREP reference: %s", got)
	}
	want := []string{"0x0EA8.txt", "../Shared/payload.bin"}
	for i, expected := range want {
		if got := def.Install.Operations[i].Value; got != expected {
			t.Fatalf("payload %d: %s", i, got)
		}
	}
	// A reference the tree cannot resolve keeps its spelling, and an address
	// literal is never treated as a file.
	if got := def.Install.Operations[2].Value; got != "../../FE8U/other/elsewhere.bin" {
		t.Fatalf("cross-version payload: %s", got)
	}
	if got := def.Install.Operations[3].Value; got != "0x200" {
		t.Fatalf("address literal: %s", got)
	}
}
