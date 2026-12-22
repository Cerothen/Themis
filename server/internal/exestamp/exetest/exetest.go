// Package exetest makes tiny Windows programs for tests.
package exetest

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
)

// Program is a valid 64-bit program that does nothing, with an agent's version in it.
func Program(version string) []byte {
	var b bytes.Buffer
	dos := make([]byte, 64)
	copy(dos, "MZ")
	binary.LittleEndian.PutUint32(dos[0x3c:], 64)
	b.Write(dos)
	b.WriteString("PE\x00\x00")
	put := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	put(pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, NumberOfSections: 1, SizeOfOptionalHeader: 240, Characteristics: 0x22})
	put(pe.OptionalHeader64{Magic: 0x20b, SizeOfCode: 512, AddressOfEntryPoint: 0x1000, BaseOfCode: 0x1000, ImageBase: 0x140000000, SectionAlignment: 0x1000, FileAlignment: 512,
		MajorOperatingSystemVersion: 10, MajorSubsystemVersion: 10, SizeOfImage: 0x2000, SizeOfHeaders: 512, Subsystem: 2, NumberOfRvaAndSizes: 16})
	put(pe.SectionHeader32{Name: [8]uint8{'.', 't', 'e', 'x', 't'}, VirtualSize: 512, VirtualAddress: 0x1000, SizeOfRawData: 512, PointerToRawData: 512, Characteristics: 0x60000020})
	b.Write(make([]byte, 512-b.Len()))
	code := make([]byte, 512)
	code[0] = 0xc3 // return
	copy(code[16:], "themis-agent-version:"+version+"\x00")
	b.Write(code)
	return b.Bytes()
}
