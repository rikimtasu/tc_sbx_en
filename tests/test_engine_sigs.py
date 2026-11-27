"""Verify all byte signatures in patch-src/engine_patch.c uniquely match SBXtream.exe."""
from __future__ import annotations

import re
import struct
import unittest
from pathlib import Path

import pefile

ROOT = Path(__file__).resolve().parents[1]
EXE_PATH = Path(r"D:\Video_Game\Visual Novel\Lillian\PSS\SBXtream\SBXtream.exe")
ENGINE_C = ROOT / "patch-src" / "engine_patch.c"


class TestSbxEngineHooks(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        pe = pefile.PE(str(EXE_PATH))
        cls.timestamp = pe.FILE_HEADER.TimeDateStamp
        cls.size_of_image = pe.OPTIONAL_HEADER.SizeOfImage
        sec = [s for s in pe.sections if s.Name.startswith(b".text")][0]
        cls.base = pe.OPTIONAL_HEADER.ImageBase + sec.VirtualAddress
        cls.data = sec.get_data()[: sec.Misc_VirtualSize]
        cls.src = ENGINE_C.read_text(encoding="utf-8")

    def test_pe_identity(self):
        self.assertEqual(self.timestamp, 0x51CAAC26)
        self.assertEqual(self.size_of_image, 0x450000)

    def test_all_13_signatures_unique(self):
        sigs = {}
        for m in re.finditer(r"const BYTE (sig_\w+)\[\]\s*=\s*\{([^}]+)\};", self.src):
            sigs[m.group(1)] = [int(x.strip(), 16) for x in m.group(2).split(",") if x.strip()]
        masks = {}
        for m in re.finditer(r'const char (mask_\w+)\[\]\s*=\s*"([^"]+)";', self.src):
            masks[m.group(1)] = m.group(2)

        mask_map = {
            "sig_clear": "mask_clear",
            "sig_set_cursor": "mask_set_cur",
            "sig_bl_render": "mask_bl_adv",
            "sig_bl_body": "mask_bl_adv",
        }
        self.assertEqual(len(sigs), 13)

        found = {}
        for name, pat in sigs.items():
            mk = masks.get(mask_map.get(name, ""), "x" * len(pat))
            self.assertEqual(len(mk), len(pat), f"{name}: mask length mismatch")
            hits = []
            plen = len(pat)
            b0 = pat[0]
            pos = 0
            while True:
                idx = self.data.find(bytes([b0]), pos, len(self.data) - plen + 1)
                if idx < 0:
                    break
                if all(mk[j] == "?" or self.data[idx + j] == pat[j] for j in range(1, plen)):
                    hits.append(idx)
                pos = idx + 1
            self.assertEqual(
                len(hits),
                1,
                f"{name}: expected 1 match, got {len(hits)} ({[hex(self.base + h) for h in hits[:5]]})",
            )
            found[name] = hits[0]

        tw = found["sig_typewriter"]
        for reloff in (0x2CB, 0x2DE, 0x2FD, 0x34D):
            self.assertEqual(self.data[tw + reloff], 0xE8)
        ew = tw + 0x2DE + 5 + struct.unpack_from("<i", self.data, tw + 0x2DE + 1)[0]
        ea = tw + 0x2FD + 5 + struct.unpack_from("<i", self.data, tw + 0x2FD + 1)[0]
        self.assertEqual(self.data[ew + 0x5C : ew + 0x5E], b"\x0f\x85")
        self.assertEqual(self.data[ea + 0x56 : ea + 0x58], b"\x75\x38")
        self.assertEqual(self.data[ea + 0x1A4], 0xE8)
        ssp = ea + 0x1A4 + 5 + struct.unpack_from("<i", self.data, ea + 0x1A4 + 1)[0]
        self.assertEqual(self.base + ssp, 0x00489FF0)

        blr = found["sig_bl_render"]
        self.assertEqual(self.data[blr - 0x2B], 0x52)
        self.assertEqual(self.data[blr - 0x2A], 0xE8)
        cg = (blr - 0x2A) + 5 + struct.unpack_from("<i", self.data, blr - 0x2A + 1)[0]
        self.assertEqual(self.base + cg, 0x0048FCC0)


if __name__ == "__main__":
    unittest.main()
