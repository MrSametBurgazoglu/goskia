// Command fetch-libskia downloads the pinned rust-skia prebuilt libskia.a for
// the current platform into deps/<GOOS>_<GOARCH>/, checksum-verified against a
// pinned SHA-256. libskia.a is gitignored (a ~15 MB binary); this script is the
// only way a fresh clone obtains it — the same model v8go uses for libv8.a.
//
// We deliberately DROP libskia-bindings.a and bindings.rs from the archive:
// those are Rust-specific (rust-skia's own C trampolines + bindgen output).
// goskia writes its own extern "C" trampolines over raw Skia C++, so only the
// standalone libskia.a (+ the Skia license for attribution) is needed.
//
// Usage:
//
//	go run scripts/fetch-libskia.go
//
// Currently linux/amd64 only (the rust-skia target x86_64-unknown-linux-gnu).
// Other platforms: pick the matching archive key from
// https://github.com/rust-skia/skia-binaries/releases and add a case below.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Pinned versions. Bump these together when upgrading Skia; record the new
// archive's sha256 (sha256sum of the downloaded .tar.gz) and the matching
// rust-skia release tag + asset key.
const (
	rustSkiaVersion = "0.99.0" // rust-skia/skia-binaries release tag
	skiaMilestone   = "m150"   // Skia milestone the .a was built against
	skiaCommit      = "90af6f5c5a3ed8788b805fe6ca3fcdf28c2c2bc9"
	// The GL-enabled build of the *same* Skia commit. The archive that was
	// pinned here before (`…-jpegd-jpege-pdf`) is the same library without a
	// GPU backend: `nm -C` finds zero GrGLInterface, skgpu::ganesh or
	// GrGLAssemble symbols in it, so it could not serve GPU work at all. This
	// one has 1479 of them, GrDirectContexts::MakeGL among them.
	//
	// It costs 20 MB against 15 and links against libEGL, libGL and libX11,
	// which every build of this package now needs.
	archiveKey    = "a25a0fdb7d90429aa2d1-x86_64-unknown-linux-gnu-egl-gl-jpegd-jpege-pdf-svg-textlayout-wayland-x11"
	archiveSHA256 = "8bbae5ae75610f126bca4433c17de480856163ea6baba84cab120e697d6f8a93"
	outDir        = "deps/linux_amd64"
)

// wanted lists the archive members we keep. The archive root is
// "skia-binaries/"; we strip that prefix when writing into outDir.
var wanted = map[string]bool{
	"skia-binaries/libskia.a":    true,
	"skia-binaries/LICENSE_SKIA": true,
}

func die(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "fetch-libskia: "+format+"\n", args...)
	os.Exit(1)
}

func main() {
	url := fmt.Sprintf(
		"https://github.com/rust-skia/skia-binaries/releases/download/%s/skia-binaries-%s.tar.gz",
		rustSkiaVersion, archiveKey)
	fmt.Printf("fetching rust-skia %s (Skia %s %s)\n  %s\n", rustSkiaVersion, skiaMilestone, skiaCommit[:8], url)

	resp, err := http.Get(url)
	if err != nil {
		die("download: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		die("download: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		die("read body: %v", err)
	}

	got := sha256.Sum256(data)
	if hex.EncodeToString(got[:]) != archiveSHA256 {
		die("sha256 mismatch:\n  got  %x\n  want %s", got, archiveSHA256)
	}
	fmt.Println("sha256 verified")

	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		die("gunzip: %v", err)
	}
	defer gr.Close()
	tr := tar.NewReader(gr)

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		die("mkdir %s: %v", outDir, err)
	}
	written := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			die("tar read: %v", err)
		}
		if !wanted[hdr.Name] {
			continue
		}
		// Strip the "skia-binaries/" prefix.
		rel := filepath.Base(hdr.Name)
		dst := filepath.Join(outDir, rel)
		content, err := io.ReadAll(tr)
		if err != nil {
			die("read %s: %v", hdr.Name, err)
		}
		if rel == "libskia.a" {
			n, err := dropEmptyLinkerOptions(content)
			if err != nil {
				die("%s: %v", hdr.Name, err)
			}
			fmt.Printf("  retyped %d empty linker-option sections\n", n)
		}
		// Written beside the target and renamed over it: other checkouts link
		// this file through symlinks and must never see half of it. The name
		// must not look like a library, or cmd/go would inspect a leftover.
		tmp := dst + ".partial"
		if err := os.WriteFile(tmp, content, os.FileMode(hdr.Mode)); err != nil {
			die("write %s: %v", tmp, err)
		}
		if err := os.Rename(tmp, dst); err != nil {
			die("rename %s: %v", tmp, err)
		}
		fmt.Printf("  extracted %s -> %s\n", hdr.Name, dst)
		written++
	}
	if written != len(wanted) {
		die("expected %d files, got %d (archive layout changed?)", len(wanted), written)
	}
	fmt.Printf("done: %d files in %s\n", written, outDir)
}

// Section types through which an ELF object can hand flags to the linker.
const (
	shtLLVMLinkerOptions      = 0x6fff4c01
	shtLLVMDependentLibraries = 0x6fff4c04
)

// dropEmptyLinkerOptions rewrites, in place, the type of every empty
// linker-option section in the archive ar to plain PROGBITS, and returns how
// many it changed.
//
// Clang writes an empty .linker-options section into nearly every object of the
// prebuilt. Newer Go toolchains (seen with 1.27.4) refuse to link a library
// from a local -L directory when it has a section of that type, whatever its
// size, so the archive as published does not build. An empty section carries no
// option, so nothing is lost; one with content is an error here, because
// hiding it would defeat the check it trips.
func dropEmptyLinkerOptions(ar []byte) (int, error) {
	const magic, hdrLen = "!<arch>\n", 60
	if !bytes.HasPrefix(ar, []byte(magic)) {
		return 0, fmt.Errorf("not an ar archive")
	}
	changed := 0
	for off := len(magic); off < len(ar); {
		if off+hdrLen > len(ar) {
			return changed, fmt.Errorf("truncated member header at %d", off)
		}
		name := strings.TrimSpace(string(ar[off : off+16]))
		size, err := strconv.Atoi(strings.TrimSpace(string(ar[off+48 : off+58])))
		off += hdrLen
		if err != nil || size < 0 || size > len(ar)-off {
			return changed, fmt.Errorf("bad size for member %q", name)
		}
		obj := ar[off : off+size]
		off += size + size&1
		if !bytes.HasPrefix(obj, []byte(elf.ELFMAG)) {
			continue // symbol index or long-name table
		}
		f, err := elf.NewFile(bytes.NewReader(obj))
		if err != nil {
			return changed, fmt.Errorf("member %q: %v", name, err)
		}
		if f.Class != elf.ELFCLASS64 || f.ByteOrder != binary.LittleEndian {
			return changed, fmt.Errorf("member %q: not a 64-bit little-endian object", name)
		}
		// Elf64_Ehdr: e_shoff at 0x28, e_shentsize at 0x3a. Elf64_Shdr: sh_type at 4.
		shoff := binary.LittleEndian.Uint64(obj[0x28:])
		shentsize := uint64(binary.LittleEndian.Uint16(obj[0x3a:]))
		for i, sec := range f.Sections {
			if sec.Type != shtLLVMLinkerOptions && sec.Type != shtLLVMDependentLibraries {
				continue
			}
			if sec.FileSize != 0 {
				return changed, fmt.Errorf("member %q: section %s holds %d bytes of linker options", name, sec.Name, sec.FileSize)
			}
			binary.LittleEndian.PutUint32(obj[shoff+uint64(i)*shentsize+4:], uint32(elf.SHT_PROGBITS))
			changed++
		}
	}
	return changed, nil
}
