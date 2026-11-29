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

    def test_pvp_mod_signatures_and_call_targets(self):
        pvp_src = (ROOT / "patch-src" / "pvp_mod.c").read_text(encoding="utf-8")
        addrs = {}
        for m in re.finditer(r"#define\s+(ADDR_\w+|FN_\w+)\s+0x([0-9A-Fa-f]+)u?", pvp_src):
            addrs[m.group(1)] = int(m.group(2), 16)
        sigs = {}
        for m in re.finditer(r"static const BYTE (sig_\w+)\[\d+\]\s*=\s*\{([^}]+)\};", pvp_src):
            sigs[m.group(1)] = bytes(int(x.strip(), 16) for x in m.group(2).split(",") if x.strip())

        checks = [
            ("sig_mutex_jne", addrs["ADDR_MUTEX_JNE"] - 5, None),
            ("sig_winmain_tick", addrs["ADDR_WINMAIN_TICK"], addrs["FN_GET_FRAME_DT"]),
            ("sig_rng_mod", addrs["ADDR_RNG_MOD"], None),
            ("sig_direct_rand", addrs["ADDR_DIRECT_RAND_CALL"], addrs["ADDR_CRT_RAND"]),
            ("sig_is_btl", addrs["ADDR_MAIN_IS_BTL_CALL"], addrs["FN_IS_BTL_ACTIVE"]),
            ("sig_btl_upd", addrs["ADDR_MAIN_BTL_CALL"], addrs["FN_BTL_UPDATE"]),
            ("sig_char_sel", addrs["ADDR_CHAR_SELECT_CALL"], addrs["FN_CHAR_SELECT_TICK"]),
            ("sig_stage_sel", addrs["ADDR_STAGE_SELECT_CALL"], addrs["FN_STAGE_SELECT_TICK"]),
            ("sig_vscpu_setup", addrs["ADDR_VSCPU_SETUP_CALL"], addrs["FN_BTL_SETUP"]),
            ("sig_vscpu_init", addrs["ADDR_VSCPU_INIT_CALL"], addrs["FN_BTL_INIT1"]),
            ("sig_cmd_dtor", addrs["ADDR_CMD_UI_DTOR_CALL"], addrs["FN_CMD_UI_DTOR"]),
            ("sig_ex_gate1", addrs["ADDR_EX_GATE1_CALL"], addrs["FN_GET_ACTIVE_SIDE"]),
            ("sig_ex_upd", addrs["ADDR_EX_UPDATE_CALL"], addrs["FN_EX_WIN_UPDATE"]),
            ("sig_ex_gate2", addrs["ADDR_EX_GATE2_CALL"], addrs["FN_GET_ACTIVE_SIDE"]),
            ("sig_unit_load_t", addrs["ADDR_UNIT_LOAD_TGT"], addrs["FN_BUILD_TGT_TEXTURE"]),
            ("sig_tgt_sel_ini", addrs["ADDR_TGT_SEL_INIT"], addrs["FN_TGT_SEL_INIT"]),
            ("sig_endscene_hk", addrs["ADDR_ENDSCENE_HOOK"], addrs["FN_D3D_UNBIND_TEX"]),
        ]
        for sig_name, va, expected_target in checks:
            sig = sigs[sig_name]
            off = va - self.base
            actual = self.data[off : off + len(sig)]
            self.assertEqual(actual, sig, f"{sig_name} mismatch at {hex(va)}")
            if expected_target is not None:
                self.assertEqual(actual[0], 0xE8)
                target = va + 5 + struct.unpack_from("<i", actual, 1)[0]
                self.assertEqual(target, expected_target, f"{sig_name} call target mismatch")


if __name__ == "__main__":
    unittest.main()
