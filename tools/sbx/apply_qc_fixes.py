"""Apply full translation QC fixes across all 1,201 rows of SBXtream script."""
from __future__ import annotations

import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
TRANS_PATH = ROOT / "work" / "sbx_trans" / "gt_output" / "0002_scene.json"

# Exact row-level QC fixes verified against original JP script & TC_PSS glossary/UI
ROW_FIXES: dict[int, str] = {
    3: "「Don't let your senpai show you up--give it your all!」",
    16: "「On the flip side, if our party's HP hits zero, it's game over, so be careful.」",
    21: "「Yeah. But only 'the character who takes the hit when the STUN Gauge reaches zero' gets stunned, so watch out for that.」",
    22: "「I see. So even if our party's STUN Gauge hits zero, Ria-senpai and I won't get stunned at the same time.」",
    23: "「Right. Though attacking isn't the only way to stun someone.」",
    31: "「Next is this. Try taking a look at the 'Timeline', where you can see the state of a Kuru☆Kuru battle at a glance.」",
    33: "「These marks are called 'Symbols', and they show the positional relationship between characters.」",
    40: "「So the speed moving to the left is the same for both allies and enemies, huh.」",
    41: "「That's why by looking at this screen, you can tell 'which side can attack first'.」",
    43: "「Uhh... there's 'Attack' and 'Chant'. There's one more grayed-out button too--I take it that's off-limits for now?」",
    44: "「Yep, yep. Let's learn the basic actions first, okay?\\s04」".replace("\\s04", r"\s04"),
    48: "「You perform Spirit Arts attacks matching this attribute. So Synn-kun has the Dark attribute.」",
    58: "「Pushed back...? You mean taking a hit pushes you farther away from ACT?」",
    77: "「That's the spirit♪ Then first, try picking 'Attack'.」",
    84: "「Then next, try picking 'Chant' when it's my turn to act.」",
    93: "「Just kid~ding♪ In this case, picking 'Attack' is totally fine too, really.」",
    110: "「For now, let's pick 'Attack' and choose a Unison Leader.」",
    115: "「Rumble!? Wh-wh-wh-what is this?!」",
    116: "「Whoa, whoa, calm down. Since you reached ACT at the exact same time as an enemy, it turned into a 'Rumble Attack'.」",
    117: "「What does that mean?!」",
    148: "「And I have Lumiel, Angel of Flashing Light. So I'm Light. By the way, Synn-kun has Avanshell, Angel of Pitch Darkness--the Dark element.」",
    162: "「Both the damage dealt and the distance knocked back when taking an attack are greater.」",
    193: "「But aiming for a Unison Attack requires us to be together when we return, so it's a bit up to luck, isn't it?」",
    213: "「Don't overthink it, it's fine. Basically, just think of it as having a chance to do a Unison Attack with a big group even if a Symbol is 1 space behind.」",
    242: "「I see~~. If it becomes a Unison Attack, the Attack LV increases by the number of participating characters.」",
    243: "「And if we chant, the Attack LV goes up, right?」",
    263: "「'Power' means this Attack LV number. If this number's higher, you take the Rumble, plain and simple.」",
    300: "「Even so, even if she joins us, Shio-chan doesn't have a Rosary and can't transform, right?」",
    302: "「No, not that... you can only fight these demons with Spirit Arts.」",
    313: "「Instead, though, all of the Crusaders get a boost to their attack power and critical rate.」",
    327: "「At the start of battle, it counts down 3, 2, 1, GO!, right?」",
    348: "「Once this EX Gauge goes over 100%, I can use my special move--Extra Attack!」",
    350: "「Don't call me a mid-boss!!」",
    353: "「Is this a death flag!? Waaaah, that's bullying!!」",
    356: "「Demon Mail-Order: Special Delivery!!」",
    364: "「The attribute attached to my Symbol and...」",
    365: "「...the attribute shown when targeting me for an attack don't always match.」",
    382: "「EX Gauge? What's this?」",
    384: "「Once this EX Gauge goes over 100%, I can use my special move--Extra Attack!」",
    390: "「Demon Mail-Order: Special Delivery!!」",
    397: "「The attribute attached to my Symbol and...」",
    398: "「...the attribute shown when targeting me for an attack don't always match.」",
    405: "「Well, that's about it, though... wanna watch this tutorial again?」",
    410: "「Special moves... I wonder if we can use them too...」",
    421: "「Whoa!! Some kind of round ring popped up!!」",
    437: "「And mine is 'Demon's Rave.' Along with Dark-attribute damage, it has an effect that blasts the opponent backward.」",
    464: "「The move added for me is an upgraded version of 'Raging Nova': 'Volcane Melt Swarm'.」",
    467: "「For me, 'Noblesse Laser' is upgraded and becomes 'Dimensional Wave'.」",
    470: "「For Ria, 'Cardinal Brightia' gets stronger and turns into 'Execute Divinity'.」",
    476: "「Lolotte's and mine are still--」",
    486: "「'Double push...'」",
    490: "「And now for what you've all been waiting for. Demon Lord-sama's signature special move, usable when the EX Gauge is at 200% or more: 'Arcane Meteor Stream'!」",
    495: "「This move consumes 200% of the EX Gauge to summon the allies Demon Lord-sama has contracted with. It attacks the enemy with a relentless combo.」",
    501: "「That's not all. That wild Chairwoman's in there too. When she shows up, even the STUN Gauge goes down in a flash!」",
    563: "「On top of that, Ms. Hysteria and Ria-chan actually got selectable EX Attacks added too.」",
    593: "「You know, though... when we get stronger, the enemies generally get stronger too.」",
    758: "「It lowers not only Attack Power and Attack LV, but also Wait Time and Cast Speed, among other things.」",
    781: "「Awesome! So it's like a stronger version of Chairman's move, huh?」",
    815: "「So Illear, you have the 'Divine' attribute for both your Attack Attribute and Guardian Attribute, right?」",
    821: "「It lets you perform consecutive attacks based on the number of remaining STUN Gauge stars on the target, right?」",
    828: "「On top of that, it even shaves down the STUN Gauge for every chain explosion...?」",
    852: "「I also possess the 'Divine' attribute, granting me an advantage over lesser beings.」",
    883: "「The other is 'Don't Forget That Girl!?'」",
    963: "「After all, she can wield all three core attributes: Fire, Water, and Lightning!」",
    968: "「Next up is the Water move, 'Chee-Kama Squall'!」",
    971: "「Finally, the Lightning move: 'Electrical Camouflage'!」",
    1031: "「If other Symbols are near the target's frame, it blasts them too--a brutal area attack!」",
    1045: "「It boosts resistance against Fire, Water, Lightning, and Light attacks!」",
    1079: "「Nuhuhu...」",
    1094: "「While dealing damage to the target, it adds wait time to them based on my Magic LV.」",
    1098: "「It's a super-duper support skill that massively boosts all allies' Magic LV and Base Attack!」",
    1112: "「Nihihi. Not that I even need your help or anything, Big Brother!」",
    1116: "「Long time no see, everyone! It's Shel!」",
    1120: "「Good point! Truth be told, Shel is Synn's Guardian Angel, 'Avanshell'!」",
    1132: "「Spot on! Just like this--」",
    1140: "「Moving right along, onto the next one!」",
    1142: "「Shel's Attack LV changes all the time! If an opponent's Attack LV is a multiple of it...」",
    1152: "「Heh-heh!」",
    1158: "「Anyway! Since everyone's support got Shel into the roster, Shel's gonna give it 110%!」",
    1160: "「And so! This has been Shel--」",
    1164: "「What are you talking about? We're doing a collab campaign together, so everyone already knows you!」",
    1170: "「Now then, here are the EX Attacks you've been waiting for!」",
    1182: "「Don't worry, you won't strike out with this one!」",
}


def main() -> int:
    rows = json.loads(TRANS_PATH.read_text(encoding="utf-8"))
    changed = 0
    for idx, new_msg in sorted(ROW_FIXES.items()):
        old_msg = rows[idx]["message"]
        if old_msg != new_msg:
            rows[idx]["message"] = new_msg
            changed += 1
    TRANS_PATH.write_text(json.dumps(rows, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"Applied {changed}/{len(ROW_FIXES)} QC fixes to {TRANS_PATH}")

    # Verify zero stragglers remain
    leftovers = []
    for i, r in enumerate(rows):
        m = r["message"]
        if any(tok in m for tok in ["『", "』", "....", "Hisu", "Exect", "Maou", "Avant Shel", "Aqua", "Thunder"]):
            leftovers.append((i, m))
        if re.search(r"\b(Lv|attack LV)\b", m):
            leftovers.append((i, m))
    print(f"Remaining QC stragglers: {len(leftovers)}")
    for i, m in leftovers:
        print(f"  [{i:04d}] {m}")
    return 1 if leftovers else 0


if __name__ == "__main__":
    raise SystemExit(main())
