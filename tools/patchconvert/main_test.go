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
		"FE8J/skill/0x0EA8.txt": &fstest.MapFile{
			Data: []byte("text"),
		},
		"FE8J/skill/asm/Hook.BIN": &fstest.MapFile{
			Data: []byte{
				1,
			},
		},
		"FE8J/Shared/payload.bin": &fstest.MapFile{
			Data: []byte{
				2,
			},
		},
		"FE8U/other/elsewhere.bin": &fstest.MapFile{
			Data: []byte{
				3,
			},
		},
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
	want := []string{
		"0x0EA8.txt",
		"../Shared/payload.bin",
	}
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

// TestConvertSwitchDefinition keeps the presets a SWITCH definition chooses
// between: the label columns, the decided address and the fixed writes.
func TestConvertSwitchDefinition(t *testing.T) {
	legacy := `NAME=スキル必的
TYPE=SWITCH
COMBO=Default|OFF|Fix 2倍|FIX
COMBO.en=Default|OFF|Fix 2x|FIX
COMBO.zh=默认|OFF|修正 2x|FIX
DETERMINATION_ADDRESS=0x02b1b6
OFF:0x02b1b6=0x00 0x0C
FIX:0x0802b1b6=0xC0 0x0B
FIX:0x0802b1b8=0x00 0x01
`
	def, err := convert(nil, "FE8J/dir", "FE8J/dir/PATCH_x.txt", []byte(legacy))
	if err != nil {
		t.Fatal(err)
	}
	install := def.Install
	if install == nil || install.Determination != "0x02b1b6" {
		t.Fatalf("install: %+v", install)
	}
	if len(install.Options) != 2 {
		t.Fatalf("options: %+v", install.Options)
	}
	off, fix := install.Options[0], install.Options[1]
	if off.Keyword != "OFF" || len(off.Writes) != 1 ||
		off.Writes[0].Address != "0x02b1b6" ||
		off.Writes[0].Bytes != "0x00 0x0C" {
		t.Fatalf("first preset: %+v", off)
	}
	if off.Labels["ja"] != "Default" || off.Labels["en"] != "Default" ||
		off.Labels["zh"] != "默认" {
		t.Fatalf("labels: %+v", off.Labels)
	}
	if fix.Keyword != "FIX" || fix.Labels["zh"] != "修正 2x" ||
		len(fix.Writes) != 2 ||
		fix.Writes[1].Address != "0x0802b1b8" {
		t.Fatalf("second preset: %+v", fix)
	}
}

// TestConvertSwitchKeepsBaseLabels covers localisations whose keyword column
// cannot be mapped onto the presets: the base labels stand in unchanged.
func TestConvertSwitchKeepsBaseLabels(t *testing.T) {
	legacy := `NAME=x
TYPE=SWITCH
COMBO=Default|OFF|Fix|FIX
COMBO.zh=默认|OFF
OFF:0x100=0x00
FIX:0x100=0x01
`
	def, err := convert(nil, "FE8U/dir", "FE8U/dir/PATCH_x.txt", []byte(legacy))
	if err != nil {
		t.Fatal(err)
	}
	if option := def.Install.Options[1]; option.Labels["ja"] != "Fix" ||
		option.Labels["zh"] != "" {
		t.Fatalf("labels: %+v", option.Labels)
	}
}

// TestConvertKeepsLastRepeatedValue mirrors the pinned reader's Dictionary:
// a repeated key keeps its first position and takes the last value.
func TestConvertKeepsLastRepeatedValue(t *testing.T) {
	legacy := `NAME=first
TYPE=SWITCH
INFO=first info
COMBO=Default|OFF|Fix|FIX
INFO=second info
OFF:0x100=0x00
FIX:0x100=0x01
FIX:0x100=0x02
FIX:0x102=0x03
`
	def, err := convert(nil, "FE8U/dir", "FE8U/dir/PATCH_x.txt", []byte(legacy))
	if err != nil {
		t.Fatal(err)
	}
	if def.Info["ja"] != "second info" {
		t.Fatalf("repeated key: %+v", def.Info)
	}
	writes := def.Install.Options[1].Writes
	if len(writes) != 2 || writes[0].Bytes != "0x02" ||
		writes[1].Address != "0x102" {
		t.Fatalf("repeated preset: %+v", writes)
	}
}

// TestConvertImageDefinition keeps the picture slot an IMAGE definition edits:
// the tile-aligned geometry, the compressed pointer form, the palette address
// alternative and the parts the definition leaves alone.
func TestConvertImageDefinition(t *testing.T) {
	legacy := `NAME=背景
TYPE=IMAGE
WIDTH=242
HEIGHT=161
PALETTE=16
ZIMAGE_POINTER=$GREP4END 0x8C 0x30
PALETTE_ADDRESS=0x36E2C
KEEPPALETTE=1
ZTSA_POINTER=0x0CB000
`
	def, err := convert(nil, "FE8J/dir", "FE8J/dir/PATCH_x.txt", []byte(legacy))
	if err != nil {
		t.Fatal(err)
	}
	spec := def.Install.Image
	if spec == nil {
		t.Fatal("no picture slot")
	}
	if spec.Width != 240 || spec.Height != 160 || spec.Palettes != 16 {
		t.Fatalf("geometry: %+v", spec)
	}
	if spec.Image.Pointer != "$GREP4END 0x8C 0x30" || !spec.Image.Compressed {
		t.Fatalf("picture slot: %+v", spec.Image)
	}
	if spec.Palette.Address != "0x36E2C" || spec.Palette.Pointer != "" {
		t.Fatalf("palette: %+v", spec.Palette)
	}
	if !spec.KeepPalette || spec.KeepImage || spec.KeepTSA {
		t.Fatalf("keeps: %+v", spec)
	}
	if spec.TSA.Pointer != "0x0CB000" || !spec.TSA.Compressed {
		t.Fatalf("tsa: %+v", spec.TSA)
	}
	// A definition without a geometry cannot be edited as a picture.
	plain := []byte(
		"NAME=x\nTYPE=IMAGE\nZIMAGE_POINTER=0x100\nPALETTE_POINTER=0x104\n",
	)
	if other, err := convert(
		nil,
		"FE8U/dir",
		"FE8U/dir/PATCH_y.txt",
		plain,
	); err != nil ||
		other.Install != nil {
		t.Fatalf("geometry-less definition: %+v %v", other, err)
	}
}
