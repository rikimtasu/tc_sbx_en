"""GAMEDAT PAC2 archive reader/writer for Twinkle Crusaders -Passion Star Stream- (PC).

Layout
------
    0x00  char[12]  "GAMEDAT PAC2"
    0x0C  u32       entry count
    0x10  char[32] * count   NUL-padded CP932 member names
          u32 offset, u32 size * count   (offsets relative to data base)
          data base

Individual members may be obfuscated with the engine's rolling XOR
(seed 0xC5, step 0x5C) - e.g. textdata.bin and the .bbn config scripts.
"""
from __future__ import annotations

import struct
from dataclasses import dataclass

MAGIC = b"GAMEDAT PAC2"


def decrypt(data: bytes | bytearray) -> bytes:
    """Rolling XOR obfuscation used for several PAC2 members (self-inverse)."""
    out = bytearray(data)
    key = 0xC5
    for i in range(len(out)):
        out[i] ^= key
        key = (key + 0x5C) & 0xFF
    return bytes(out)


_TEXTDATA_SIG = b"\x95\x6b\x3c\x9d"
_PLAIN_MAGICS = (b"PJADV", b"GAMEDAT", b"ANM1", b"PJGraphicDef")


def _control_score(data: bytes) -> int:
    return sum(1 for b in data if (b < 0x20 and b not in (9, 10, 13)) or b == 0x7F)


def is_encrypted(data: bytes) -> bool:
    """Obfuscated members decode to text/magic without stray control bytes."""
    head = data[:64]
    if head.startswith(_PLAIN_MAGICS):
        return False
    if data[:4] == _TEXTDATA_SIG or decrypt(data[:16]).startswith(_PLAIN_MAGICS):
        return True
    return _control_score(decrypt(head)) < _control_score(head)


@dataclass
class Member:
    name: str
    offset: int
    size: int


class Pac2Archive:
    def __init__(self, path: str):
        self.path = path
        with open(path, "rb") as f:
            self.raw = f.read()
        if self.raw[:12] != MAGIC:
            raise ValueError(f"{path}: not a GAMEDAT PAC2 archive")
        count = struct.unpack_from("<I", self.raw, 12)[0]
        self.base = 0x10 + count * 32 + count * 8
        self.members: list[Member] = []
        for i in range(count):
            name = self.raw[0x10 + i * 32:0x10 + i * 32 + 32].split(b"\0", 1)[0].decode("cp932")
            off, size = struct.unpack_from("<II", self.raw, 0x10 + count * 32 + i * 8)
            self.members.append(Member(name, self.base + off, size))

    def get(self, name: str) -> bytes:
        for m in self.members:
            if m.name == name:
                return self.raw[m.offset:m.offset + m.size]
        raise KeyError(name)

    def get_plain(self, name: str) -> bytes:
        data = self.get(name)
        return decrypt(data) if is_encrypted(data) else data


def build_archive(members: list[tuple[str, bytes]], out_path: str) -> int:
    """Write a GAMEDAT PAC2 archive from (name, payload) pairs.

    Names are written as 32-byte CP932, members stored back to back in the
    given order relative to the data base. Returns the file size.
    """
    count = len(members)
    if count > 0xFFFFF:
        raise ValueError("PAC2 supports at most 0xFFFFF members")
    names = bytearray()
    table = bytearray()
    body = bytearray()
    for name, data in members:
        raw = name.encode("cp932")[:31]
        names += raw.ljust(32, b"\0")
        table += struct.pack("<II", len(body), len(data))
        body += data
    out = MAGIC + struct.pack("<I", count) + bytes(names) + bytes(table) + bytes(body)
    with open(out_path, "wb") as f:
        f.write(out)
    return len(out)
