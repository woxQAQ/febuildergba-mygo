package testutil

// NewSoundListFixture writes the three tables beside the song table at the slots the version
// files declare: two boss music rows and their end mark, two sound room backgrounds and their
// terminator, and a class footstep list with three rows whose row count sits in the switch slot
// the footstep patch writes.
//
// FE6 declares none of the three, so its fixture is a minimal image with only the slots the
// version has, which is what a caller reading them should meet.
func NewSoundListFixture(version string) *FixtureBuilder {
	var f *FixtureBuilder
	var boss, roomCG, footSteps, switch2 int
	switch version {
	case versionFE8U:
		f = NewMinimalFE8U()
		boss, footSteps, switch2 = 0x72908, 0x78DD4, 0x78DC2
	case versionFE8J:
		f = NewMinimalFE8J()
		boss, footSteps, switch2 = 0x74DE4, 0x7B1E8, 0x7B1D6
	case versionFE7U:
		f = NewMinimalFE7U()
		boss, roomCG = 0x68148, 0xAB4C0
	case versionFE7J:
		f = NewMinimalFE7J()
		boss, roomCG = 0x68934, 0xAC3A4
	case versionFE6:
		f = NewMinimalFE6()
	default:
		panic("unsupported sound list fixture")
	}
	const (
		bossRows   = 0x190000
		roomCGRows = 0x191000
		footRows   = 0x192000
		footFirst  = 0x193000
		footSecond = 0x194000
		footCount  = 3
		footBase   = 25
	)
	f.MarkPosition("sound_boss_slot", boss)
	f.MarkPosition("sound_boss_rows", bossRows)
	f.MarkPosition("sound_room_cg_slot", roomCG)
	f.MarkPosition("sound_room_cg_rows", roomCGRows)
	f.MarkPosition("sound_foot_slot", footSteps)
	f.MarkPosition("sound_foot_rows", footRows)
	f.MarkPosition("sound_foot_first", footFirst)
	f.MarkPosition("sound_foot_second", footSecond)
	f.MarkPosition("sound_switch2", switch2)

	if boss != 0 {
		f.WritePointer(boss, bossRows)
		f.WriteU8(bossRows, 1)    // character 1
		f.WriteU32(bossRows+4, 2) // song 2
		f.WriteU8(bossRows+8, 5)  // character 5
		f.WriteU32(bossRows+12, 3)
		// The end mark: the character byte and its neighbor are FF.
		f.WriteU16(bossRows+16, 0xFFFF)
	}
	if roomCG != 0 {
		f.WritePointer(roomCG, roomCGRows)
		f.WriteU32(roomCGRows, 7)
		f.WriteU32(roomCGRows+4, 9)
		f.WriteU32(roomCGRows+8, 0xFFFFFFFF)
	}
	if footSteps != 0 && switch2 != 0 {
		// The patch rewrites the switch statement: `sub r0, #base` then `cmp r0, #count-1`, which
		// is what an image with the patch holds and what an image without it does not.
		f.WriteU8(switch2, footBase)
		f.WriteU8(switch2+1, 0x38)
		f.WriteU8(switch2+2, footCount-1)
		f.WriteU8(switch2+3, 0x28)
		f.WritePointer(footSteps, footRows)
		f.WritePointer(footRows, footFirst)
		f.WritePointer(footRows+4, footSecond)
		// The third row names the first group again, so the list offers fewer groups than rows.
		f.WritePointer(footRows+8, footFirst)
	}
	return f
}
