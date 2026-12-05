"""Executable header, Windows PE import, and package archive validators for releases."""

import io
import plistlib
import re
import struct
import tarfile
import zipfile

from lib.release_constants import (
    ARCHES,
    ASSETS,
    R_SDK_ASSET,
    R_SDK_GROUP,
    RPM_HEADER_MAGIC,
    VPRO64_BRIDGE_ASSET,
    VPRO64_BRIDGE_ENTRIES,
    VPRO64_BRIDGE_GROUP,
    WINDOWS_SYSTEM_DLLS,
    require,
    version,
)


def is_windows_system_dll(name):
    lower = name.lower()
    if lower in WINDOWS_SYSTEM_DLLS:
        return True
    return lower.startswith(("api-ms-win-", "ext-ms-win-")) and lower.endswith(".dll")


def pe_imports(data, offset=None):
    if offset is None:
        require(data[:2] == b"MZ" and len(data) >= 64, "Invalid PE executable")
        offset = struct.unpack_from("<I", data, 60)[0]
    require(offset + 26 <= len(data) and data[offset:offset + 4] == b"PE\0\0",
            "Missing PE header")
    require(struct.unpack_from("<H", data, offset + 24)[0] == 0x20B,
            "Expected PE32+ application")
    num_sections, = struct.unpack_from("<H", data, offset + 6)
    opt_size, = struct.unpack_from("<H", data, offset + 20)
    opt_offset = offset + 24
    sec_offset = opt_offset + opt_size
    require(sec_offset + num_sections * 40 <= len(data), "Truncated PE section table")
    if opt_size == 0 and num_sections == 0:
        return []
    require(opt_size >= 112, "Truncated PE32+ optional header")
    num_rva_and_sizes, = struct.unpack_from("<I", data, opt_offset + 108)
    require(num_rva_and_sizes <= (opt_size - 112) // 8,
            "Truncated PE32+ data directories")
    sections = []
    for index in range(num_sections):
        vsize, vrva, rsize, roff = struct.unpack_from("<IIII", data, sec_offset + index * 40 + 8)
        require(rsize == 0 or roff + rsize <= len(data), "Truncated PE section data")
        sections.append((vsize, vrva, rsize, roff))

    def rva_to_offset(rva):
        for vsize, vrva, rsize, roff in sections:
            span = max(vsize, rsize)
            if vrva <= rva < vrva + span:
                delta = rva - vrva
                require(delta < rsize, f"PE RVA {rva:#x} points outside raw section data")
                return roff + delta
        raise ValueError(f"Unmapped PE RVA: {rva:#x}")

    def read_dll_name(rva):
        pos = rva_to_offset(rva)
        end = data.find(b"\x00", pos)
        require(end != -1 and 0 < end - pos <= 256, "Malformed PE import DLL name")
        try:
            name = data[pos:end].decode("ascii")
        except UnicodeDecodeError as exc:
            raise ValueError("Non-ASCII PE import DLL name") from exc
        require(all(32 < ord(ch) < 127 for ch in name),
                "Control or whitespace character in PE import DLL name")
        return name

    dlls = []
    if num_rva_and_sizes > 1:
        imp_rva, imp_size = struct.unpack_from("<II", data, opt_offset + 112 + 8)
        if imp_rva != 0 or imp_size != 0:
            require(imp_rva != 0 and imp_size >= 20, "Malformed PE import directory")
            pos = rva_to_offset(imp_rva)
            while True:
                require(pos + 20 <= len(data), "Truncated PE import descriptor table")
                descriptor = struct.unpack_from("<IIIII", data, pos)
                if descriptor == (0, 0, 0, 0, 0):
                    break
                name_rva = descriptor[3]
                require(name_rva != 0, "PE import descriptor missing DLL name RVA")
                dlls.append(read_dll_name(name_rva))
                pos += 20
    if num_rva_and_sizes > 13:
        delay_rva, delay_size = struct.unpack_from("<II", data, opt_offset + 112 + 13 * 8)
        if delay_rva != 0 or delay_size != 0:
            require(delay_rva != 0 and delay_size >= 32, "Malformed PE delay-import directory")
            pos = rva_to_offset(delay_rva)
            while True:
                require(pos + 32 <= len(data), "Truncated PE delay-import descriptor table")
                fields = struct.unpack_from("<IIIIIIII", data, pos)
                if fields == (0,) * 8:
                    break
                attrs, name_rva = fields[0], fields[1]
                require((attrs & 1) != 0 and name_rva != 0,
                        "Invalid PE delay-import descriptor")
                dlls.append(read_dll_name(name_rva))
                pos += 32
    return dlls


def validate_pe_imports(data, offset=None):
    dlls = pe_imports(data, offset)
    non_system = sorted({name for name in dlls if not is_windows_system_dll(name)},
                        key=str.lower)
    require(not non_system,
            f"Non-system Windows DLL dependency in PE imports: {', '.join(non_system)}")


def cpu(data, kind, arch):
    require(arch in (*ARCHES, "universal"), f"Unsupported CPU: {arch}")
    if kind == "pe":
        require(arch in ARCHES and data[:2] == b"MZ" and len(data) >= 64,
                "Invalid PE executable")
        offset = struct.unpack_from("<I", data, 60)[0]
        require(offset + 26 <= len(data) and data[offset:offset + 4] == b"PE\0\0",
                "Missing PE header")
        machine, = struct.unpack_from("<H", data, offset + 4)
        require(machine == {"amd64": 0x8664, "arm64": 0xAA64}[arch],
                f"PE CPU mismatch: {machine:#x}, expected {arch}")
        require(struct.unpack_from("<H", data, offset + 24)[0] == 0x20B,
                "Expected PE32+ application")
        validate_pe_imports(data, offset)
    elif kind == "elf":
        require(arch in ARCHES and len(data) >= 64 and
                data[:6] == b"\x7fELF\x02\x01", "Expected little-endian ELF64")
        require(struct.unpack_from("<H", data, 18)[0] ==
                {"amd64": 62, "arm64": 183}[arch], f"ELF CPU mismatch: expected {arch}")
    elif kind == "macho":
        require(arch == "universal" and len(data) >= 8, "Expected universal Mach-O")
        formats = {b"\xca\xfe\xba\xbe": (">", False),
                   b"\xca\xfe\xba\xbf": (">", True),
                   b"\xbe\xba\xfe\xca": ("<", False),
                   b"\xbf\xba\xfe\xca": ("<", True)}
        require(data[:4] in formats, "Expected fat Mach-O, not a host-only app")
        endian, wide = formats[data[:4]]
        count, = struct.unpack_from(endian + "I", data, 4)
        require(count == 2, "Universal app must have exactly two CPU slices")
        stride = 32 if wide else 20
        require(len(data) >= 8 + count * stride, "Truncated fat Mach-O table")
        found, ranges = set(), []
        for index in range(count):
            entry = 8 + index * stride
            machine, = struct.unpack_from(endian + "I", data, entry)
            offset, size = struct.unpack_from(endian + ("QQ" if wide else "II"),
                                              data, entry + 8)
            require(size >= 32 and offset >= 8 + count * stride and
                    offset + size <= len(data), "Invalid Mach-O slice bounds")
            require(data[offset:offset + 4] == b"\xcf\xfa\xed\xfe" and
                    struct.unpack_from("<I", data, offset + 4)[0] == machine,
                    "Fat CPU table does not match its Mach-O slice")
            require(machine not in found, "Duplicate Mach-O CPU slice")
            found.add(machine)
            ranges.append((offset, offset + size))
        require(found == {0x01000007, 0x0100000C}, "Missing x86_64/arm64 universal slices")
        ranges.sort()
        require(ranges[0][1] <= ranges[1][0], "Overlapping Mach-O slices")
    else:
        raise ValueError(f"Unsupported executable format: {kind}")


def check_cpu(path, kind, arch):
    cpu(path.read_bytes(), kind, arch)


def tar_payload(data, name):
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:*") as archive:
        matches = [entry for entry in archive.getmembers()
                   if entry.name.removeprefix("./") == name]
        require(len(matches) == 1 and matches[0].isfile(), f"Missing/duplicate tar file: {name}")
        require(matches[0].size <= 512 * 1024 * 1024, "Tar payload exceeds release limit")
        extracted = archive.extractfile(matches[0])
        require(extracted is not None, f"Unable to extract tar file: {name}")
        with extracted:
            return extracted.read()


def deb_members(data):
    require(data[:8] == b"!<arch>\n", "Invalid deb/ar archive")
    members = {}
    offset = 8
    while offset < len(data):
        header = data[offset:offset + 60]
        require(len(header) == 60 and header[58:] == b"`\n", "Invalid ar member header")
        name = header[:16].decode("ascii").strip().removesuffix("/")
        size = int(header[48:58])
        start = offset + 60
        require(size >= 0 and start + size <= len(data) and name not in members,
                "Invalid/duplicate ar member")
        members[name] = data[start:start + size]
        offset = start + size + size % 2
    require(offset == len(data) and members.get("debian-binary") == b"2.0\n",
            "Invalid deb format version")
    return members


def validate_deb(path, arch, full_version):
    members = deb_members(path.read_bytes())
    control = [name for name in members if name.startswith("control.tar")]
    payload = [name for name in members if name.startswith("data.tar")]
    require(len(control) == len(payload) == 1, "Missing/duplicate deb control or data")
    text = tar_payload(members[control[0]], "control").decode("utf-8")
    # nFPM maps the SemVer prerelease separator to Debian's sorting separator.
    deb_version = full_version.replace("-", "~", 1) if "-" in full_version.split("+")[0] else full_version
    for key, expected in (("Architecture", arch),
                          ("Version", deb_version + "-1"), ("Package", "vpro")):
        values = re.findall(rf"^{key}: (.+)$", text, flags=re.MULTILINE)
        require(values == [expected], f"deb {key} mismatch: {values}, expected {expected}")
    cpu(tar_payload(members[payload[0]], "usr/bin/VPro"), "elf", arch)


def rpm_version(full_version):
    core_and_pre, *meta = full_version.split("+", 1)
    if "-" in core_and_pre:
        core, pre = core_and_pre.split("-", 1)
        pre_norm = pre.replace("-", "_")
        core_and_pre = f"{core}~{pre_norm}"
    return f"{core_and_pre}+{meta[0]}" if meta else core_and_pre


def _rpm_header_strings(data, offset):
    if offset + 16 > len(data) or data[offset:offset + 8] != RPM_HEADER_MAGIC:
        return None, None, None
    nindex, hsize = struct.unpack_from(">II", data, offset + 8)
    require(nindex <= 4096 and hsize <= 16 * 1024 * 1024, "Oversized RPM header")
    store_start = offset + 16 + nindex * 16
    store_end = store_start + hsize
    require(store_end <= len(data), "Truncated RPM header")
    strings = {}
    for index in range(nindex):
        tag, kind, val_offset, _ = struct.unpack_from(">IIII", data, offset + 16 + index * 16)
        if kind == 6:  # RPM_STRING_TYPE
            require(val_offset < hsize, "Out-of-bounds RPM header string")
            end = data.find(b"\x00", store_start + val_offset, store_end)
            require(end != -1, "Unterminated RPM header string")
            strings[tag] = data[store_start + val_offset:end].decode("utf-8", errors="strict")
    next_aligned = store_start + ((hsize + 7) & ~7)
    return strings, next_aligned, store_end


def validate_rpm(path, arch, full_version):
    require(arch in ARCHES, f"Unsupported RPM CPU: {arch}")
    data = path.read_bytes()
    require(len(data) > 96 and data[:4] == b"\xed\xab\xee\xdb",
            f"Expected RPM package: {path}")
    require(b"\x00" in data[10:76],
            f"Unterminated 66-byte RPM lead name: {path}")
    require(b"\x8e\xad\xe8\x01" in data[96:1024],
            f"Missing RPM header magic: {path}")
    lead_name = data[10:76].split(b"\x00", 1)[0].decode("utf-8", errors="replace")
    rpm_arch = "x86_64" if arch == "amd64" else "aarch64"
    rpm_ver = rpm_version(full_version)
    expected_prefix = f"vpro-{rpm_ver}-1"
    lead_prefix = expected_prefix[:65]
    require(lead_name.startswith(lead_prefix),
            f"rpm lead name mismatch: {lead_name!r}, expected prefix {lead_prefix!r}")

    sig_strings, next_aligned, store_end = _rpm_header_strings(data, 96)
    meta_strings = None
    for candidate in (next_aligned, store_end):
        if candidate is not None:
            meta_strings, _, _ = _rpm_header_strings(data, candidate)
            if meta_strings is not None:
                break
    header_tags = meta_strings or sig_strings or {}

    if 1000 in header_tags:
        require(header_tags[1000] == "vpro",
                f"rpm header Package mismatch: {header_tags[1000]!r}, expected 'vpro'")
    if 1001 in header_tags:
        require(header_tags[1001] == rpm_ver,
                f"rpm header Version mismatch: {header_tags[1001]!r}, expected {rpm_ver!r}")
    if 1002 in header_tags:
        require(header_tags[1002] == "1",
                f"rpm header Release mismatch: {header_tags[1002]!r}, expected '1'")
    if 1014 in header_tags:
        require(header_tags[1014] == "Apache-2.0",
                f"rpm header License mismatch: {header_tags[1014]!r}, expected 'Apache-2.0'")
    if 1022 in header_tags:
        require(header_tags[1022] == rpm_arch,
                f"rpm header arch mismatch: {header_tags[1022]!r}, expected {rpm_arch!r}")

    # nFPM/rpmpack writes 'vpro-<ver>-1' without '.<arch>' in the 66-byte C char name[66]
    # lead (storing arch in RPMTAG_ARCH=1022), whereas rpmbuild appends '.<arch>' up to
    # the 65-char NUL-terminated lead limit.
    if lead_name == lead_prefix and 1022 in header_tags:
        return
    if len(expected_prefix) + 1 + len(rpm_arch) <= 65:
        require(lead_name == f"{expected_prefix}.{rpm_arch}",
                f"rpm lead arch mismatch: {lead_name!r}, expected .{rpm_arch}")
    else:
        expected_truncated = f"{expected_prefix}.{rpm_arch}"[:65]
        require(lead_name == expected_truncated,
                f"rpm lead arch mismatch: {lead_name!r}, expected {expected_truncated!r}")


def check_bundle(bundle, numeric):
    check_cpu(bundle / "Contents/MacOS/VPro", "macho", "universal")
    info = plistlib.loads((bundle / "Contents/Info.plist").read_bytes())
    require(info["CFBundleVersion"] == info["CFBundleShortVersionString"] == numeric,
            "macOS bundle version mismatch")


def validate_r_sdk(path, full):
    _, numeric = version(full)
    require(path.is_file() and not path.is_symlink() and path.stat().st_size > 0,
            f"Missing or empty R SDK tarball: {path}")
    with tarfile.open(path, "r:gz") as archive:
        members = {m.name: m for m in archive.getmembers()}
        require("vpro/DESCRIPTION" in members and members["vpro/DESCRIPTION"].isfile(),
                "R SDK tarball is missing vpro/DESCRIPTION")
        extracted = archive.extractfile(members["vpro/DESCRIPTION"])
        require(extracted is not None, "Unable to read vpro/DESCRIPTION from R SDK tarball")
        with extracted:
            desc = extracted.read().decode("utf-8")
    require(re.search(r"^Package:\s*vpro\s*$", desc, re.MULTILINE) is not None,
            "R SDK tarball DESCRIPTION has unexpected Package name")
    require(re.search(rf"^Version:\s*{re.escape(numeric)}\s*$", desc, re.MULTILINE) is not None,
            f"R SDK tarball DESCRIPTION Version does not match {numeric}")


def validate_vpro64_bridge(path):
    require(path.is_file() and not path.is_symlink() and path.stat().st_size > 0,
            f"Missing or empty VPro64 bridge archive: {path}")
    with zipfile.ZipFile(path) as archive:
        names = archive.namelist()
        require(sorted(names) == list(VPRO64_BRIDGE_ENTRIES) and len(names) == len(VPRO64_BRIDGE_ENTRIES),
                f"Unexpected VPro64 bridge ZIP entries: {names!r}")
        bas_bytes = archive.read("V7mdlImportSQLite.bas")
        ps1_bytes = archive.read("Install-VPro64Bridge.ps1")
        readme_bytes = archive.read("README.txt")
    require(len(bas_bytes) > 0 and b"\r\n" in bas_bytes and b"ImportSQLiteProject" in bas_bytes,
            "VPro64 bridge archive V7mdlImportSQLite.bas must be CRLF-formatted and expose ImportSQLiteProject")
    require(len(ps1_bytes) > 0 and b"V7mdlImportSQLite.bas" in ps1_bytes,
            "VPro64 bridge archive Install-VPro64Bridge.ps1 is invalid")
    require(len(readme_bytes) > 0 and b"V7mdlImportSQLite.bas" in readme_bytes,
            "VPro64 bridge archive README.txt is invalid")


def build_vpro64_bridge_zip(root, dest_zip):
    src_dir = root / "scripts/vpro64"
    for entry in VPRO64_BRIDGE_ENTRIES:
        src_file = src_dir / entry
        require(src_file.is_file() and not src_file.is_symlink() and src_file.stat().st_size > 0,
                f"Missing required VPro64 bridge source file: {src_file}")
    # Enforce byte-for-byte parity with Desktop embedded resources when present.
    embedded_dir = root / "app/resources/vpro64"
    for mirrored in ("V7mdlImportSQLite.bas", "README.txt"):
        embedded_file = embedded_dir / mirrored
        if embedded_file.is_file():
            require(embedded_file.read_bytes() == (src_dir / mirrored).read_bytes(),
                    f"Embedded {embedded_file} drifted from {src_dir / mirrored}")
    with zipfile.ZipFile(dest_zip, "w", compression=zipfile.ZIP_DEFLATED) as archive:
        for entry in VPRO64_BRIDGE_ENTRIES:
            info = zipfile.ZipInfo(entry, date_time=(2026, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o100644 << 16
            archive.writestr(info, (src_dir / entry).read_bytes())
    validate_vpro64_bridge(dest_zip)


def validate_portable(directory, group, full):
    if group == R_SDK_GROUP:
        validate_r_sdk(directory / R_SDK_ASSET, full)
    elif group == VPRO64_BRIDGE_GROUP:
        validate_vpro64_bridge(directory / VPRO64_BRIDGE_ASSET)
    elif group.startswith("windows-"):
        arch = group.removeprefix("windows-")
        binary = (directory / ASSETS[group][0]).read_bytes()
        cpu(binary, "pe", arch)
        with zipfile.ZipFile(directory / ASSETS[group][1]) as archive:
            require(archive.namelist() == ["VPro.exe"], "Unexpected Windows ZIP entries")
            require(archive.read("VPro.exe") == binary, "Windows ZIP payload differs")
    elif group.startswith("linux-"):
        arch = group.removeprefix("linux-")
        validate_deb(directory / ASSETS[group][0], arch, full)
        validate_rpm(directory / ASSETS[group][1], arch, full)
        cpu(tar_payload((directory / ASSETS[group][2]).read_bytes(), "VPro"), "elf", arch)
    else:
        with zipfile.ZipFile(directory / ASSETS[group][1]) as archive:
            names = archive.namelist()
            executable = "VPro.app/Contents/MacOS/VPro"
            info_path = "VPro.app/Contents/Info.plist"
            require(names.count(executable) == names.count(info_path) == 1,
                    "Missing/duplicate macOS ZIP bundle entries")
            cpu(archive.read(executable), "macho", "universal")
            info = plistlib.loads(archive.read(info_path))
            numeric = version(full)[1]
            require(info["CFBundleVersion"] == info["CFBundleShortVersionString"] == numeric,
                    "macOS ZIP version mismatch")
