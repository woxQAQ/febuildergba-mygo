package patch

import (
	"bytes"
	"encoding/binary"
	"strings"
)

// jumpTarget resolves the referenced payload written earlier in this install or
// an address literal, then applies the legacy target adjustment.
func jumpTarget(
	value string,
	offset int,
	written map[string]int,
) (int, error) {
	if address, ok := written[value]; ok {
		target := address + offset
		if target < 0 {
			return 0, ErrInstall
		}
		return target, nil
	}
	if strings.HasPrefix(value, "0x") {
		address, err := plainAddress(value)
		if err != nil {
			return 0, err
		}
		target := address + offset
		if target < 0 {
			return 0, ErrInstall
		}
		return target, nil
	}
	return 0, ErrInstall
}

func jumpBytes(inject, target int, spec jumpSpec) ([]byte, error) {
	if target < 0 {
		return nil, ErrInstall
	}
	switch spec.mode {
	case jumpRegister:
		return injectJump(inject, target, spec.reg), nil
	case jumpNone:
		return binary.LittleEndian.AppendUint32(nil, pointerWord(target)), nil
	case jumpBranch:
		return branchJump(inject, target)
	case jumpBranchLink:
		return branchLinkJump(inject, target)
	}
	return nil, ErrInstall
}

// injectJump writes the legacy 6-byte hook: ldr rX, [pc]; mov pc, rX; target.
// A two-byte NOP precedes it when the site is not four-byte aligned.
func injectJump(inject, target, reg int) []byte {
	var hook []byte
	if inject%4 != 0 {
		hook = append(hook, 0x00, 0x00)
	}
	ldr := uint16( // #nosec G115 -- reg is masked to three bits.
		0x4800 | (reg&7)<<8,
	)
	mov := uint16( // #nosec G115 -- reg is masked to three bits.
		0x4687 | (reg&7)<<3,
	)
	pointer := pointerWord(target)
	hook = binary.LittleEndian.AppendUint16(hook, ldr)
	hook = binary.LittleEndian.AppendUint16(hook, mov)
	return binary.LittleEndian.AppendUint32(hook, pointer)
}

// branchJump encodes a two-byte Thumb B with a signed 11-bit word offset.
func branchJump(inject, target int) ([]byte, error) {
	delta := target - (inject + 4)
	if delta%2 != 0 {
		return nil, ErrInstall
	}
	offset := delta / 2
	if offset < -1024 || offset > 1023 {
		return nil, ErrInstall
	}
	return binary.LittleEndian.AppendUint16(
		nil,
		uint16( // #nosec G115 -- the offset mask keeps the value in uint16.
			0xE000|(offset&0x7FF),
		),
	), nil
}

// branchLinkJump encodes a four-byte Thumb BL with the standard S/J1/J2 bits.
func branchLinkJump(inject, target int) ([]byte, error) {
	delta := target - (inject + 4)
	if delta%2 != 0 || delta < -(1<<22) || delta >= 1<<22 {
		return nil, ErrInstall
	}
	sign := (delta >> 24) & 1
	imm10 := (delta >> 12) & 0x3FF
	imm11 := (delta >> 1) & 0x7FF
	j1 := ((delta >> 23) & 1) ^ 1 ^ sign
	j2 := ((delta >> 22) & 1) ^ 1 ^ sign
	first := uint16( // #nosec G115 -- the fields fit the instruction word.
		0xF000 | sign<<10 | imm10,
	)
	second := uint16( // #nosec G115 -- the fields fit the instruction word.
		0xD000 | j1<<13 | j2<<11 | imm11,
	)
	var hook []byte
	hook = binary.LittleEndian.AppendUint16(hook, first)
	return binary.LittleEndian.AppendUint16(hook, second), nil
}

// relocateLDR rewrites absolute pointers embedded in Thumb LDR literals that
// point into the payload's assembly range to the actual allocation range,
// mirroring the legacy ChangeAddress pass.
func relocateLDR(payload []byte, allocation, base int) []byte {
	result := bytes.Clone(payload)
	basePointer := int(pointerWord(base))
	allocationPointer := int(pointerWord(allocation))
	for at := 0; at+1 < len(result); {
		instruction := binary.LittleEndian.Uint16(result[at:])
		switch instruction & 0xF800 {
		case 0x4800:
			imm := int(instruction&0xFF) << 2
			literal := (at + 2 + imm + 3) &^ 3
			if literal+4 <= len(result) {
				target := int(binary.LittleEndian.Uint32(result[literal:]))
				if target >= basePointer &&
					target <= basePointer+len(result) {
					value := uint32( // #nosec G115 -- ROM pointers below 32 bits.
						allocationPointer + target - basePointer,
					)
					binary.LittleEndian.PutUint32(result[literal:], value)
				}
			}
			at += 2
		case 0xE800, 0xF000:
			at += 4
		default:
			at += 2
		}
	}
	return result
}

// pointerWord mirrors the legacy offset-to-pointer conversion; values 0 and 1
// stay unchanged.
func pointerWord(offset int) uint32 {
	if offset <= 1 {
		return uint32(offset) // #nosec G115 -- offsets are non-negative.
	}
	if offset < 0x02000000 {
		return uint32(0x08000000 + offset) // #nosec G115 -- ROM offsets.
	}
	return uint32(offset) // #nosec G115 -- ROM offsets stay below 32 MiB.
}
