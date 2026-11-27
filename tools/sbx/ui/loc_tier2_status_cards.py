"""Localize all 42 Tier 2 Character Status & EX Encyclopedia cards (btl_status_pa*.EPA)."""
from __future__ import annotations

import sys
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "sbx" / "ui"))
from render_helpers import (  # noqa: E402
    DEFAULT_FONT,
    clear_box,
    draw_outlined_text,
    draw_text_in_box,
    fit_font,
    load_font,
)

ORIG_DIR = ROOT / "work" / "ui_orig"
EN_DIR = ROOT / "work" / "ui_en"

CONDENSED = Path(r"D:\Documents\Twinkle_Crusaders_GoGo\BarlowSemiCondensed\BarlowSemiCondensed-Bold.ttf")
if not CONDENSED.is_file():
    CONDENSED = DEFAULT_FONT

# Each entry:
#   pa_code: (
#       display_name,
#       (bio_line1, bio_line2),
#       list of (category, condition_pill_or_None, move_name, (desc1, desc2), color_kind)
#       or None if "No Technique EX"
#   )
# color_kind: "red" (attack), "green" (heal), "orange" (support/buff)
STATUS_DATA: dict[str, tuple[str, tuple[str, str], list[tuple[str, str | None, str, tuple[str, str], str]] | None]] = {
    "pa01": (
        "Nanaka Yuugiri",
        (
            "High attack power with average speed and casting speed. Pairs wonderfully with her childhood friend Synn.",
            "A capable damage dealer who foregoes defense in favor of a pure 'hit them before they hit you' style.",
        ),
        [
            ("Attack", None, "Raging Nova", ("Deals 2x-3x normal attack damage.", "Also reduces the enemy's STUN Gauge."), "red"),
            ("Power Attack", "Cast Only", "Volcane Melt Swarm", ("Deals 3x-4x normal attack damage.", "Shatters barriers and excels against high-defense foes."), "red"),
        ],
    ),
    "pa02": (
        "Lolotte Rosenkreuz",
        (
            "Capricious speed makes her tricky to sync with allies, as she can move either fast or slow.",
            "Specializes in healing, making her indispensable in wars of attrition and against heavy-hitting foes.",
        ),
        [
            ("Barrier Support", None, "Absolute Tears", ("Erects a barrier that reduces 3-4 hits of", "any incoming enemy attack to 0 damage."), "orange"),
            ("Heal", None, "Seraphic Whisper", ("Restores 20% to 100% HP, refills STUN Gauge,", "and cures allies' Stun status."), "green"),
        ],
    ),
    "pa03": (
        "Misa B. Cristelis",
        (
            "Low attack power, but top-class speed lets her unleash rapid strikes and disrupt enemy turns.",
            "Slow casting makes timing powered EX moves tricky, yet mastering them grants a huge edge.",
        ),
        [
            ("Multi-Hit", None, "Noblesse Laser", ("Combo attack adding up to 5 RUSH hits.", "Greatly reduces the enemy's STUN Gauge."), "red"),
            ("Power Multi-Hit", "Cast Only", "Dimensional Wave", ("Combo attack adding up to 6 RUSH hits.", "Reduces enemy STUN Gauge by 2 per hit."), "red"),
            ("AoE Attack", None, "Blastic Cyclone", ("Shockwave AoE that hits nearby foes too.", "More foes in range boost hits and damage."), "red"),
        ],
    ),
    "pa04": (
        "Ria Kujou",
        (
            "Slow movement, but fast casting speed. Standard base stats paired with skills that drain EX and knock back.",
            "When cast, her enhanced EX Attack can even steal part of the opponent's EX Gauge.",
        ),
        [
            ("Support Attack", None, "Cardinal Brightia", ("Deals damage while lowering enemy STUN & EX", "Gauges and knocking the target back."), "red"),
            ("Power Support", "Cast Only", "Execute Divinity", ("Deals damage, drains STUN/EX, knocks back,", "and absorbs part of the drained EX Gauge."), "red"),
            ("Support Effect", None, "Sprite Strain", ("Support skill boosting the attack power of all", "allies attacking on that frame."), "orange"),
        ],
    ),
    "pa05": (
        "Azel",
        (
            "A high-ranking angel granted Re-Crea's revelation; his world-shattering strength endures even now.",
            "Wields techniques that erect damage-nullifying barriers or completely vaporize the enemy's EX Gauge.",
        ),
        [
            ("Support Attack", None, "Hour of Final Judgment: Sanction of Light", ("Unleashes heavy damage with holy power", "and empties the enemy's EX Gauge to zero."), "red"),
            ("Barrier Support", "EX 200%+", "Miraculous Protection: Barrier of Light", ("Creates a sturdy barrier of Spirit Power,", "reducing 8-10 incoming hits to 1 damage."), "orange"),
        ],
    ),
    "pa06": (
        "Sally-chan",
        (
            "Quick on her feet with standard stats elsewhere, though her EX Attack carries self-destruct risk.",
            "Low cost for her solid performance--a handy bonus pick to round out any party.",
        ),
        [
            ("Random Attack", None, "Demon Mail-Order (Hammer)", ("Attacks using her favorite Demon Mail-Order.", "Bonks the enemy with a toy squeaky hammer."), "red"),
            ("Random Heal", None, "Demon Mail-Order (Cake)", ("Heals using her favorite Demon Mail-Order.", "Restores ally HP with a delicious cake."), "green"),
            ("Random Self-Hit", None, "Demon Mail-Order (Bomb)", ("Backfires via her favorite Demon Mail-Order!", "The bomb explodes and damages your own party."), "red"),
        ],
    ),
    "pa09": (
        "Melilot",
        (
            "High stats nearly across the board with no glaring flaws, plus an ironclad immunity to normal magic.",
            "Can lack a decisive finisher and carries a somewhat steep party cost.",
        ),
        [
            ("Multi-Hit", None, "Bolt Stinger", ("Fires a volley of lightning arrows,", "adding up to 5 hits to the RUSH count."), "red"),
            ("Attack", None, "Boost Frenzy", ("Temporarily amplifies her power for that", "frame to deliver massive damage."), "red"),
            ("Wait Speed Buff", None, "Shadow Reactor", ("Instantly pulls all non-ACT allies up to the", "position of the ally closest to ACT."), "orange"),
            ("Heal", None, "Aqua Salvation", ("Restores HP with healing water magic and", "cures Stun status for all allies."), "green"),
        ],
    ),
    "pa13": (
        "Macaron",
        (
            "High firepower, fast casting, and good speed, offset by fragile defense.",
            "Her EX Attacks can knock foes far back or rally ally stats, giving her strong support value too.",
        ),
        [
            ("Attack", None, "Burn Comet Splash", ("Deals damage and adds extra wait time to the", "target scaling with her own Magic LV."), "red"),
            ("Attack Support", None, "Legionic Weaver", ("Rallies party morale with an inspiring call,", "greatly boosting all allies' Magic LV & Attack."), "orange"),
        ],
    ),
    "pa15": (
        "Feena Fam Earthlight",
        (
            "An ultra-agile princess with high attack and speed, though fragile and easily knocked back.",
            "Unleashes high-power multi-hit EX combos and can lock the enemy's EX Gauge--a true technical fighter.",
        ),
        [
            ("Multi-Hit", None, "Earthlight Limit Break", ("Unleashes a rapid 4-7 hit flurry of strikes", "with her Lost Technology sword."), "red"),
            ("EX Support", None, "Lost Technology: IF", ("Locks all changes to the enemy's EX Gauge", "(both gains and EX drains) for a set time."), "orange"),
        ],
    ),
    "pa17": (
        "Yui Inaba & Suzuno",
        (
            "Heroically well-balanced stats with no weaknesses, though her snack buffs require EX Gauge to eat.",
            "The spirit Suzuno stays faithfully by her side strictly as a battle advisor.",
        ),
        [
            ("Attack", None, "Prism Frya Fire", ("Deals effective damage even against high-DEF", "foes and shatters enemy barriers."), "red"),
            ("Heal & Buff", None, "Secret Stash of Snacks", ("Restores HP with hidden snacks and grants a", "random helpful stat boost as a bonus."), "green"),
        ],
    ),
    "pa19": (
        "Temari Tokura",
        (
            "Fusing science and magic yielded wild results: fragile defense, but unmatched casting speed & variety.",
            "Electrical Camouflage is a signature trick that renders her completely invisible to targeting.",
        ),
        [
            ("Attack", None, "Lovely Rabbit Dancing", ("Deals damage and knocks the target back.", "Heavier foes get knocked back even further."), "red"),
            ("Optical Camo", None, "Electrical Camouflage", ("Enters Stealth so enemies cannot target her.", "Ends at ACT or if caught in an AoE hit."), "orange"),
            ("Regen Heal", None, "Chee-Kama Squall", ("Cures all allies' ailments & Stun, and grants", "continuous HP regen until her next ACT."), "green"),
        ],
    ),
    "pa21": (
        "Chelsea Arcot",
        (
            "Offense and defense worthy of a Divine Knight; her EX lets her shield teammates with her own body.",
            "Her slow casting and wait times are just part of her charm.",
        ),
        [
            ("Attack", None, "Divine Slash", ("Deals reliable damage even against high-DEF", "foes and shatters enemy barriers."), "red"),
            ("Guard & Heal", None, "Shining Ruler", ("Modest heal + locks enemy targeting onto", "herself to Cover allies until her next turn."), "green"),
        ],
    ),
    "pa24": (
        "New Magical Girl Rin",
        (
            "A magical girl commanding diverse EX Attacks, channeling Light and Dark via her contracted spirit Saber.",
            "Huge tactical versatility, though her critical rate and weight are on the low side.",
        ),
        [
            ("AoE Attack", None, "Scarlet Dracul Anchor", ("AoE blast dealing bonus damage if other foes", "are near the target's frame."), "red"),
            ("Multi-Hit", None, "Cutting Seven Colors", ("Up to 10-hit combo! Accuracy is decent, but", "missing a hit cuts the combo short."), "red"),
            ("Seal Attack", None, "Photonic Cage", ("Deals light damage and seals enemy EX moves.", "Lasts even longer against Light-attribute foes."), "orange"),
            ("Support Attack", None, "Little Excalibur", ("Deals damage while raising a Light barrier", "reducing Fire, Water, Lightning & Light damage."), "orange"),
        ],
    ),
    "pa25": (
        "Unohana no Sakuya Hime",
        (
            "As a local deity, her base stats and EX skills are superb, excelling at both offense and party support.",
            "However, her divine power can run wild or falter depending on the situation.",
        ),
        [
            ("Stun Attack", None, "Ruri, Go!", ("Deals damage and briefly stuns the target", "along with foes on adjacent timeline lanes."), "red"),
            ("Support Attack", None, "Divine Punishment Beam", ("Deals damage while reducing the target's", "STUN Gauge and EX Gauge."), "red"),
            ("Heal", None, "Local Deity's Blessing", ("Restores STUN Gauge and cures all allies'", "Stun/ailments, plus a small HP heal."), "green"),
            ("Stat Buff", None, "Leyline Activation", ("Temporarily boosts casting speed and", "timeline wait speed for all allies."), "orange"),
        ],
    ),
    "pa26": (
        "Kayoko Kanou & Seira",
        (
            "A nimble swordswoman who toys with foes and finishes them with swift cast attacks.",
            "Makes up for lower power and defense with speed and volume--unrivaled at exploiting openings.",
        ),
        [
            ("All-Foe Attack", None, "Special Move!! Clear and Serene Mind", ("Deals damage and knocks back all enemies.", "Knockback scales with EX Gauge spent."), "red"),
            ("Combo Attack", None, "Don't Forget That Girl!?", ("Unleashes a 4-hit combo attack while raising", "the entire party's critical hit rate."), "red"),
        ],
    ),
    "pa27": (
        "Tsubame Matsunaga",
        (
            "An agile, versatile infighter wielding 'Hiragumo', a weapon built by her father.",
            "Her diverse EX moves boost her offense while offering healing and support to turn the tide.",
        ),
        [
            ("Support Attack", None, "Stun Leon", ("Deals damage and halves timeline speed for", "the target and foes on adjacent lanes."), "red"),
            ("Power Attack", None, "Fire Horner", ("Effective even against high-DEF foes.", "When cast, also inflicts damage over time."), "red"),
            ("Heal", None, "Recovery", ("Restores ally HP.", "Limited to 2 uses per battle."), "green"),
            ("Attack", None, "Darkness Parrish", ("Boosts attack power for that frame to deal", "heavy damage and knock the target back."), "red"),
        ],
    ),
    "pa28": (
        "Synn Sakura",
        (
            "Well-rounded in attack, speed, and casting speed, letting him adapt smoothly to any situation.",
            "His EX calls upon the friends he's met; carrying Demon Lord blood, his awakened power is fathomless.",
        ),
        [
            ("Attack", None, "Demon's Rave", ("Deals heavy damage and can knock the", "enemy back to a rear timeline frame."), "red"),
            ("Summon Ally", None, "Fatality Force", ("Borrows friends' strength to unleash an", "assist attack; the arriving ally is random."), "orange"),
        ],
    ),
    "pa29": (
        "Demon Lord Synn",
        (
            "Top-class across attack, speed, and casting speed, capable of handling any battlefield situation.",
            "Still calls upon his allies with EX Attacks; now awakened as the Demon Lord, no one can stop him.",
        ),
        [
            ("Attack", None, "Demon's Rave", ("Deals heavy damage and can knock the", "enemy back to a rear timeline frame."), "red"),
            ("Power Summon", "EX 200%+", "Arcane Meteor Stream", ("Borrows many allies' strength for a huge", "assist barrage; arriving allies are random."), "orange"),
        ],
    ),
    "pa30": (
        "Demon Nanaka",
        (
            "Awakened as a demon, boosting every stat--still shares unbeatable synergy with childhood friend Synn.",
            "A fierce damage dealer with zero defensive tricks, living strictly by 'strike before being struck'.",
        ),
        [
            ("Power Attack", None, "Volcane Melt Swarm", ("Deals 3x-4x normal attack damage.", "Shatters barriers and excels vs high DEF."), "red"),
            ("Power Attack", "EX 200%+", "Salamandel Javelin", ("Upgraded Salamandel Spear: adds a frame-wide", "attack boost for all allies on top of burn."), "red"),
            ("Power Attack", None, "Salamandel Spear", ("Deals barrier/DEF-piercing damage and sets", "the target ablaze for damage over time."), "red"),
        ],
    ),
    "pa31": (
        "Eauderourke",
        (
            "True to his looks, a heavyweight powerhouse who refuses to budge from half-hearted hits.",
            "Drains enemy HP straight into his own belly--long live the ultimate glutton!",
        ),
        [
            ("Drain Attack", None, "Aether Scavenger", ("Deals damage to the enemy and restores", "ally HP equal to the damage dealt."), "red"),
        ],
    ),
    "pa32": (
        "Arden",
        (
            "Top-notch brute strength and heavy weight balance out his slow movement speed.",
            "His EX bellows loudly enough to stun multiple foes--a shame he's actually handsome when quiet.",
        ),
        [
            ("Attack", None, "Grind Voice", ("Deals heavy damage to the target.", ""), "red"),
            ("Power AoE", "EX 200%+", "Chaotic Howler", ("Overwhelms foes with a deafening roar,", "dealing damage and stunning all enemies."), "red"),
        ],
    ),
    "pa33": (
        "Pasta",
        (
            "Fast with frequent turns, though lacking a big finisher--so she corners foes with rapid combos, nya!",
            "Once again fighting her hardest for her beloved Bylous-nyama.",
        ),
        [
            ("Multi-Hit", None, "Accel Sonic Slash", ("Strikes at blinding speed, unleashing a", "combo that adds up to 6 RUSH hits."), "red"),
        ],
    ),
    "pa34": (
        "Soltia",
        (
            "High stats across the board with no obvious weak spots, plus a trait that halves normal magic damage.",
            "Carries a high party cost, but compensates with a wide arsenal of EX Attacks.",
        ),
        [
            ("Multi-Hit", None, "Bolt Stinger", ("Fires a volley of lightning arrows,", "adding up to 5 hits to the RUSH count."), "red"),
            ("Attack", None, "Boost Frenzy", ("Temporarily amplifies her power for that", "frame to deliver massive damage."), "red"),
            ("Support Attack", None, "Heaven's Note", ("Deals damage, reduces enemy EX Gauge,", "and knocks the struck target back."), "red"),
            ("Heal", None, "Aqua Salvation", ("Restores HP with healing water magic and", "cures Stun status for all allies."), "green"),
        ],
    ),
    "pa35": (
        "Bylous",
        (
            "A pure-offense breakthrough fighter with top-tier normal-attack versatility and a terrifying 1-hit stun EX.",
            "Has zero party-support skills--a textbook lone wolf.",
        ),
        [
            ("Stun Attack", None, "Finality Vortex", ("Deals damage, instantly zeroes the STUN Gauge", "to stun the foe, and shatters barriers."), "red"),
        ],
    ),
    "pa36": (
        "Berserk Bylous",
        (
            "Boasts the strongest, nastiest stats with heavy weight that ignores normal knockback and comeback EX moves.",
            "Highest cost in the game, forcing fewer party members or weaker teammates.",
        ),
        [
            ("Attack", None, "Deadly Assault", ("Deals damage, heavily reduces enemy STUN", "Gauge, and can leave them incapacitated."), "red"),
            ("Finishing Move", "EX 300%+", "Aether Banishment", ("Has a chance to blow away a huge chunk of", "enemy HP, pushing them to the brink."), "red"),
        ],
    ),
    "pa37": (
        "Paqy Demon",
        (
            "Unlike ordinary demon mobs, a special mob with Dark offense & defense--costing slightly more as a result.",
            "Even in this form, a loyal familiar who flies back to his true form whenever the Demon Lord calls.",
        ),
        None,
    ),
    "pa38": (
        "Demon Mob (Normal)",
        (
            "Your textbook lesser demon mob, selling itself on standard stats and bargain-basement cost.",
            "Cannot use EX Attacks, so treat it mainly as extra body count.",
        ),
        None,
    ),
    "pa39": (
        "Demon Mob (Speed)",
        (
            "A speed-focused lesser demon with low attack power; shines through turn volume and low cost.",
            "Cannot use EX Attacks, making it slightly unreliable for extending big RUSH chains.",
        ),
        None,
    ),
    "pa40": (
        "Demon Mob (Power)",
        (
            "A lesser demon with higher power and weight, though both increases are modest at best.",
            "Cannot use EX Attacks, but its low cost makes it usable as a cheap meat shield.",
        ),
        None,
    ),
    "pa41": (
        "Cat Demon (Normal)",
        (
            "A standard lesser demon mob that simply got a bit more cat-like.",
            "Not noticeably stronger, but keeps the same bargain cost--pick whichever look you prefer.",
        ),
        None,
    ),
    "pa42": (
        "Cat Demon (Speed)",
        (
            "A speed-type demon turned feline; still low on attack, yet even more specialized in speed than the normal mob.",
            "Everything else is, well, pretty much what you'd expect.",
        ),
        None,
    ),
    "pa43": (
        "Cat Demon (Power)",
        (
            "A power-type demon mob with an even fluffier build, though not much else changed.",
            "Great for putting together an all-cat party!",
        ),
        None,
    ),
    "pa44": (
        "Demon Mob (Normal)",
        (
            "Your textbook lesser demon mob, selling itself on standard stats and bargain-basement cost.",
            "Cannot use EX Attacks, so treat it mainly as extra body count.",
        ),
        None,
    ),
    "pa50": (
        "Masaki & Asna",
        (
            "Excels at special tactics combining Masaki's swordsmanship and Asna's power to counter and boost Unisons.",
            "Can increase enemy EX costs or rewind time to steer the battle in the party's favor.",
        ),
        [
            ("Support Attack", None, "Twin Dragon Fang Flash", ("Strikes enemies within a set range while", "increasing the enemy's EX Gauge consumption."), "red"),
            ("Time Control", "EX 200%+", "Dawn Formation", ("Rewinds time on the battlefield to pull", "another opportunity back to your allies."), "orange"),
        ],
    ),
    "pa51": (
        "Kururu",
        (
            "Wields immense magic befitting the Princess of Light, showing stunning combat prowess with instinct & drive.",
            "Leads the party as a balanced all-rounder with destructive spells, combos, and healing.",
        ),
        [
            ("Multi-Hit", None, "Feline Stampede", ("Fires arrows of light across a range; more", "enemies inside the zone mean more hits."), "red"),
            ("Power Attack", "EX 200%+", "Royal Execution", ("Gathers the power of Light for massive", "damage and shatters enemy barriers."), "red"),
            ("Heal", None, "Starlight Heal", ("Restores HP and STUN Gauge while also", "curing status ailments."), "green"),
        ],
    ),
    "pa52": (
        "Mike Kururu",
        (
            "Kururu's familiar Mike transformed into Kururu. Stats and EX power fall short of the real deal,",
            "yet he uses his natural agility to faithfully support Kururu and friends in battle.",
        ),
        [
            ("Multi-Hit", None, "Feline Stampede", ("Fires arrows of light across a range; more", "enemies inside the zone mean more hits."), "red"),
        ],
    ),
    "pa53": (
        "Chairman",
        (
            "The Princess of Darkness, rivaling Kururu in skill. Faultless across offense, healing, and trick combos.",
            "With her unpredictable ultimate technique too, she hides even greater potential.",
        ),
        [
            ("Combo Attack", None, "Symphonic Haken", ("4-hit combo that builds RUSH count while", "heavily reducing the enemy's STUN Gauge."), "red"),
            ("Drain Attack", None, "Bloody Lick Touch", ("Deals damage to the enemy and restores ally", "HP equal to half the damage dealt."), "red"),
            ("Random EX", None, "Necro Synthesizer", ("Randomly triggers one EX Attack belonging", "to any character currently in the battle."), "orange"),
        ],
    ),
    "pa54": (
        "Hamu Chairman",
        (
            "Chairman's familiar Hamuchuu transformed into Chairman. Stat-wise a downgrade of the original,",
            "yet he still wields Chairman's high attack power to relentlessly press the enemy.",
        ),
        [
            ("Combo Attack", None, "Symphonic Haken", ("3-hit combo that builds RUSH count while", "heavily reducing the enemy's STUN Gauge."), "red"),
        ],
    ),
    "pa55": (
        "Lilian",
        (
            "Combines Apprentice Sage-Witch talent with dark magic. Alongside nasty drain skills,",
            "she manipulates icon counts and timeline positions to sow chaos across the battlefield.",
        ),
        [
            ("Speed Down", None, "Gravity Press", ("Deals damage and halves timeline speed for", "the target and foes on adjacent lanes."), "orange"),
            ("Drain Attack", None, "Desiccation Menace", ("Deals damage to the enemy and restores ally", "HP equal to the damage dealt."), "red"),
            ("Icon Shuffle", None, "Perfect Harmony", ("Randomly scrambles all enemy icon positions", "along the timeline after the frame ends."), "orange"),
            ("Icon Add", "EX 200%+", "Split Mirage", ("Spawns up to 3 temporary copies of the", "caster's icon onto the timeline."), "orange"),
        ],
    ),
    "pa56": (
        "Lullshare",
        (
            "Even with weakened divine power, her stats average high. Excels at team support alongside Exael,",
            "using indirect damage, knockback, and stat debuffs rather than brute frontal assaults.",
        ),
        [
            ("Counter Attack", None, "Crossing Cosmos", ("Deals normal damage, then resets wait time", "to match the enemy icon closest to ACT."), "red"),
            ("Attack", None, "Aurora Screamer", ("Deals damage and knocks the target back;", "higher damage increases knockback distance."), "red"),
            ("Stat Debuff", None, "Mystia Paradise Lost", ("Lowers enemy stats for a set time. Cannot be", "cured by recovery EX skills, only time."), "orange"),
            ("Damage Over Time", None, "Pain Art Inferno", ("Inflicts damage over time on enemies. Cannot", "be cured by recovery EX skills, only time."), "orange"),
        ],
    ),
    "pa57": (
        "Illear",
        (
            "The supreme God of Destruction, unrivaled in pure combat power. Overwhelms foes with sheer might & volume,",
            "and disrupts them with confusion--peerless at toying with and annihilating enemies.",
        ),
        [
            ("AoE Attack", None, "Omega Desire", ("Deals AoE damage to the target icon and", "any other enemies positioned nearby."), "red"),
            ("Multi-Drain", None, "Supreme Devour", ("Hits once per remaining enemy STUN star and", "heals ally HP based on frame damage dealt."), "red"),
            ("Power Attack", "EX 300%+", "Doomsday", ("DEF-ignoring hit that breaks STUN & barriers", "and lowers all foes' weight & defense."), "red"),
            ("Force Random", None, "World End Parade", ("Forces all enemy decisions to be random;", "taking damage has a chance to snap out of it."), "orange"),
        ],
    ),
    "pa60": (
        "Shel",
        (
            "A trickster with erratic Attack LV & elements, shining through potent gadget-based EX Attacks.",
            "Rushes in for EX assists when teamed with Synn; avoids Spirit Arts due to a complex over big sis Lumiel.",
        ),
        [
            ("Stun Attack", None, "Piyo-Piyo Stun-kun LV?", ("Stuns all enemies whose Attack LV is a", "multiple of Shel's current Attack LV."), "red"),
            ("Attack", None, "demon's raVE", ("Deals damage and can knock the enemy back", "to a rear timeline frame."), "red"),
            ("Cat Demonify", None, "Nyan-Nyan Beam-kun", ("Temporarily transforms the target into a Cat", "Demon. Curable via status-healing EX skills."), "orange"),
            ("Speed Down", None, "Punishment Slime-kun", ("Slows down timeline progression for the", "target and foes on adjacent lanes."), "orange"),
        ],
    ),
}

# Unique 6th stat label per character (matching original JP & bottom radar chart label!)
SIXTH_STAT: dict[str, str] = {
    "pa01": "Unison",
    "pa02": "Healing",
    "pa03": "Technique",
    "pa04": "Temptation",
    "pa05": "Faith",
    "pa06": "Hunger",
    "pa09": "Knowledge",
    "pa13": "Reckless",
    "pa15": "Charisma",
    "pa17": "Hungry",
    "pa19": "Temaa",
    "pa21": "Dexterity",
    "pa24": "Wildness",
    "pa25": "Whimsy",
    "pa26": "Sincerity",
    "pa27": "Own Pace",
    "pa28": "Potential",
    "pa29": "Potential",
    "pa30": "Unison",
    "pa31": "Hungry",
    "pa32": "Unrequited",
    "pa33": "Unrequited",
    "pa34": "Knowledge",
    "pa35": "Guts",
    "pa36": "Hazard",
    "pa37": "Tits Lover",
    "pa38": "General",
    "pa39": "General",
    "pa40": "General",
    "pa41": "General",
    "pa42": "General",
    "pa43": "General",
    "pa44": "General",
    "pa50": "Justice",
    "pa51": "Positive",
    "pa52": "Cat Ears",
    "pa53": "Worry",
    "pa54": "Motive",
    "pa55": "Evil",
    "pa56": "Caring",
    "pa57": "Selfish",
    "pa60": "Tricks",
}

CAT_COLORS = {
    "red":    ((240, 35, 115, 255), (235, 30, 105, 255)),
    "green":  ((35, 175, 45, 255),  (25, 165, 35, 255)),
    "orange": ((235, 145, 10, 255), (225, 130, 5, 255)),
}


def main() -> int:
    EN_DIR.mkdir(parents=True, exist_ok=True)
    cnt = 0
    for code, (disp_name, (bio1, bio2), moves) in sorted(STATUS_DATA.items()):
        fn = f"btl_status_{code}.EPA.png"
        src = ORIG_DIR / fn
        if not src.is_file():
            continue
        im = Image.open(src).convert("RGBA")
        arr = np.array(im, dtype=np.uint8)

        # 1. Left Attribute / Attack tabs (exact blue/pink tab boxes with vertical gradients)
        # Blue tab "守護属性": JP top protrudes into transparent y=226..232; blue gradient bar is y=233..246 (yellow line at y=247)
        tarr = np.array(im, dtype=np.uint8)
        tarr[225:233, 78:154] = 0
        bgrad = np.median(arr[233:247, 155:162, :], axis=1).astype(np.uint8)
        tarr[233:247, 78:154] = bgrad[:, None, :]

        # Pink tab "使用属性": JP top protrudes into transparent y=317..322; pink gradient bar is y=323..336 (yellow line at y=337)
        tarr[316:323, 74:154] = 0
        pgrad_tab = np.median(arr[323:337, 155:162, :], axis=1).astype(np.uint8)
        tarr[323:337, 74:154] = pgrad_tab[:, None, :]

        # 2. Green stat panel labels (x=626..703, y=364..514): sample clean semi-transparent green interior at x=621..626!
        ggrad = np.median(arr[364:515, 621:627, :], axis=1).astype(np.uint8)
        tarr[364:515, 626:704] = ggrad[:, None, :]

        # 3. Peach EX Attack box on top-right (if character has EX moves)
        pgrad = np.median(arr[43:332, 621:627, :], axis=1).astype(np.uint8)
        if moves:
            # Replace full text area x=722..1006, y=43..331 seamlessly preserving top/bottom inner bevels & alpha=128 gradient
            tarr[43:332, 722:1006] = pgrad[:, None, :]

        im = Image.fromarray(tarr, "RGBA")

        draw_text_in_box(
            im, (80, 231, 154, 247), "Defense",
            start_size=14, min_size=10, fill=(255, 255, 255, 255),
            stroke_fill=(0, 95, 185, 255), stroke_width=1.0, font_path=CONDENSED, align="left", pad_x=2,
        )
        draw_text_in_box(
            im, (75, 321, 154, 337), "Usable",
            start_size=14, min_size=10, fill=(255, 255, 255, 255),
            stroke_fill=(175, 10, 85, 255), stroke_width=1.0, font_path=CONDENSED, align="left", pad_x=2,
        )

        stat_labels = [
            (366, 390, "Power"),
            (390, 414, "Speed"),
            (414, 438, "Cast Speed"),
            (438, 462, "Defense"),
            (462, 486, "Support"),
            (486, 512, SIXTH_STAT.get(code, "General")),
        ]
        for sy0, sy1, slbl in stat_labels:
            draw_text_in_box(
                im, (624, sy0, 703, sy1), slbl,
                start_size=17, min_size=11, fill=(255, 255, 255, 255),
                stroke_fill=(165, 130, 10, 255), stroke_width=1.6,
                font_path=CONDENSED, align="left", pad_x=2,
            )

        # 4. Big pink-outlined character name above romaji (all 42 JP names sit in x=26..609, y=425..494; green box border at x=611)
        clear_box(im, (16, 420, 610, 498))
        draw_text_in_box(
            im, (22, 424, 594, 496), disp_name,
            start_size=54, min_size=24, fill=(255, 255, 255, 255),
            stroke_fill=(245, 20, 125, 255), stroke_width=3.6,
            font_path=CONDENSED, align="left", pad_x=2,
        )

        # 5. Bottom 2-line character bio (x=16..1000, y=536..610)
        clear_box(im, (14, 536, 1004, 612))
        draw_text_in_box(
            im, (20, 540, 1000, 574), bio1,
            start_size=19, min_size=12, fill=(255, 255, 255, 255),
            stroke_fill=(225, 15, 135, 255), stroke_width=2.0,
            font_path=CONDENSED, align="left", pad_x=2,
        )
        draw_text_in_box(
            im, (20, 574, 1000, 608), bio2,
            start_size=19, min_size=12, fill=(255, 255, 255, 255),
            stroke_fill=(225, 15, 135, 255), stroke_width=2.0,
            font_path=CONDENSED, align="left", pad_x=2,
        )

        # 6. Draw EX Attack entries inside Peach EX box
        if moves:
            # Detect vertical centers of the D-pad icons in x=632..716, y=52..324 from original arr!
            # D-pad icons have dark/gray/magenta/green/yellow pixels distinct from peach background!
            d_patch = arr[52:324, 632:716, :3].astype(int)
            p_ref = pgrad[9:281, None, :3].astype(int)
            diff = np.abs(d_patch - p_ref).max(axis=2)
            d_rows = np.where((diff > 35).sum(axis=1) > 10)[0] + 52
            bands: list[list[int]] = []
            for y in d_rows:
                if not bands or y > bands[-1][1] + 5:
                    bands.append([int(y), int(y)])
                else:
                    bands[-1][1] = int(y)
            bands = [b for b in bands if b[1] - b[0] >= 42]

            # Fallback even spacing if number of detected bands != len(moves)
            n_m = len(moves)
            if len(bands) != n_m:
                total_h = 266
                step = total_h // n_m
                bands = [[54 + i * step, 54 + (i + 1) * step - 4] for i in range(n_m)]

            dummy = ImageDraw.Draw(Image.new("RGBA", (1, 1)))
            for (by0, by1), (cat_txt, cond_pill, mv_name, (d1, d2), ckind) in zip(bands, moves):
                pill_col, name_stroke = CAT_COLORS[ckind]
                bh = by1 - by0
                # Compact layout for 4 moves vs spacious for 1-3 moves
                cat_h = 15 if n_m >= 4 else 17
                name_h = 21 if n_m >= 4 else 25
                desc_h = 14 if n_m >= 4 else 16

                # Top row: category label + optional red condition pill
                ty = by0
                draw_text_in_box(
                    im, (726, ty, 845, ty + cat_h), cat_txt,
                    start_size=13, min_size=9, fill=(255, 255, 255, 255),
                    stroke_fill=pill_col, stroke_width=1.4, font_path=CONDENSED, align="left", pad_x=1,
                )
                if cond_pill:
                    # Red rounded condition badge next to category
                    px0 = 838
                    px1 = 918
                    ImageDraw.Draw(im).rounded_rectangle((px0, ty + 1, px1, ty + cat_h - 1), radius=6, fill=(235, 20, 20, 255))
                    draw_text_in_box(
                        im, (px0 + 2, ty, px1 - 2, ty + cat_h), cond_pill,
                        start_size=11, min_size=8, fill=(255, 255, 255, 255),
                        stroke_fill=None, stroke_width=0.0, font_path=CONDENSED, pad_x=2,
                    )

                # Middle row: EX Attack Name
                ny = ty + cat_h - 1
                draw_text_in_box(
                    im, (726, ny, 1002, ny + name_h), mv_name,
                    start_size=21 if n_m <= 3 else 18, min_size=12,
                    fill=(255, 255, 255, 255), stroke_fill=name_stroke, stroke_width=2.0,
                    font_path=CONDENSED, align="left", pad_x=1,
                )

                # Bottom 2 lines: description
                dy = ny + name_h - 1
                if d1:
                    draw_text_in_box(
                        im, (726, dy, 1002, dy + desc_h), d1,
                        start_size=13 if n_m <= 3 else 12, min_size=9,
                        fill=(35, 20, 25, 255), stroke_fill=(255, 255, 255, 235), stroke_width=1.2,
                        font_path=CONDENSED, align="left", pad_x=1,
                    )
                if d2:
                    draw_text_in_box(
                        im, (726, dy + desc_h - 1, 1002, dy + desc_h * 2 - 1), d2,
                        start_size=13 if n_m <= 3 else 12, min_size=9,
                        fill=(35, 20, 25, 255), stroke_fill=(255, 255, 255, 235), stroke_width=1.2,
                        font_path=CONDENSED, align="left", pad_x=1,
                    )

        im.save(EN_DIR / fn)
        cnt += 1

    print(f"Localized {cnt} character status & EX encyclopedia cards.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
