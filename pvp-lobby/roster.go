package main

// CharacterDef describes one of the 39 playable Starlit Brave Xtream characters
// directly extracted from extendSBX119.dat/chara.bbn (_対戦 and _SB profiles).
type CharacterDef struct {
	ID    int
	Name  string
	Attr  string
	Cost  int
	HP    int
	EP    int
	ATK   int
	VSHex string // CP932 hex of [<Name>_対戦]
	SBHex string // CP932 hex of [<Name>_SB]
}

// SectionHex returns the CP932 hex section name for the selected balance profile.
func (c CharacterDef) SectionHex(profile string) string {
	if profile == "sb" {
		return c.SBHex
	}
	return c.VSHex
}

var AllCharacters = []CharacterDef{
	{ID: 28, Name: "Synn", Attr: "dark", Cost: 3, HP: 2000, EP: 40, ATK: 64, VSHex: "835683935f91ce90ed", SBHex: "835683935f5342"},
	{ID: 29, Name: "Synn (Demon Lord)", Attr: "dark", Cost: 5, HP: 3400, EP: 45, ATK: 104, VSHex: "83568393968289a45f91ce90ed", SBHex: "83568393968289a482505f5342"},
	{ID: 1, Name: "Nanaka", Attr: "fire", Cost: 3, HP: 1800, EP: 15, ATK: 72, VSHex: "83698369834a5f91ce90ed", SBHex: "83698369834a5f5342"},
	{ID: 30, Name: "Nanaka (Demon)", Attr: "fire", Cost: 4, HP: 2500, EP: 40, ATK: 88, VSHex: "83698369834a968291b05f91ce90ed", SBHex: "83698369834a968291b05f534248"},
	{ID: 2, Name: "Lolotte", Attr: "water", Cost: 3, HP: 1300, EP: 40, ATK: 55, VSHex: "838d838d836283675f91ce90ed", SBHex: "838d838d836283675f5342"},
	{ID: 3, Name: "Misa", Attr: "thunder", Cost: 3, HP: 1800, EP: 30, ATK: 58, VSHex: "90b98db95f91ce90ed", SBHex: "90b98db95f5342"},
	{ID: 4, Name: "Ria", Attr: "light", Cost: 3, HP: 2200, EP: 25, ATK: 68, VSHex: "838a83415f91ce90ed", SBHex: "838a83415f5342"},
	{ID: 6, Name: "Sally-chan", Attr: "fire", Cost: 2, HP: 700, EP: 20, ATK: 55, VSHex: "8354838a815b5f91ce90ed", SBHex: "8354838a815b5f5342"},
	{ID: 31, Name: "Eauderourke", Attr: "dark", Cost: 3, HP: 3000, EP: 30, ATK: 90, VSHex: "83498366838d815b834e5f91ce90ed", SBHex: "83498366838d815b834e5f5342"},
	{ID: 32, Name: "Arden", Attr: "fire", Cost: 4, HP: 3300, EP: 0, ATK: 105, VSHex: "8341815b8366834283935f91ce90ed", SBHex: "8341815b8366834283935f5342"},
	{ID: 33, Name: "Pasta", Attr: "thunder", Cost: 2, HP: 1700, EP: 20, ATK: 60, VSHex: "83708358835e5f91ce90ed", SBHex: "83708358835e5f5342"},
	{ID: 34, Name: "Soltia", Attr: "light", Cost: 5, HP: 2300, EP: 50, ATK: 96, VSHex: "835c838b8365834283415f91ce90ed", SBHex: "835c838b8365834283415f5342"},
	{ID: 9, Name: "Melilot", Attr: "dark", Cost: 5, HP: 2100, EP: 90, ATK: 72, VSHex: "8381838a838d836283675f91ce90ed", SBHex: "8381838a838d836283675f5342"},
	{ID: 35, Name: "Bylous", Attr: "dark", Cost: 5, HP: 3500, EP: 40, ATK: 200, VSHex: "836f8343838983585f91ce90ed", SBHex: "836f8343838983585f5342"},
	{ID: 36, Name: "Bylous (Berserk)", Attr: "light", Cost: 8, HP: 7500, EP: 90, ATK: 350, VSHex: "836f834383898358965c91965f91ce90ed", SBHex: "836f834383898358965c91965f5342"},
	{ID: 37, Name: "Paqy Demon", Attr: "dark", Cost: 2, HP: 750, EP: 50, ATK: 28, VSHex: "83708362834c815b5f91ce90ed", SBHex: "83708362834c815b5f5342"},
	{ID: 38, Name: "Demon Mob (Normal)", Attr: "fire", Cost: 1, HP: 600, EP: 30, ATK: 26, VSHex: "836d815b837d838b8c5e968291b05f91ce90ed46", SBHex: "836d815b837d838b8c5e968291b05f534246"},
	{ID: 39, Name: "Demon Mob (Speed)", Attr: "fire", Cost: 1, HP: 250, EP: 20, ATK: 16, VSHex: "83588373815b83688c5e968291b05f91ce90ed46", SBHex: "83588373815b83688c5e968291b05f534246"},
	{ID: 40, Name: "Demon Mob (Power)", Attr: "fire", Cost: 1, HP: 1600, EP: 10, ATK: 38, VSHex: "8370838f815b8c5e968291b05f91ce90ed46", SBHex: "8370838f815b8c5e968291b05f534246"},
	{ID: 41, Name: "Cat Demon (Normal)", Attr: "fire", Cost: 2, HP: 1000, EP: 25, ATK: 40, VSHex: "836d815b837d838b8c5e944c968291b05f91ce90ed46", SBHex: "836d815b837d838b8c5e944c968291b05f534246"},
	{ID: 42, Name: "Cat Demon (Speed)", Attr: "fire", Cost: 2, HP: 450, EP: 15, ATK: 28, VSHex: "83588373815b83688c5e944c968291b05f91ce90ed46", SBHex: "83588373815b83688c5e944c968291b05f534246"},
	{ID: 43, Name: "Cat Demon (Power)", Attr: "fire", Cost: 2, HP: 2200, EP: 5, ATK: 55, VSHex: "8370838f815b8c5e944c968291b05f91ce90ed46", SBHex: "8370838f815b8c5e944c968291b05f534246"},
	{ID: 15, Name: "Feena", Attr: "light", Cost: 4, HP: 1600, EP: 45, ATK: 116, VSHex: "83748342815b83695f91ce90ed", SBHex: "83748342815b83695f5342"},
	{ID: 17, Name: "Yui (Frya Donuts)", Attr: "fire", Cost: 3, HP: 1700, EP: 30, ATK: 64, VSHex: "8c8b88df5f91ce90ed", SBHex: "8c8b88df5f5342"},
	{ID: 19, Name: "Temari (Temarin)", Attr: "water", Cost: 2, HP: 800, EP: 80, ATK: 72, VSHex: "8ee88b665f91ce90ed", SBHex: "8ee88b665f5342"},
	{ID: 21, Name: "Chelsea", Attr: "light", Cost: 4, HP: 2500, EP: 5, ATK: 112, VSHex: "83608346838b8356815b5f91ce90ed", SBHex: "83608346838b8356815b5f5342"},
	{ID: 24, Name: "New Magical Girl Rin", Attr: "dark", Cost: 3, HP: 1450, EP: 45, ATK: 64, VSHex: "82e882f15f91ce90ed", SBHex: "82e882f15f5342"},
	{ID: 5, Name: "Azel", Attr: "light", Cost: 5, HP: 4200, EP: 105, ATK: 140, VSHex: "8341835b838b5f91ce90ed", SBHex: "8341835b838b5f5342"},
	{ID: 13, Name: "Macaron", Attr: "dark", Cost: 4, HP: 1150, EP: 20, ATK: 92, VSHex: "837d834a838d83935f91ce90ed", SBHex: "837d834a838d83935f5342"},
	{ID: 56, Name: "Lullshare", Attr: "god", Cost: 6, HP: 2600, EP: 100, ATK: 103, VSHex: "838b838b835683465f91ce90ed", SBHex: "838b838b835683465f5342"},
	{ID: 57, Name: "Illear", Attr: "god", Cost: 6, HP: 4000, EP: 20, ATK: 145, VSHex: "8343838c83415f91ce90ed", SBHex: "8343838c83415f5342"},
	{ID: 50, Name: "Masaki & Asna", Attr: "light", Cost: 4, HP: 2000, EP: 0, ATK: 10, VSHex: "905e8ef75f91ce90ed", SBHex: "905e8ef75f5342"},
	{ID: 51, Name: "Kururu", Attr: "light", Cost: 4, HP: 1100, EP: 95, ATK: 82, VSHex: "834e838b838b5f91ce90ed", SBHex: "834e838b838b5f5342"},
	{ID: 53, Name: "Chairman", Attr: "dark", Cost: 4, HP: 1300, EP: 70, ATK: 90, VSHex: "88cf88f592b75f91ce90ed", SBHex: "88cf88f592b75f5342"},
	{ID: 55, Name: "Lilian", Attr: "dark", Cost: 4, HP: 1500, EP: 80, ATK: 88, VSHex: "838a838a834183935f91ce90ed", SBHex: "838a838a834183935f5342"},
	{ID: 25, Name: "Sakuyahime", Attr: "god", Cost: 3, HP: 750, EP: 95, ATK: 80, VSHex: "894b836d89d495505f91ce90ed", SBHex: "894b836d89d495505f5342"},
	{ID: 26, Name: "Kayoko", Attr: "dark", Cost: 4, HP: 1000, EP: 10, ATK: 51, VSHex: "89c091e38e715f91ce90ed", SBHex: "89c091e38e715f5342"},
	{ID: 60, Name: "Shel", Attr: "dark", Cost: 4, HP: 3000, EP: 35, ATK: 59, VSHex: "83568347838b5f91ce90ed", SBHex: "83568347838b5f5342"},
	{ID: 27, Name: "Tsubame", Attr: "thunder", Cost: 3, HP: 900, EP: 40, ATK: 46, VSHex: "898d5f91ce90ed", SBHex: "898d5f5342"},
}

func FindCharacterByID(id int) (CharacterDef, bool) {
	for _, c := range AllCharacters {
		if c.ID == id {
			return c, true
		}
	}
	return CharacterDef{}, false
}

var StageNames = []string{
	"Normal Stage (VSCPU01)",
	"Barrier Stage (VSCPU02)",
	"Barrier x2 Stage (VSCPU03)",
	"Re-Crea 2x EX (VSCPU04)",
}

var BGMNames = []string{
	"Starry Crusaders",
	"Meteor Stream",
	"Blazing Strike",
	"Dance With Peeress!!",
	"Fatal Beat Clash",
	"One for all, all for one!!",
	"Chant Of Seraph",
	"Splendid Twister",
	"Turbulence of Majesty",
	"Aerial Rave - PSS Mix",
	"Air Raid - PSS Mix",
	"Assault Fight - PSS Mix",
	"A Grudge Of The Darkness",
	"Shukufuku no Campanella - SB Mix",
	"Lapis Lazuli - SB Mix",
	"Emiya - SB Mix",
	"Try on! - SB Mix",
	"Flyable Heart - SB Mix",
	"Mecha Koi Ranman - SBX Mix",
	"Futarishoku - SBX Mix",
	"I'll try my best!! - PSS Mix",
	"Yumemiboshi boom!boom!",
	"STAR CARNIVAL (inst)",
	"Hoshi no Yuuki",
	"Hoshi no Yuuki (Iyashikei)",
	"Last Fortune",
	"Miracle Milky Way",
	"Mecha Maji SSS! - SBX Mix",
}

var TimePresets = []struct {
	Label string
	Value int
}{
	{"300 Frames (Short)", 0},
	{"500 Frames (Standard)", 1},
	{"999 Frames (Long)", 2},
	{"Infinite (No Time Limit)", 3},
}
