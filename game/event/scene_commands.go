package event

import (
	"encoding/binary"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
)

const scriptSlot2Help = "script_slot2_help"

const (
	ScriptMoveUnit       ScriptOp = "script_move_unit"
	ScriptMoveUnitSpeed  ScriptOp = "script_move_unit_speed"
	ScriptJoinPlayer     ScriptOp = "script_join_player"
	ScriptJoinNPC        ScriptOp = "script_join_npc"
	ScriptJoinEnemy      ScriptOp = "script_join_enemy"
	ScriptGiveItem       ScriptOp = "script_give_item"
	ScriptGiveActiveItem ScriptOp = "script_give_active_item"
	ScriptGiveItemSlot   ScriptOp = "script_give_item_slot"
	ScriptGiveGoldSlot   ScriptOp = "script_give_gold_slot"
	ScriptMusic          ScriptOp = "script_music"
	ScriptMusicOverride  ScriptOp = "script_music_override"
	ScriptMusicRestore   ScriptOp = "script_music_restore"
	ScriptMusicFadeOut   ScriptOp = "script_music_fade_out"
	ScriptSound          ScriptOp = "script_sound"
	ScriptFadeToBlack    ScriptOp = "script_fade_to_black"
	ScriptFadeFromBlack  ScriptOp = "script_fade_from_black"
	ScriptFadeToWhite    ScriptOp = "script_fade_to_white"
	ScriptFadeFromWhite  ScriptOp = "script_fade_from_white"
	ScriptBackground     ScriptOp = "script_background"
	ScriptHideMap        ScriptOp = "script_hide_map"
	ScriptShowMap        ScriptOp = "script_show_map"
	ScriptEventBitOn     ScriptOp = "script_event_bit_on"
	ScriptEventBitOff    ScriptOp = "script_event_bit_off"
)

const (
	ScriptCharacter    = "script_character"
	ScriptItem         = "script_item"
	ScriptX            = "script_x"
	ScriptY            = "script_y"
	ScriptSpeed        = "script_speed"
	ScriptSong         = "script_song"
	ScriptSoundID      = "script_sound_id"
	ScriptBackgroundID = "script_background_id"
	ScriptEventBit     = "script_event_bit"
)

const scriptWordCoordinateHelp = "script_word_coordinate_help"

func scriptWords(values ...uint32) []byte {
	var result []byte
	for _, value := range values {
		result = binary.LittleEndian.AppendUint32(result, value)
	}
	return result
}

func sceneOperand(
	id string,
	offset, width int,
	minimum, maximum int64,
) ScriptField {
	field := scriptOperand(id, offset, width, maximum)
	field.Min = minimum
	field.Hex = id != ScriptX && id != ScriptY && id != ScriptSpeed &&
		id != ScriptFrames
	switch id {
	case ScriptCharacter:
		field.Reference = records.Units
	case ScriptItem:
		field.Reference = records.Items
	}
	return field
}

// Scene commands contain immediate operands, not resource addresses. Native
// coordinate widths and FE8 unit selectors remain distinct from deployment IDs.
// Encodings follow the fixed legacy catalogs and the native event interpreters.
func fe8SceneDefinitions() []scriptDefinition {
	var result []scriptDefinition
	add := func(op ScriptOp, raw []byte, fields ...ScriptField) {
		result = append(
			result,
			scriptDefinition{
				op:     op,
				raw:    raw,
				fields: fields,
			},
		)
	}
	character := scriptFE8Character
	add(
		ScriptMoveUnit,
		[]byte{
			0x40,
			0x2F,
			0,
			0,
			1,
			0,
			0,
			0,
		},
		sceneOperand(ScriptSpeed, 2, 2, -0x8000, 0x7FFF),
		character(4),
		sceneOperand(
			ScriptX,
			6,
			1,
			-0x80,
			0x7F,
		),
		sceneOperand(ScriptY, 7, 1, -0x80, 0x7F),
	)
	result[len(result)-1].help = "script_fe8_move_help"
	for index, op := range []ScriptOp{
		ScriptJoinPlayer,
		ScriptJoinNPC,
		ScriptJoinEnemy,
	} {
		add(op, []byte{
			0x22 + byte(index),
			0x34,
			1,
			0,
		}, character(2))
	}
	add(ScriptGiveItemSlot, []byte{
		0x20,
		0x37,
		0xFF,
		0xFF,
	}, character(2))
	result[len(result)-1].help = "script_item_slot_help"
	add(ScriptGiveGoldSlot, []byte{
		0x21,
		0x37,
		0xFF,
		0xFF,
	}, character(2))
	result[len(result)-1].help = "script_gold_slot_help"
	for _, entry := range []struct {
		op    ScriptOp
		code  byte
		field string
	}{
		{ScriptMusic, 0x12, ScriptSong},
		{ScriptMusicOverride, 0x14, ScriptSong},
		{ScriptSound, 0x16, ScriptSoundID},
	} {
		field := sceneOperand(entry.field, 2, 2, -0x8000, 0x7FFF)
		field.Help = scriptSlot2Help
		add(entry.op, []byte{
			0x20,
			entry.code,
			0,
			0,
		}, field)
	}
	add(
		ScriptMusicRestore,
		[]byte{
			0x21,
			0x14,
			6,
			0,
		},
		sceneOperand(ScriptSpeed, 2, 2, 0, 0x7FFF),
	)
	for sub, op := range []ScriptOp{
		ScriptFadeFromBlack,
		ScriptFadeToBlack,
		ScriptFadeFromWhite,
		ScriptFadeToWhite,
	} {
		add(
			op,
			[]byte{
				0x20 + byte(sub),
				0x17,
				0x10,
				0,
			},
			sceneOperand(ScriptSpeed, 2, 2, 1, 0x7FFF),
		)
	}
	background := sceneOperand(ScriptBackgroundID, 2, 2, -0x8000, 0x7FFF)
	background.Help = scriptSlot2Help
	add(ScriptBackground, []byte{
		0x40,
		0x21,
		0,
		0,
		0,
		0,
		0,
		0,
	}, background)
	add(ScriptHideMap, []byte{
		0x20,
		0x23,
		0,
		0,
	})
	add(ScriptShowMap, []byte{
		0x20,
		0x24,
		0,
		0,
	})
	add(
		ScriptEventBitOn,
		[]byte{
			0x28,
			2,
			7,
			0,
		},
		sceneOperand(ScriptEventBit, 2, 2, 0, 15),
	)
	result[len(result)-1].help = "script_event_bit_help"
	add(
		ScriptEventBitOff,
		[]byte{
			0x20,
			2,
			9,
			0,
		},
		sceneOperand(ScriptEventBit, 2, 2, 0, 15),
	)
	result[len(result)-1].help = "script_event_bit_help"
	return result
}

type wordSceneCodes struct {
	move            uint32
	moveSpeed       uint32
	faction         uint32
	item            uint32
	activeItem      uint32
	music           uint32
	override        uint32
	fadeMusic       uint32
	sound           uint32
	fade            uint32
	hide            uint32
	show            uint32
	immediateOffset int
	restore         scriptDefinition
	background      scriptDefinition
}

func wordImmediate(code uint32, offset int, value uint16) []byte {
	raw := make([]byte, (offset+2+3)&^3)
	copy(raw, scriptWords(code))
	binary.LittleEndian.PutUint16(raw[offset:], value)
	return raw
}

func fe6SceneDefinitions() []scriptDefinition {
	return wordSceneDefinitions(wordSceneCodes{
		move:            0x0F,
		faction:         0x2B,
		item:            0x27,
		activeItem:      0x26,
		music:           0x36,
		override:        0x37,
		fadeMusic:       0x39,
		sound:           0x3C,
		fade:            0x43,
		hide:            0x47,
		show:            0x48,
		immediateOffset: 4,
		restore: scriptDefinition{
			op:  ScriptMusicRestore,
			raw: scriptWords(0x38),
		},
		background: scriptDefinition{
			op:  ScriptBackground,
			raw: scriptWords(3, 0),
			fields: []ScriptField{
				sceneOperand(ScriptBackgroundID, 4, 2, 0, 0xFFFF),
			},
		},
	})
}

func fe7SceneDefinitions(shift uint32) []scriptDefinition {
	return wordSceneDefinitions(wordSceneCodes{
		move:            0x24 + shift,
		moveSpeed:       0x25 + shift,
		faction:         0x63 + shift,
		item:            0x5A + shift,
		activeItem:      0x59 + shift,
		music:           0x76 + shift,
		override:        0x77 + shift,
		fadeMusic:       0x7A + shift,
		sound:           0x7D + shift,
		fade:            0x8C + shift,
		hide:            0x90 + shift,
		show:            0x91 + shift,
		immediateOffset: 2,
		restore: scriptDefinition{
			op:  ScriptMusicRestore,
			raw: scriptWords((0x78 + shift) | 6<<16),
			fields: []ScriptField{
				sceneOperand(ScriptSpeed, 2, 2, 0, 0xFFFF),
			},
		},
		background: scriptDefinition{
			op:  ScriptBackground,
			raw: scriptWords(5),
			fields: []ScriptField{
				sceneOperand(ScriptBackgroundID, 2, 2, 0, 0xFFFF),
			},
		},
	})
}

func wordSceneDefinitions(codes wordSceneCodes) []scriptDefinition {
	var result []scriptDefinition
	add := func(op ScriptOp, raw []byte, fields ...ScriptField) {
		result = append(
			result,
			scriptDefinition{
				op:     op,
				raw:    raw,
				fields: fields,
			},
		)
	}

	character := sceneOperand(ScriptCharacter, 4, 2, 0, 0xFF)
	x, y := sceneOperand(
		ScriptX,
		8,
		2,
		-0x8000,
		0x7FFF,
	), sceneOperand(
		ScriptY,
		10,
		2,
		-0x8000,
		0x7FFF,
	)
	x.Help, y.Help = scriptWordCoordinateHelp, scriptWordCoordinateHelp
	add(ScriptMoveUnit, scriptWords(codes.move, 1, 0), character, x, y)
	if codes.moveSpeed != 0 {
		add(
			ScriptMoveUnitSpeed,
			scriptWords(codes.moveSpeed, 1, 0, 0),
			character,
			x,
			y,
			sceneOperand(ScriptSpeed, 12, 2, 0, 0xFFFF),
		)
	}
	for index, op := range []ScriptOp{
		ScriptJoinPlayer,
		ScriptJoinNPC,
		ScriptJoinEnemy,
	} {
		add(op, scriptWords(codes.faction, 1, uint32(index)*0x40), character)
	}
	add(
		ScriptGiveItem,
		scriptWords(codes.item, 1, 1),
		character,
		sceneOperand(ScriptItem, 8, 2, 0, 0xFFFF),
	)
	result[len(result)-1].help = "script_item_parameter_help"
	add(
		ScriptGiveActiveItem,
		scriptWords(codes.activeItem, 1),
		sceneOperand(ScriptItem, 4, 2, 0, 0xFFFF),
	)
	result[len(result)-1].help = "script_item_parameter_help"
	for _, entry := range []struct {
		op    ScriptOp
		code  uint32
		field string
	}{
		{ScriptMusic, codes.music, ScriptSong},
		{ScriptMusicOverride, codes.override, ScriptSong},
		{ScriptSound, codes.sound, ScriptSoundID},
		{ScriptMusicFadeOut, codes.fadeMusic, ScriptSpeed},
	} {
		raw, offset := wordImmediate(
			entry.code,
			codes.immediateOffset,
			0,
		), codes.immediateOffset
		add(entry.op, raw, sceneOperand(entry.field, offset, 2, 0, 0xFFFF))
	}
	result = append(result, codes.restore, codes.background)
	for index, op := range []ScriptOp{
		ScriptFadeToBlack,
		ScriptFadeFromBlack,
		ScriptFadeToWhite,
		ScriptFadeFromWhite,
	} {
		raw, offset := wordImmediate(
			codes.fade+uint32(index),
			codes.immediateOffset,
			0x10,
		), codes.immediateOffset
		add(op, raw, sceneOperand(ScriptSpeed, offset, 2, 1, 0x7FFF))
	}
	add(ScriptHideMap, scriptWords(codes.hide))
	add(ScriptShowMap, scriptWords(codes.show))
	return result
}

const (
	ScriptMusicFade             ScriptOp = "script_music_fade"
	ScriptMusicQuieter          ScriptOp = "script_music_quieter"
	ScriptMusicNormalVolume     ScriptOp = "script_music_normal_volume"
	ScriptTextBackgroundMode    ScriptOp = "script_text_background_mode"
	ScriptTextCGMode            ScriptOp = "script_text_cg_mode"
	ScriptTextTutorialMode      ScriptOp = "script_text_tutorial_mode"
	ScriptTextBoxMode           ScriptOp = "script_text_box_mode"
	ScriptTextShortTutorialMode ScriptOp = "script_text_short_tutorial_mode"
	ScriptTextContinue          ScriptOp = "script_text_continue"
	ScriptTextBubbleClear       ScriptOp = "script_text_bubble_clear"
	ScriptRestoreMapScene       ScriptOp = "script_restore_map_scene"
)

func fe8PresentationDefinitions() []scriptDefinition {
	var result []scriptDefinition
	for _, entry := range []struct {
		op   ScriptOp
		code byte
		sub  byte
		help string
	}{
		{ScriptMusicQuieter, 0x15, 0, "script_music_volume_help"},
		{ScriptMusicNormalVolume, 0x15, 1, "script_music_volume_help"},
		{ScriptTextBackgroundMode, 0x1A, 1, "script_text_background_mode_help"},
		{ScriptTextCGMode, 0x1A, 2, "script_text_cg_mode_help"},
		{ScriptTextTutorialMode, 0x1A, 3, "script_text_box_position_help"},
		{ScriptTextBoxMode, 0x1A, 4, "script_text_box_position_help"},
		{ScriptTextShortTutorialMode, 0x1A, 5, "script_text_short_tutorial_help"},
		{ScriptTextContinue, 0x1C, 0, "script_text_continue_help"},
		{ScriptTextBubbleClear, 0x20, 0, "script_text_bubble_clear_help"},
		{ScriptRestoreMapScene, 0x22, 0, "script_restore_map_scene_help"},
	} {
		result = append(
			result,
			scriptDefinition{
				op: entry.op,
				raw: []byte{
					0x20 + entry.sub,
					entry.code,
					0,
					0,
				},
				help: entry.help,
			},
		)
	}
	speed := sceneOperand(ScriptSpeed, 0, 1, 0, 15)
	speed.bits = 4
	song := sceneOperand(ScriptSong, 2, 2, -0x8000, 0x7FFF)
	song.Help = scriptSlot2Help
	return append(result, scriptDefinition{
		op: ScriptMusicFade,
		raw: []byte{
			0x24,
			0x13,
			0xFF,
			0x7F,
		},
		fields: []ScriptField{
			speed,
			song,
		},
		help: "script_music_fade_help",
	})
}

const (
	ScriptCameraPosition       ScriptOp = "script_camera_position"
	ScriptCameraCenterPosition ScriptOp = "script_camera_center_position"
	ScriptCameraUnit           ScriptOp = "script_camera_unit"
	ScriptCameraCenterUnit     ScriptOp = "script_camera_center_unit"
	ScriptCursorPosition       ScriptOp = "script_cursor_position"
	ScriptCursorUnit           ScriptOp = "script_cursor_unit"
	ScriptCursorGlowPosition   ScriptOp = "script_cursor_glow_position"
	ScriptCursorGlowUnit       ScriptOp = "script_cursor_glow_unit"
	ScriptCursorFlashPosition  ScriptOp = "script_cursor_flash_position"
	ScriptCursorFlashUnit      ScriptOp = "script_cursor_flash_unit"
	ScriptCursorClear          ScriptOp = "script_cursor_clear"
)

func scriptFE8Character(offset int) ScriptField {
	field := sceneOperand(ScriptCharacter, offset, 2, -3, 0xFF)
	field.Help = "script_fe8_character_help"
	return field
}

// Camera centering and cursor lifetime are native command semantics. In
// particular, FE8's camera subcode does not select instantaneous movement.
func fe8CameraDefinitions() []scriptDefinition {
	var result []scriptDefinition
	add := func(op ScriptOp, raw []byte, help string, fields ...ScriptField) {
		result = append(
			result,
			scriptDefinition{
				op:     op,
				raw:    raw,
				fields: fields,
				help:   help,
			},
		)
	}
	x := sceneOperand(ScriptX, 2, 1, -0x80, 0x7F)
	y := sceneOperand(ScriptY, 3, 1, -0x80, 0x7F)
	x.Help, y.Help = "script_slot_b_coordinates_help", "script_slot_b_coordinates_help"
	add(
		ScriptCameraPosition,
		[]byte{
			0x20,
			0x26,
			0,
			0,
		},
		"script_camera_visible_help",
		x,
		y,
	)
	add(
		ScriptCameraCenterPosition,
		[]byte{
			0x28,
			0x26,
			0,
			0,
		},
		"script_camera_center_help",
		x,
		y,
	)
	add(
		ScriptCameraUnit,
		[]byte{
			0x21,
			0x26,
			1,
			0,
		},
		"script_camera_visible_help",
		scriptFE8Character(2),
	)
	add(
		ScriptCameraCenterUnit,
		[]byte{
			0x29,
			0x26,
			1,
			0,
		},
		"script_camera_center_help",
		scriptFE8Character(2),
	)
	add(
		ScriptCursorPosition,
		[]byte{
			0x20,
			0x3B,
			0,
			0,
		},
		"script_cursor_persistent_help",
		x,
		y,
	)
	add(
		ScriptCursorUnit,
		[]byte{
			0x21,
			0x3B,
			1,
			0,
		},
		"script_cursor_persistent_help",
		scriptFE8Character(2),
	)
	add(
		ScriptCursorGlowPosition,
		[]byte{
			0x24,
			0x3B,
			0,
			0,
		},
		"script_cursor_persistent_help",
		x,
		y,
	)
	add(
		ScriptCursorGlowUnit,
		[]byte{
			0x25,
			0x3B,
			1,
			0,
		},
		"script_cursor_persistent_help",
		scriptFE8Character(2),
	)
	add(ScriptCursorClear, []byte{
		0x22,
		0x3B,
		0,
		0,
	}, "")
	return result
}

func fe6CameraDefinitions() []scriptDefinition {
	var result []scriptDefinition
	add := func(op ScriptOp, raw []byte, help string, fields ...ScriptField) {
		result = append(
			result,
			scriptDefinition{
				op:     op,
				raw:    raw,
				fields: fields,
				help:   help,
			},
		)
	}

	x := sceneOperand(ScriptX, 4, 2, -0x8000, 0x7FFF)
	y := sceneOperand(ScriptY, 6, 2, -0x8000, 0x7FFF)
	x.Help, y.Help = scriptWordCoordinateHelp, scriptWordCoordinateHelp
	character := sceneOperand(ScriptCharacter, 4, 2, 0, 0xFF)
	add(
		ScriptCameraPosition,
		scriptWords(0x0B, 0),
		"script_camera_visible_help",
		x,
		y,
	)
	add(
		ScriptCameraUnit,
		scriptWords(0x0C, 1),
		"script_camera_visible_help",
		character,
	)
	return append(result, wordCursorDefinitions(0x2C)...)
}

func fe7CameraDefinitions(camera, flash uint32) []scriptDefinition {
	var result []scriptDefinition
	add := func(op ScriptOp, raw []byte, help string, fields ...ScriptField) {
		result = append(
			result,
			scriptDefinition{
				op:     op,
				raw:    raw,
				fields: fields,
				help:   help,
			},
		)
	}
	cameraX := sceneOperand(ScriptX, 2, 1, 0, 0xFF)
	cameraY := sceneOperand(ScriptY, 3, 1, 0, 0xFF)
	add(
		ScriptCameraPosition,
		scriptWords(camera),
		"script_camera_visible_help",
		cameraX,
		cameraY,
	)
	add(
		ScriptCameraCenterPosition,
		scriptWords(camera+3),
		"script_camera_center_help",
		cameraX,
		cameraY,
	)
	add(
		ScriptCameraUnit,
		scriptWords(camera+1|1<<16),
		"script_camera_visible_help",
		sceneOperand(ScriptCharacter, 2, 2, 0, 0xFF),
	)
	return append(result, wordCursorDefinitions(flash)...)
}

func wordCursorDefinitions(flash uint32) []scriptDefinition {
	var result []scriptDefinition
	add := func(op ScriptOp, raw []byte, help string, fields ...ScriptField) {
		result = append(
			result,
			scriptDefinition{
				op:     op,
				raw:    raw,
				fields: fields,
				help:   help,
			},
		)
	}

	x := sceneOperand(ScriptX, 4, 2, -0x8000, 0x7FFF)
	y := sceneOperand(ScriptY, 6, 2, -0x8000, 0x7FFF)
	x.Help, y.Help = scriptWordCoordinateHelp, scriptWordCoordinateHelp
	character := sceneOperand(ScriptCharacter, 4, 2, 0, 0xFF)

	add(
		ScriptCursorFlashPosition,
		scriptWords(flash, 0),
		"script_cursor_flash_help",
		x,
		y,
	)
	add(
		ScriptCursorFlashUnit,
		scriptWords(flash+1, 1),
		"script_cursor_flash_help",
		character,
	)
	add(
		ScriptCursorPosition,
		scriptWords(flash+2, 0),
		"script_cursor_persistent_help",
		x,
		y,
	)
	add(ScriptCursorClear, scriptWords(flash+3), "")
	return result
}
