package decks

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Deck represents either a built-in curated deck or a user-saved custom deck.
type Deck struct {
	ID          string   `json:"id"`
	NameDE      string   `json:"name_de"`
	NameEN      string   `json:"name_en"`
	Category    string   `json:"category"`   // "starter", "iconic", "meta", "custom"
	Difficulty  string   `json:"difficulty"` // "anfänger", "normal", "fortgeschritten", "profi"
	DescDE      string   `json:"desc_de"`
	DescEN      string   `json:"desc_en"`
	CoverCardID uint32   `json:"cover_card_id"`
	Main        []uint32 `json:"main"`
	Extra       []uint32 `json:"extra"`
	Side        []uint32 `json:"side"`
	IsCustom    bool     `json:"is_custom"`
}

func repeat(copies int, id uint32) []uint32 {
	out := make([]uint32, copies)
	for i := range out {
		out[i] = id
	}
	return out
}

func buildList(parts ...[]uint32) []uint32 {
	var out []uint32
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// CuratedDecks returns the 20 curated decks (4 Starter, 5 Iconic, 11 Meta).
func CuratedDecks() []Deck {
	return []Deck{
		// ==================== ANFÄNGER / STARTER ====================
		{
			ID:          "starter-classic",
			NameDE:      "Klassik-Starter",
			NameEN:      "Classic Starter",
			Category:    "starter",
			Difficulty:  "anfänger",
			DescDE:      "Perfekt zum Wiedereinstieg: Starke Stufe-4-Monster, Tributbeschwörungen und klassische Zauber & Fallen ohne Extra-Deck-Komplexität.",
			DescEN:      "Ideal for returning players: solid Level 4 beatsticks, Tribute Summons, and classic Spells & Traps with zero Extra Deck complexity.",
			CoverCardID: 43096270,
			Main: buildList(
				repeat(3, 43096270), // Alexandrite Dragon
				repeat(3, 11091375), // Luster Dragon
				repeat(3, 69247929), // Gene-Warped Warwolf
				repeat(3, 97590747), // La Jinn
				repeat(3, 91152256), // Celtic Guardian
				repeat(3, 70781052), // Summoned Skull
				repeat(2, 89631139), // Blue-Eyes White Dragon
				repeat(2, 74677422), // Red-Eyes Black Dragon
				repeat(2, 12580477), // Raigeki
				repeat(2, 53129443), // Dark Hole
				repeat(2, 83764718), // Monster Reborn
				repeat(3, 5318639),  // Mystical Space Typhoon
				repeat(3, 14087893), // Book of Moon
				repeat(1, 18144506), // Harpie's Feather Duster
				repeat(3, 44095762), // Mirror Force
				repeat(2, 41420027), // Solemn Judgment
			),
			Extra: []uint32{},
		},
		{
			ID:          "starter-synchro",
			NameDE:      "Synchro-Starter",
			NameEN:      "Synchro Starter",
			Category:    "starter",
			Difficulty:  "anfänger",
			DescDE:      "Lerne Empfänger (Tuner) + Nicht-Empfänger zu kombinieren, um mächtige Synchro-Monster wie Sternenstaubdrache zu beschwören.",
			DescEN:      "Learn how to combine Tuners + non-Tuners to Synchro Summon iconic bosses like Stardust Dragon and Black Rose Dragon.",
			CoverCardID: 44508094,
			Main: buildList(
				repeat(3, 63977008), // Junk Synchron
				repeat(3, 53855409), // Doppelwarrior
				repeat(3, 11069680), // Junk Converter
				repeat(3, 25259669), // Goblindbergh
				repeat(3, 43096270), // Alexandrite Dragon
				repeat(2, 97268402), // Effect Veiler
				repeat(2, 14558127), // Ash Blossom
				repeat(3, 96363153), // Tuning
				repeat(1, 32807846), // ROTA
				repeat(1, 81439173), // Foolish Burial
				repeat(2, 83764718), // Monster Reborn
				repeat(2, 12580477), // Raigeki
				repeat(3, 5318639),  // MST
				repeat(3, 14087893), // Book of Moon
				repeat(3, 10045474), // Infinite Impermanence
				repeat(3, 44095762), // Mirror Force
			),
			Extra: buildList(
				repeat(3, 44508094), // Stardust Dragon
				repeat(3, 60800381), // Junk Warrior
				repeat(2, 73580471), // Black Rose Dragon
				repeat(2, 84815190), // Baronne de Fleur
			),
		},
		{
			ID:          "starter-xyz",
			NameDE:      "Xyz-Starter",
			NameEN:      "Xyz Starter",
			Category:    "starter",
			Difficulty:  "anfänger",
			DescDE:      "Lege zwei Stufe-4-Monster übereinander, um Nummer 39: Utopia, Castel und Bagooska per Xyz-Beschwörung zu rufen.",
			DescEN:      "Overlay two Level 4 monsters to Xyz Summon Number 39: Utopia, Castel, and Bagooska.",
			CoverCardID: 84013237,
			Main: buildList(
				repeat(3, 25259669), // Goblindbergh
				repeat(3, 18063928), // Tin Goldfish
				repeat(3, 94656263), // Kagetokage
				repeat(3, 423585),   // Summoner Monk
				repeat(3, 43096270), // Alexandrite Dragon
				repeat(3, 69247929), // Gene-Warped Warwolf
				repeat(2, 14558127), // Ash Blossom
				repeat(1, 32807846), // ROTA
				repeat(2, 83764718), // Monster Reborn
				repeat(2, 12580477), // Raigeki
				repeat(3, 5318639),  // MST
				repeat(3, 14087893), // Book of Moon
				repeat(2, 24224830), // Called by the Grave
				repeat(1, 18144506), // Harpie's Feather Duster
				repeat(3, 10045474), // Infinite Impermanence
				repeat(3, 44095762), // Mirror Force
			),
			Extra: buildList(
				repeat(3, 84013237), // Number 39: Utopia
				repeat(2, 56832966), // Utopia the Lightning
				repeat(2, 82633039), // Castel
				repeat(2, 90590303), // Bagooska
				repeat(2, 21044178), // Abyss Dweller
			),
		},
		{
			ID:          "starter-link",
			NameDE:      "Link-Starter",
			NameEN:      "Link Starter",
			Category:    "starter",
			Difficulty:  "normal",
			DescDE:      "Lerne Extra-Monsterzonen, Link-Pfeile und Link-Climbing bis zu Dekodier-Sprecher und Zugangscode-Sprecher.",
			DescEN:      "Learn Extra Monster Zones, Link Arrows, and Link Climbing up to Decode Talker and Accesscode Talker.",
			CoverCardID: 1861629,
			Main: buildList(
				repeat(3, 21830679), // Clock Wyvern
				repeat(3, 63528891), // Backup Secretary
				repeat(3, 8567955),  // Balancer Lord
				repeat(3, 25259669), // Goblindbergh
				repeat(3, 18063928), // Tin Goldfish
				repeat(3, 14558127), // Ash Blossom
				repeat(2, 97268402), // Effect Veiler
				repeat(3, 57160136), // Cynet Mining
				repeat(2, 83764718), // Monster Reborn
				repeat(2, 12580477), // Raigeki
				repeat(3, 5318639),  // MST
				repeat(2, 24224830), // Called by the Grave
				repeat(2, 14087893), // Book of Moon
				repeat(3, 10045474), // Infinite Impermanence
				repeat(3, 41420027), // Solemn Judgment
			),
			Extra: buildList(
				repeat(2, 41999284), // Linkuriboh
				repeat(2, 98978921), // Link Spider
				repeat(2, 88093706), // Update Jammer
				repeat(2, 65741786), // I:P Masquerena
				repeat(2, 2857636),  // Knightmare Phoenix
				repeat(1, 38342335), // Knightmare Unicorn
				repeat(2, 1861629),  // Decode Talker
				repeat(1, 46947713), // Transcode Talker
				repeat(1, 86066372), // Accesscode Talker
			),
		},

		// ==================== KULT & FAN-FAVORITEN ====================
		{
			ID:          "iconic-blue-eyes",
			NameDE:      "Blauäugig Klassik",
			NameEN:      "Blue-Eyes Classic",
			Category:    "iconic",
			Difficulty:  "normal",
			DescDE:      "Seto Kaibas legendäres Drachen-Deck: Alternativer Drache, Weiser, Weißer Stein, Chaos-MAX-Ritual und Geisterdrache-Synchros.",
			DescEN:      "Seto Kaiba's legendary dragon deck: Alternative White Dragon, Sage, White Stone, Chaos MAX Ritual, and Spirit Dragon Synchros.",
			CoverCardID: 89631139,
			Main: buildList(
				repeat(3, 89631139), // Blue-Eyes White Dragon
				repeat(3, 38517737), // Blue-Eyes Alternative White Dragon
				repeat(3, 8240199),  // Sage with Eyes of Blue
				repeat(3, 71039903), // The White Stone of Ancients
				repeat(2, 45467446), // Dragon Spirit of White
				repeat(2, 55410871), // Blue-Eyes Chaos MAX Dragon
				repeat(2, 14558127), // Ash Blossom
				repeat(2, 97268402), // Effect Veiler
				repeat(3, 48800175), // Melody of Awakening Dragon
				repeat(3, 38120068), // Trade-In
				repeat(3, 6853254),  // Return of the Dragon Lords
				repeat(2, 21082832), // Chaos Form
				repeat(1, 81439173), // Foolish Burial
				repeat(1, 83764718), // Monster Reborn
				repeat(2, 24224830), // Called by the Grave
				repeat(1, 18144506), // Harpie's Feather Duster
				repeat(2, 10045474), // Infinite Impermanence
				repeat(2, 41420027), // Solemn Judgment
			),
			Extra: buildList(
				repeat(3, 59822133), // Blue-Eyes Spirit Dragon
				repeat(2, 40908371), // Azure-Eyes Silver Dragon
				repeat(2, 2129638),  // Blue-Eyes Twin Burst Dragon
				repeat(2, 41999284), // Linkuriboh
				repeat(1, 2857636),  // Knightmare Phoenix
				repeat(1, 38342335), // Knightmare Unicorn
			),
		},
		{
			ID:          "iconic-dark-magician",
			NameDE:      "Dunkler Magier",
			NameEN:      "Dark Magician",
			Category:    "iconic",
			Difficulty:  "normal",
			DescDE:      "Yugis Signatur-Deck: Dunkler Magischer Kreis, Ewige Seele, Seelen der Magier, Timaeus der vereinte Drache, Die Dunklen Magier & Rotäugiger dunkler Dragoner.",
			DescEN:      "Yugi's signature Spellcaster control deck: Dark Magical Circle, Eternal Soul, Magicians' Souls, Timaeus the United Dragon, The Dark Magicians & Red-Eyes Dark Dragoon.",
			CoverCardID: 46986414,
			Main: buildList(
				repeat(3, 46986414), // Dark Magician
				repeat(3, 7084129),  // Magician's Rod
				repeat(3, 97631303), // Magicians' Souls
				repeat(3, 30603688), // Apprentice Illusion Magician
				repeat(2, 12266229), // Illusion of Chaos
				repeat(1, 38033121), // Dark Magician Girl
				repeat(2, 14558127), // Ash Blossom
				repeat(3, 47222536), // Dark Magical Circle
				repeat(3, 23020408), // Soul Servant
				repeat(2, 95477924), // Magician's Salvation
				repeat(2, 3078380),  // Timaeus the United Dragon
				repeat(2, 24224830), // Called by the Grave
				repeat(1, 83764718), // Monster Reborn
				repeat(1, 18144506), // Harpie's Feather Duster
				repeat(3, 48680970), // Eternal Soul
				repeat(3, 10045474), // Infinite Impermanence
				repeat(3, 41420027), // Solemn Judgment
			),
			Extra: buildList(
				repeat(3, 50237654), // The Dark Magicians
				repeat(2, 96471335), // Ebon Illusion Magician
				repeat(1, 37818794), // Red-Eyes Dark Dragoon
				repeat(2, 41999284), // Linkuriboh
				repeat(1, 2857636),  // Knightmare Phoenix
				repeat(1, 86066372), // Accesscode Talker
			),
		},
		{
			ID:          "iconic-cyber-dragon",
			NameDE:      "Cyber Drache",
			NameEN:      "Cyber Dragon",
			Category:    "iconic",
			Difficulty:  "normal",
			DescDE:      "Explosive Maschinen-Fusionen & Xyz: Cyber Drache Unendlichkeit zur Kontrolle und Chimeratech-Amoklaufdrache für schnelle OTKs.",
			DescEN:      "Explosive Machine Fusions & Xyz: Cyber Dragon Infinity for negates and Chimeratech Rampage Dragon for rapid OTKs.",
			CoverCardID: 70095154,
			Main: buildList(
				repeat(3, 70095154), // Cyber Dragon
				repeat(3, 23893227), // Cyber Dragon Core
				repeat(3, 56364287), // Cyber Dragon Herz
				repeat(2, 1142880),  // Cyber Dragon Nachster
				repeat(3, 46659709), // Galaxy Soldier
				repeat(3, 14558127), // Ash Blossom
				repeat(2, 27204311), // Nibiru
				repeat(3, 60600126), // Cyber Emergency
				repeat(2, 86686671), // Cyber Repair Plant
				repeat(3, 63995093), // Machine Duplication
				repeat(2, 37630732), // Power Bond
				repeat(2, 3659803),  // Overload Fusion
				repeat(2, 55704856), // Cyberload Fusion
				repeat(2, 12580477), // Raigeki
				repeat(1, 18144506), // Harpie's Feather Duster
				repeat(1, 83764718), // Monster Reborn
				repeat(3, 10045474), // Infinite Impermanence
			),
			Extra: buildList(
				repeat(2, 58069384), // Cyber Dragon Nova
				repeat(2, 10443957), // Cyber Dragon Infinity
				repeat(2, 84058253), // Chimeratech Rampage Dragon
				repeat(2, 46724542), // Cyber Dragon Sieger
				repeat(2, 1546123),  // Cyber End Dragon
				repeat(1, 2857636),  // Knightmare Phoenix
			),
		},
		{
			ID:          "iconic-hero",
			NameDE:      "Elementar-HELD",
			NameEN:      "Elemental HERO",
			Category:    "iconic",
			Difficulty:  "fortgeschritten",
			DescDE:      "Jadens Helden-Kombo-Deck: Stratos, Schattennebel, Faris, Maskenwechsel für Dunkles Gesetz und Sonnenaufgang.",
			DescEN:      "Jaden's HERO combo deck: Stratos, Shadow Mist, Faris, Mask Change into Dark Law, and Elemental HERO Sunrise.",
			CoverCardID: 40044918,
			Main: buildList(
				repeat(3, 40044918), // Stratos
				repeat(2, 50720316), // Shadow Mist
				repeat(2, 59392529), // Liquid Soldier
				repeat(1, 14124483), // Honest Neos
				repeat(3, 18094166), // Vision HERO Faris
				repeat(2, 22865492), // Vision HERO Increase
				repeat(2, 27780618), // Vision HERO Vyon
				repeat(2, 9411399),  // Destiny HERO Malicious
				repeat(3, 14558127), // Ash Blossom
				repeat(3, 8949584),  // A Hero Lives
				repeat(3, 213326),   // E - Emergency Call
				repeat(3, 21143940), // Mask Change
				repeat(2, 45906428), // Miracle Fusion
				repeat(2, 24094653), // Polymerization
				repeat(1, 32807846), // ROTA
				repeat(1, 81439173), // Foolish Burial
				repeat(2, 24224830), // Called by the Grave
				repeat(3, 10045474), // Infinite Impermanence
			),
			Extra: buildList(
				repeat(3, 58481572), // Masked HERO Dark Law
				repeat(2, 22908820), // Elemental HERO Sunrise
				repeat(2, 40854197), // Elemental HERO Absolute Zero
				repeat(2, 58004362), // Xtra HERO Cross Crusader
			),
		},
		{
			ID:          "iconic-red-eyes",
			NameDE:      "Rotäugiger Drache",
			NameEN:      "Red-Eyes Dragon",
			Category:    "iconic",
			Difficulty:  "normal",
			DescDE:      "Joeys Kult-Drachen: Rotäugige Fusion, Rotäugiger dunkler Dragoner, Finsterer Metalldrache, Flare-Metalldrache (Burn-Schaden!) & Nummer 11: Großes Auge.",
			DescEN:      "Joey's iconic dragons: Red-Eyes Fusion, Red-Eyes Dark Dragoon, Darkness Metal Dragon, Flare Metal Dragon burn pressure & Number 11: Big Eye.",
			CoverCardID: 74677422,
			Main: buildList(
				repeat(3, 74677422), // Red-Eyes Black Dragon
				repeat(3, 93969023), // Black Metal Dragon
				repeat(2, 88264978), // Red-Eyes Darkness Metal Dragon
				repeat(3, 58257569), // Red-Eyes Baby Dragon
				repeat(3, 66574418), // Black Stone of Legend
				repeat(2, 46986414), // Dark Magician (for Dragoon)
				repeat(2, 14558127), // Ash Blossom
				repeat(3, 92353449), // Red-Eyes Insight
				repeat(3, 6172122),  // Red-Eyes Fusion
				repeat(3, 32566831), // Cards of the Red Stone
				repeat(3, 6853254),  // Return of the Dragon Lords
				repeat(1, 83764718), // Monster Reborn
				repeat(1, 81439173), // Foolish Burial
				repeat(3, 57135971), // Red-Eyes Fang with Chain
				repeat(3, 39387565), // Return of the Red-Eyes
				repeat(2, 10045474), // Infinite Impermanence
			),
			Extra: buildList(
				repeat(2, 80117527), // Number 11: Big Eye
				repeat(2, 24361622), // Hieratic Seal of the Heavenly Spheres
				repeat(2, 44405066), // Red-Eyes Flare Metal Dragon
				repeat(2, 37818794), // Red-Eyes Dark Dragoon
				repeat(2, 41999284), // Linkuriboh
			),
		},
		{
			ID:          "iconic-toon-kingdom",
			NameDE:      "Toon-Königreich",
			NameEN:      "Toon Kingdom",
			Category:    "iconic",
			Difficulty:  "normal",
			DescDE:      "Klassisches TCG Toon-Königreich-Deck: Toon-Schwarz Glänzender Soldat, Toon-Dunkler Magier, Rotäugiger Toon-Drache, Comic-Hand, Toon-Schrecken & Rang-7-Xyz.",
			DescEN:      "Classic TCG Toon Kingdom deck: Toon Black Luster Soldier, Toon Dark Magician, Red-Eyes Toon Dragon, Comic Hand, Toon Terror & Rank 7 Xyz toolbox.",
			CoverCardID: 28711704,
			Main: buildList(
				repeat(3, 28711704), // Toon Black Luster Soldier
				repeat(3, 21296502), // Toon Dark Magician
				repeat(3, 64116319), // Toon Harpie Lady
				repeat(2, 31733941), // Red-Eyes Toon Dragon
				repeat(3, 66574418), // The Black Stone of Legend
				repeat(3, 14558127), // Ash Blossom & Joyous Spring
				repeat(2, 97526666), // Planet Pathfinder
				repeat(3, 91500017), // Toon Bookmark
				repeat(3, 89997728), // Toon Table of Contents
				repeat(3, 43175858), // Toon Kingdom
				repeat(3, 27699122), // Toon Page-Flip
				repeat(2, 33453260), // Comic Hand
				repeat(1, 1845204),  // Instant Fusion
				repeat(1, 73628505), // Terraforming
				repeat(1, 24224830), // Called by the Grave
				repeat(1, 5832914),  // Toon Briefcase
				repeat(3, 53094821), // Toon Terror
			),
			Extra: buildList(
				repeat(1, 63519819), // Thousand-Eyes Restrict
				repeat(3, 44405066), // Red-Eyes Flare Metal Dragon
				repeat(1, 22110647), // Mecha Phantom Beast Dracossack
				repeat(3, 80117527), // Number 11: Big Eye
				repeat(1, 86066372), // Accesscode Talker
				repeat(1, 49202162), // Black Luster Soldier - Soldier of Chaos
				repeat(1, 29301450), // S:P Little Knight
				repeat(1, 94259633), // Relinquished Anima
				repeat(3, 60303245), // Salamangreat Almiraj
			),
			Side: buildList(
				repeat(1, 88032456), // Mimicat
			),
		},

		// ==================== COMPETITIVE META ====================
		{
			ID:          "meta-toon-ycs2026",
			NameDE:      "Toon Meta",
			NameEN:      "Toon Meta",
			Category:    "meta",
			Difficulty:  "profi",
			DescDE:      "Aktuelle Turnierliste von Giuseppe Mincione: Perfekte Toon-Welt, Lustiges finsteres Kaninchen, Animimikatze, Regenbogenbrücke Bifröst, Blauäugiger ultimativer Toon-Drache, Unterweltlerschmied & Dominus-Impuls.",
			DescEN:      "Competitive Toon list by Giuseppe Mincione: Perfect Toon World, Funny Dark Rabbit, Comic Cat, Rainbow Bridge Bifrost, Blue-Eyes Toon Ultimate Dragon, Fiendsmith & Dominus Impulse.",
			CoverCardID: 71808988,
			Main: []uint32{
				45536531, 45536531, 45536531, // Lustiges finsteres Kaninchen
				72921536, 72921536, 72921536, // Animimikatze
				8915275,                      // Böse Box
				53183600,                     // Blauäugiger Toon-Drache
				34314989, 34314989,           // Dunkeläugiger gesichtsloser Illusionist
				14558127, 14558127, 14558127, // Aschenblüte & Freudiger Frühling
				59438930, 59438930, 59438930, // Geisteroger und Schneehase
				97268402, 97268402, 97268402, // Effektverschleierin
				94145021,                     // Kauz & Schlossvogel
				7293697, 7293697, 7293697,    // Perfekte Toon-Welt
				91500017,                     // Toon-Lesezeichen
				89997728,                     // Toon-Inhaltsverzeichnis
				32236916, 32236916, 32236916, // Regenbogenbrücke Bifröst
				73628505,                     // Landformen
				84211599,                     // Topf des Wohlstands
				34298391,                     // Gedankenlesen
				53094821,                     // Toon-Schrecken
				40366667, 40366667, 40366667, // Dominus-Impuls
				14883228, 14883228, 14883228, // Taifun
				10045474, 10045474,           // Unendliche Unbeständigkeit
			},
			Extra: []uint32{
				71808988, // Blauäugiger ultimativer Toon-Drache
				93860227, // Nekrorüst-Prinzessin
				69601012, // Berfomet der mythische König der Phantomungeheuer
				82135803, // Desirae des Unterweltlerschmieds
				22850702, // Chaosengel
				93483212, // Odin, Vater der Asen
				60465049, // Psi-Endbestrafer
				46772449, // Übelschar-Exzitonenritter
				6983839,  // Tornadodrache
				90091224, // Finsterer Rebellions-Xyz-Drache, vier himmlische Drachen
				91279700, // Übelschar-Ophion
				2463794,  // Requiem des Unterweltlerschmieds
				49867899, // Sequenz des Unterweltlerschmieds
				29301450, // S:P Kleine Ritterin
				4731783,  // A Bao A Qu, der lichtlose Schatten
			},
			Side: []uint32{
				60764609, 60764609,
				97651498,
				98567237, 98567237,
				53765052,
				78783557, 78783557, 78783557,
				42141493, 42141493,
				84192580, 84192580,
				67750322, 67750322,
			},
		},
		{
			ID:          "meta-angelechy-2026",
			NameDE:      "Engelechy Schach",
			NameEN:      "Angelechy Chess",
			Category:    "meta",
			Difficulty:  "profi",
			DescDE:      "Aktuelle 2026er Schach-Synchro-Turnierliste: Beschwört Engelechy-Synchros direkt aus dem Extra Deck & legt sie als Permanente Zauber in die S/T-Zone (Eröffnung auf e4, Bastion, Shatranga, Schlossvogt, Dominus-Fallen).",
			DescEN:      "Modern 2026 Chess-Synchro Meta list: cheats Angelechy Synchros from the Extra Deck & places them in the S/T Zone as Continuous Spells (Opening to e4, Bastion, Shatranga, Castellan, Dominus Traps).",
			CoverCardID: 42410161, // Engelechy Shatranga
			Main: []uint32{
				97268402, 97268402,           // Effektverschleierin
				94145021,                     // Kauz & Schlossvogel
				59438930, 59438930, 59438930, // Geisteroger und Schneehase
				14558127, 14558127, 14558127, // Aschenblüte & Freudiger Frühling
				73628505,                     // Landformen
				35261759, 35261759,           // Topf der Begierden
				35726888, 35726888, 35726888, // Törichte Begräbnisbeigaben
				101402093,                    // Brillanter Engelechy-Zug (off: 59062857)
				101402094, 101402094, 101402094, // Engelechy-Widerstand (off: 86457955)
				101402092, 101402092, 101402092, // Engelechy-Strategiebewertung (off: 13068112)
				17782288, 17782288, 17782288, // Engelechy-Problem
				101402095,                    // Engelechy-Endspiel-Problem (off: 12845564)
				54171327,                     // Engelechy-Störung
				80565021, 80565021, 80565021, // Engelechy-Eröffnung auf e4
				14883228, 14883228,           // Taifun
				97045737, 97045737, 97045737, // Dominus-Säuberung
				40366667, 40366667, 40366667, // Dominus-Impuls
				101402096, 101402096,         // Engelechy-Verdikt (off: 48340269)
			},
			Extra: []uint32{
				81797573, 81797573,   // Engelechy Rekrutiert
				55393975, 55393975,   // Engelechy Destrier
				101402090, 101402090, // Engelechy Schlossvogt (off: 50284408)
				28904860, 28904860,   // Engelechy Bastion
				31114334,             // Angriffs-Schwarzflügel - Kusanagi der nahende Sturm
				63101468,             // Meisterfeuer Hyperion
				22850702,             // Chaosengel
				42410161, 42410161,   // Engelechy Shatranga
				101402091,            // Engelechy Seneschal (off: 86673403)
				15982593,             // Centur-Ion Legatia
			},
			Side: []uint32{
				42141493, 42141493, 42141493, // Mulreizendes Fuwalos
				78783557, 78783557,           // Veidos der Eruptionsdrache der Auslöschung
				27204311, 27204311,           // Nibiru, das Urwesen
				2729965, 2729965,             // He, Weltraum-Trunade!
				8267140, 8267140, 8267140,    // Kosmoszyklon
				14883228,                     // Taifun
				6325660, 6325660,             // Dominus-Funke
			},
		},
		{
			ID:          "meta-radiant-typhoon",
			NameDE:      "Glanztaifun",
			NameEN:      "Radiant Typhoon",
			Category:    "meta",
			Difficulty:  "fortgeschritten",
			DescDE:      "Schnellzauber-Kontrolldeck rund um Mystischer Raum-Taifun: Glanztaifun Eldam, Krosea, Swen, Varuroon, Verbotene Krone & Wind-Toolbox.",
			DescEN:      "Quick-Play Spell control built around Mystical Space Typhoon: Radiant Typhoon Eldam, Krosea, Swen, Varuroon, Forbidden Crown & WIND toolbox.",
			CoverCardID: 39341885,
			Main: buildList(
				repeat(3, 54143349), // Glanztaifun Eldam
				repeat(3, 16922142), // Glanztaifun Krosea
				repeat(3, 80538047), // Glanztaifun Swen
				repeat(1, 85315450), // Glanztaifun Fonix, die große Flamme
				repeat(1, 27755794), // Glanztaifun Meghala
				repeat(1, 53927851), // Glanztaifun Varuroon, der pulsierende Strudel
				repeat(1, 34242278), // Edler Ritter-Schildträger
				repeat(3, 14558127), // Aschenblüte & Freudiger Frühling
				repeat(3, 42141493), // Mulreizendes Fuwalos
				repeat(3, 12197223), // Shiina, Zwillingsstürme des himmlischen Donners
				repeat(3, 5318639),  // Mystischer Raum-Taifun
				repeat(3, 25940932), // Glanztaifun-Aufstieg
				repeat(3, 20508881), // Glanztaifun-Vision
				repeat(2, 94103142), // Glanztaifun-Manifestation
				repeat(1, 67115133), // Glanztaifun-Gesang
				repeat(3, 98829635), // Verbotene Krone
				repeat(2, 49238328), // Topf der Extravaganz
				repeat(1, 53813120), // Glanztaifun-Auftrag
			),
			Extra: buildList(
				repeat(1, 73104892), // Ahornmädchen
				repeat(2, 71068247), // Totemvogel
				repeat(2, 95113856), // Phantomfestung Enterblathnir
				repeat(1, 93039339), // Super-Sternenschlächter TY-PHON - Himmelskrise
				repeat(3, 39341885), // Glanztaifun Varuroon, das Marine-Eidolon
				repeat(1, 94259633), // Aufgegebene Seele
				repeat(2, 90512490), // Großfliege
				repeat(1, 29301450), // S:P Kleine Ritterin
				repeat(1, 30674956), // Wynn, die Windverzaubererin in grün
				repeat(1, 49105782), // Hraesvelgr, der verzweifelte Schicksalsadler
			),
			Side: buildList(
				repeat(2, 27755794), // Glanztaifun Meghala
				repeat(3, 59438930), // Geisteroger und Schneehase
				repeat(3, 24203749), // Der große ritterliche Bandit
				repeat(1, 33854624), // Abgeheuerlicher Magnamhut
				repeat(1, 94145021), // Kauz & Schlossvogel
				repeat(1, 94103142), // Glanztaifun-Manifestation
				repeat(3, 98476659), // Topf der Faulheit
				repeat(1, 49238328), // Topf der Extravaganz
			),
		},
		{
			ID:          "meta-mitsurugi",
			NameDE:      "Mitsurugi",
			NameEN:      "Mitsurugi",
			Category:    "meta",
			Difficulty:  "fortgeschritten",
			DescDE:      "Japanisch-mythologisches Ritual-Kontrolldeck: Ame no Murakumo & Habakiri no Mitsurugi, Mitsurugi-Ritual, Superpolymerisation & Dominus-Impuls.",
			DescEN:      "Japanese-mythology Ritual control: Ame no Murakumo & Habakiri no Mitsurugi, Mitsurugi Ritual, Super Polymerization & Dominus Impulse.",
			CoverCardID: 19899073,
			Main: buildList(
				repeat(3, 19899073), // Ame no Murakumo no Mitsurugi
				repeat(1, 13332685), // Ame no Habakiri no Mitsurugi
				repeat(1, 55397172), // Futsu no Mitama no Mitsurugi
				repeat(3, 40543231), // Mitsurugi no Mikoto, Aramasa
				repeat(1, 82782870), // Mitsurugi no Mikoto, Kusanagi
				repeat(1, 18176525), // Mitsurugi no Mikoto, Saji
				repeat(3, 14558127), // Aschenblüte & Freudiger Frühling
				repeat(3, 42141493), // Mulreizendes Fuwalos
				repeat(1, 91800273), // Dimensionsverschieber
				repeat(3, 45171524), // Mitsurugi-Gebete
				repeat(3, 81560239), // Mitsurugi-Ritual
				repeat(1, 49721684), // Mitsurugi-Spiegel
				repeat(3, 13048472), // Vor-Vorbereitung der Riten
				repeat(3, 48130397), // Superpolymerisation
				repeat(2, 24461358), // Zerrissene Aufzeichnungen der Riten
				repeat(2, 30271097), // Der Gefallene und die Tugendhafte
				repeat(1, 24224830), // Vom Grab gerufen
				repeat(1, 84211599), // Topf des Wohlstands
				repeat(1, 17954937), // Mitsurugi-Großreinigung
				repeat(3, 40366667), // Dominus-Impuls
			),
			Extra: buildList(
				repeat(1, 54757758), // Schlammdrache des Sumpfes
				repeat(1, 96334243), // Seemonster des Theseus
				repeat(1, 11765832), // Garura, Flügel des nachklingenden Lebens
				repeat(1, 87746184), // Albion der markierte Drache
				repeat(1, 76666602), // Der Drache, der das Dogma verschlingt
				repeat(1, 78397661), // Ecclesia und der dunkle Drache
				repeat(1, 66011101), // Nummer 60: Dugares der Zeitlose
				repeat(1, 46772449), // Übelschar-Exzitonenritter
				repeat(1, 90590303), // Nummer 41: Bagooska
				repeat(1, 6983839),  // Tornadodrache
				repeat(1, 5088741),  // Kodier-Entzünder
				repeat(1, 90448279), // Göttliches Arsenal AA-ZEUS
				repeat(1, 29301450), // S:P Kleine Ritterin
				repeat(1, 8264361),  // Dharc, der finstere Zauberer in düster
				repeat(1, 73898890), // Deina Mondo
			),
			Side: buildList(
				repeat(1, 76948970), // Mitsurugi no Miko, Wousu
				repeat(2, 94145021), // Kauz & Schlossvogel
				repeat(3, 81674782), // Dimensionsriss
				repeat(3, 98476659), // Topf der Faulheit
				repeat(2, 14532163), // Blitzsturm
				repeat(1, 18144506), // Harpyien-Flederwisch
				repeat(1, 25311006), // Talent der drei Taktiken
				repeat(1, 6325660),  // Dominus-Funke
				repeat(1, 41420027), // Feierliches Urteil
			),
		},
		{
			ID:          "meta-kewl-tune",
			NameDE:      "Kewl-Empfang",
			NameEN:      "Kewl Tune",
			Category:    "meta",
			Difficulty:  "profi",
			DescDE:      "DJ- & Empfänger-Synchro-Deck: Kewl-Empfang Einsatz, Mix, Plat, Drehregler, Trackschreiber, Remix & RS mit massivem Handfallen-Lineup.",
			DescEN:      "DJ Tuner-Synchro powerhouse: Kewl Tune Cue, Mix, Reco, Rotary, Track Maker, Remix & RS backed by a deep handtrap suite.",
			CoverCardID: 15665977,
			Main: buildList(
				repeat(3, 16387555), // Kewl-Empfang Einsatz
				repeat(3, 16509007), // Kewl-Empfang Mix
				repeat(3, 89392810), // Kewl-Empfang Plat
				repeat(3, 17209452), // Kewl-Empfang Drehregler
				repeat(1, 43904702), // Kewl-Empfang Übersteuer
				repeat(3, 14558127), // Aschenblüte & Freudiger Frühling
				repeat(3, 97268402), // Effektverschleierin
				repeat(3, 73642296), // Geistermädchen & Spukhaus
				repeat(3, 42141493), // Mulreizendes Fuwalos
				repeat(2, 94145021), // Kauz & Schlossvogel
				repeat(2, 59438930), // Geisteroger und Schneehase
				repeat(1, 70088809), // Fydraulis Harmonia
				repeat(3, 78058681), // Kewl-Empfang-Synchro
				repeat(1, 14442329), // JJ „Kewl-Empfang“
				repeat(3, 99243014), // Synchro-Überholen
				repeat(1, 24224830), // Vom Grab gerufen
				repeat(2, 10045474), // Unendliche Unbeständigkeit
			),
			Extra: buildList(
				repeat(2, 42781164), // Kewl-Empfang Trackschreiber
				repeat(2, 88170262), // Kewl-Empfang Remix
				repeat(2, 15665977), // Kewl-Empfang RS
				repeat(1, 39576656), // Kewl-Empfang Knistern
				repeat(1, 41069676), // Kewl-Empfang Lautheitskrieg
				repeat(1, 65961304), // Kewl-Empfang B2B
				repeat(1, 93125329), // Goldenes Wolkenungeheuer - Malong
				repeat(1, 50793215), // Tiefsee-Primadonna
				repeat(1, 98506199), // Windpegasus @Ignister
				repeat(1, 4891376),  // Zalen der gefesselte Drache
				repeat(1, 821049),   // Visas Amritara
				repeat(1, 93039339), // Super-Sternenschlächter TY-PHON - Himmelskrise
			),
			Side: buildList(
				repeat(2, 87126721), // Mulreizendes Miauls
				repeat(2, 84192580), // Mulreizende Purulia
				repeat(2, 74203495), // PSI-Hüllenpanzer Delta
				repeat(1, 38814750), // PSI-Hüllenpanzer Gamma
				repeat(1, 49036338), // PSI-Hüllentreiber
				repeat(2, 14532163), // Blitzsturm
				repeat(1, 65681983), // Auslöschungsinformant
				repeat(1, 18144506), // Harpyien-Flederwisch
				repeat(1, 18158393), // Mannadium-Umdeutung
				repeat(1, 41420027), // Feierliches Urteil
				repeat(1, 84749824), // Ernste Warnung
			),
		},
		{
			ID:          "meta-elfnote-ars-magna",
			NameDE:      "Elfnote Ars Magna",
			NameEN:      "Elfnote Ars Magna",
			Category:    "meta",
			Difficulty:  "profi",
			DescDE:      "Turnierliste von Julián Jiménez: Kombiniert die Elfnote-Synchro-Engine (Lucina, Regina, Seraphim Strelitzia) mit Medius der Reine, Machtpatron & Ars Magna.",
			DescEN:      "Competitive list by Julián Jiménez: combines the Elfnote Synchro engine (Lucina, Regina, Seraphim Strelitzia) with Medius the Pure, Power Patron & Ars Magna.",
			CoverCardID: 42302563,
			Main: []uint32{
				13597785, 13597785, 13597785, // Elfnote Lucina
				56651978, 56651978, 56651978, // Elfnote Regina
				85976588,                     // Elfnote Fortuna
				12375297, 12375297,           // Elfnote Machtpatron
				10266279,                     // Junoldo der Schattengeist-Machtpatron
				70488851,                     // Vidolium der instabile Machtpatron der Einheit
				97556336, 97556336,           // Medius der Reine
				90875418,                     // Theorealisierter Medius
				36270527, 36270527, 36270527, // Ars Magna des Endlichen und des Unendlichen
				62368221,                     // Ars Magna des Verderbens und der Reinigung
				99753860,                     // Ars Magna der Teilung und der Vereinigung
				14558127, 14558127, 14558127, // Aschenblüte & Freudiger Frühling
				59438930, 59438930, 59438930, // Geisteroger und Schneehase
				42141493, 42141493, 42141493, // Mulreizendes Fuwalos
				97268402, 97268402, 97268402, // Effektverschleierin
				67750322, 67750322,           // Schädelmeister
				94145021,                     // Kauz & Schlossvogel
				25661743,                     // Gesperrtes Machtpatron-Portal - Terminus
				48739627,                     // Theorealisieren
				36709484,                     // Theorealisieren der vergangenen Ruhe
				37279096, 37279096,           // Ars Magna „Citrinitas“
				24092792,                     // Elfnoten: Rhapsodie des Wahnsinns
				10045474, 10045474,           // Unendliche Unbeständigkeit
			},
			Extra: []uint32{
				27184601, // Kunstmagus Diactorus
				42302563, // Elfnote Seraphim Strelitzia
				5559570,  // Elfnote Junistolz
				37706769, // Vollstrecker der Unterwelt - Pluto
				87837090, // Kuibelt der Klingendrache
				87188910, // Gefräßiger Krokodrache Archethys
				22850702, // Chaosengel
				60465049, // Psi-Endbestrafer
				35103106, // Evolzar Lars
				8165596,  // Nummer 90: Galaxieaugen-Photonenherr
				31822037, // Reinigungs-Machtpatron
				4063756,  // Mediclius der außergewöhnliche Machtpatron
				29301450, // S:P Kleine Ritterin
				8264361,  // Dharc, der finstere Zauberer in düster
			},
			Side: []uint32{
				12375297,
				70488851,
				67750322,
				10045474,
				84192580, 84192580, 84192580,
				78783557, 78783557, 78783557,
				27204311, 27204311,
				14883228, 14883228, 14883228,
			},
		},
		{
			ID:          "meta-blue-eyes-2026",
			NameDE:      "Blauäugig Meta",
			NameEN:      "Blue-Eyes Meta",
			Category:    "meta",
			Difficulty:  "profi",
			DescDE:      "Aktuelle Turnier-Komboliste (JugiW): Maid mit den blauen Augen, Wünsche für die Augen des Blauen, Geist mit den blauen Augen & Blauäugiger ultimativer Geisterdrache + Karmesinroter Drache.",
			DescEN:      "Modern competitive Blue-Eyes combo list (JugiW): Maiden of White, Wishes for Eyes of Blue, Spirit with Eyes of Blue, Blue-Eyes Ultimate Spirit Dragon & Crimson Dragon.",
			CoverCardID: 89604813,
			Main: []uint32{
				8240199, 8240199, 8240199,
				80326401, 80326401, 80326401,
				54332792, 54332792, 54332792,
				45644898,
				89631139, 89631139,
				30576089,
				55410871,
				97268402, 97268402, 97268402,
				14558127, 14558127, 14558127,
				27204311, 27204311, 27204311,
				94145021, 94145021, 94145021,
				17947697, 17947697, 17947697,
				62089826,
				93437091,
				24382602,
				88901994,
				62265044,
				71143015,
				24224830,
				10045474, 10045474, 10045474,
				43219114,
				17725109,
			},
			Extra: []uint32{
				59822133, 59822133, 59822133,
				89604813,
				12381100,
				23995346,
				42097666, 42097666,
				24361622,
				25862681,
				30983281,
				44508094,
				63436931,
				26268488,
				16699558,
			},
			Side: []uint32{
				34267821, 34267821, 34267821,
				97940434, 97940434,
				35269904, 35269904, 35269904,
				12444060,
				18144506,
				25311006,
				41420027,
				40605147, 40605147,
				49299410,
			},
		},
		{
			ID:          "meta-branded-dracotail",
			NameDE:      "Dracotail Markiert",
			NameEN:      "Branded Dracotail",
			Category:    "meta",
			Difficulty:  "profi",
			DescDE:      "Tier-1-Turnierdeck der 300. YCS Dortmund 2026: Kombiniert die Dracotail-Fusionsengine (Faimena, Lukias, Arthalion) mit Markierte Fusion & Mulcharmy Fuwalos.",
			DescEN:      "Tier-1 deck from the 300th YCS Dortmund 2026: pairs the Dracotail Fusion engine (Faimena, Lukias, Arthalion) with Branded Fusion & Mulcharmy Fuwalos.",
			CoverCardID: 33760966,
			Main: buildList(
				repeat(3, 1498449),  // Dracotail Faimena
				repeat(3, 75003700), // Dracotail Lukias
				repeat(3, 70871153), // Dracotail Urgula
				repeat(2, 7375867),  // Dracotail Mululu
				repeat(1, 44482554), // Dracotail Pan
				repeat(1, 84477320), // Dracotail Phryxul
				repeat(3, 68468459), // Fallen of Albaz
				repeat(3, 95515789), // Blazing Cartesia, the Virtuous
				repeat(1, 55273560), // Incredible Ecclesia, the Virtuous
				repeat(3, 42141493), // Mulcharmy Fuwalos
				repeat(3, 14558127), // Ash Blossom & Joyous Spring
				repeat(2, 94145021), // Droll & Lock Bird
				repeat(3, 32548318), // Rahu Dracotail
				repeat(1, 6153210),  // Ketu Dracotail
				repeat(2, 44362883), // Branded Fusion
				repeat(2, 30271097), // The Fallen & The Virtuous
				repeat(2, 24299458), // Forbidden Droplet
				repeat(1, 5431722),  // Dracotail Flame
				repeat(1, 69932023), // Dracotail Horn
			),
			Extra: buildList(
				repeat(2, 33760966), // Dracotail Arthalion
				repeat(1, 79755671), // Dracotail Gulamel
				repeat(1, 42125140), // Dracotail Shaulas
				repeat(2, 87746184), // Albion the Branded Dragon
				repeat(1, 44146295), // Mirrorjade the Iceblade Dragon
				repeat(1, 38811586), // Albion the Sanctifire Dragon
				repeat(1, 70534340), // Lubellion the Searing Dragon
				repeat(1, 3410461),  // Alba-Lenatus the Abyss Dragon
				repeat(2, 89851827), // Secreterion Dragon
				repeat(1, 72578374), // Khaos Starsource Dragon
				repeat(1, 78397661), // Ecclesia and the Dark Dragon
				repeat(1, 29301450), // S:P Little Knight
			),
		},
		{
			ID:          "meta-maliss-ignister",
			NameDE:      "Maliss @Ignister",
			NameEN:      "Maliss @Ignister",
			Category:    "meta",
			Difficulty:  "profi",
			DescDE:      "Tier-1 Cyberse-Link-Deck (YCS Meta): Verbanne Maliss-Monster für Gratis-Spezialbeschwörungen, ziehe Karten und baue Boards mit White Binder, Hearts Crypter & Dominus Impulse.",
			DescEN:      "Tier-1 Cyberse Link meta deck: banish Maliss monsters to flood the field, draw into handtraps, and overwhelm with White Binder, Hearts Crypter & Dominus Impulse.",
			CoverCardID: 95454996,
			Main: buildList(
				repeat(3, 69272449), // Maliss <P> White Rabbit
				repeat(3, 32061192), // Maliss <P> Dormouse
				repeat(2, 96676583), // Maliss <P> Chessy Cat
				repeat(3, 20938824), // Maliss <P> March Hare
				repeat(3, 30118811), // Backup @Ignister
				repeat(1, 3723262),  // Wizard @Ignister
				repeat(1, 16188701), // Lady Debug
				repeat(1, 33854624), // Bystial Magnamhut
				repeat(1, 6637331),  // Bystial Druiswurm
				repeat(1, 72656408), // Bystial Baldrake
				repeat(3, 42141493), // Mulcharmy Fuwalos
				repeat(3, 14558127), // Ash Blossom & Joyous Spring
				repeat(3, 68337209), // Maliss in Underground
				repeat(1, 93453053), // Maliss in the Mirror
				repeat(1, 75500286), // Gold Sarcophagus
				repeat(1, 57160136), // Cynet Mining
				repeat(1, 24224830), // Called by the Grave
				repeat(1, 65681983), // Crossout Designator
				repeat(1, 57111661), // Maliss <C> TB-11
				repeat(1, 20726052), // Maliss <C> GWC-06
				repeat(1, 94722358), // Maliss <C> MTP-07
				repeat(3, 40366667), // Dominus Impulse
				repeat(1, 10045474), // Infinite Impermanence
			),
			Extra: buildList(
				repeat(2, 95454996), // Maliss <Q> White Binder
				repeat(1, 68059897), // Maliss <Q> Red Ransom
				repeat(1, 21848500), // Maliss <Q> Hearts Crypter
				repeat(1, 39138610), // Allied Code Talker @Ignister
				repeat(1, 30342076), // Link Decoder
				repeat(1, 24842059), // Linguriboh
				repeat(1, 59859086), // Splash Mage
				repeat(1, 52698008), // Cyberse Wicckid
				repeat(1, 46947713), // Transcode Talker
				repeat(1, 86066372), // Accesscode Talker
				repeat(1, 64211118), // Firewall Dragon Darkfluid - Neo Tempest Terahertz
				repeat(1, 92422871), // Cyberse Desavewurm
				repeat(1, 65741786), // I:P Masquerena
				repeat(1, 29301450), // S:P Little Knight
			),
		},
		{
			ID:          "meta-ryzeal-fiendsmith",
			NameDE:      "Ryzeal Fiendsmith",
			NameEN:      "Ryzeal Fiendsmith",
			Category:    "meta",
			Difficulty:  "profi",
			DescDE:      "Tier-1 Rang-4-Xyz-Deck: Explodiere mit Ice/Ext/Sword Ryzeal in Ryzeal Detonator + Duo Drive & Fiendsmith-Engine für maximale Disruption.",
			DescEN:      "Tier-1 Rank 4 Xyz powerhouse: swarm with Ice/Ext/Sword Ryzeal into Ryzeal Detonator + Duo Drive backed by the Fiendsmith engine.",
			CoverCardID: 34909328,
			Main: buildList(
				repeat(3, 8633261),  // Ice Ryzeal
				repeat(3, 34022970), // Ext Ryzeal
				repeat(3, 35844557), // Sword Ryzeal
				repeat(2, 72238166), // Node Ryzeal
				repeat(1, 84433129), // Star Ryzeal
				repeat(2, 60764609), // Fiendsmith Engraver
				repeat(1, 28803166), // Lacrima the Crimson Tears
				repeat(1, 97651498), // Fabled Lurrie
				repeat(3, 42141493), // Mulcharmy Fuwalos
				repeat(3, 14558127), // Ash Blossom & Joyous Spring
				repeat(3, 97268402), // Effect Veiler
				repeat(2, 27204311), // Nibiru, the Primal Being
				repeat(2, 6798031),  // Ryzeal Cross
				repeat(1, 60394026), // Ryzeal Plugin
				repeat(2, 98567237), // Fiendsmith's Tract
				repeat(1, 85106525), // Bonfire
				repeat(2, 7477101),  // Seventh Tachyon
				repeat(1, 24224830), // Called by the Grave
				repeat(1, 33787730), // Ryzeal Plasma Hole
				repeat(3, 10045474), // Infinite Impermanence
			),
			Extra: buildList(
				repeat(2, 34909328), // Ryzeal Detonator
				repeat(2, 7511613),  // Ryzeal Duo Drive
				repeat(1, 90590303), // Number 41: Bagooska
				repeat(1, 2061963),  // Number 104: Masquerade
				repeat(1, 66011101), // Number 60: Dugares
				repeat(1, 6983839),  // Tornado Dragon
				repeat(1, 46772449), // Evilswarm Exciton Knight
				repeat(1, 9940036),  // Mereologic Aggregator
				repeat(1, 90448279), // Divine Arsenal AA-ZEUS
				repeat(1, 2463794),  // Fiendsmith's Requiem
				repeat(1, 49867899), // Fiendsmith's Sequence
				repeat(1, 82135803), // Fiendsmith's Desirae
				repeat(1, 71818935), // Moon of the Closed Heaven
			),
		},
		{
			ID:          "meta-sky-striker",
			NameDE:      "Himmelsjäger",
			NameEN:      "Sky Striker",
			Category:    "meta",
			Difficulty:  "fortgeschritten",
			DescDE:      "Modernes Zauber-Kontrolldeck: Halte deine Main-Monsterzone frei, lade 3+ Zauber in den Friedhof und dominiere mit Mobilisieren – Angriff! & Witwenanker.",
			DescEN:      "Modern Spell-control archetype: keep Main Monster Zones clear, load 3+ Spells in GY, and grind opponents down with Engage & Widow Anchor.",
			CoverCardID: 63288573,
			Main: buildList(
				repeat(3, 26077387), // Raye
				repeat(2, 37351133), // Roze
				repeat(3, 14558127), // Ash Blossom
				repeat(3, 97268402), // Effect Veiler
				repeat(3, 63166095), // Engage
				repeat(3, 98338152), // Widow Anchor
				repeat(1, 52340444), // Hornet Drones
				repeat(2, 24010609), // Multirole
				repeat(2, 99550630), // Afterburners
				repeat(2, 51227866), // Shark Cannon
				repeat(2, 50005218), // Area Zero
				repeat(1, 32807846), // ROTA
				repeat(2, 35261759), // Pot of Desires
				repeat(2, 24224830), // Called by the Grave
				repeat(2, 12580477), // Raigeki
				repeat(1, 18144506), // Harpie's Feather Duster
				repeat(3, 14087893), // Book of Moon
				repeat(3, 10045474), // Infinite Impermanence
			),
			Extra: buildList(
				repeat(3, 63288573), // Kagari
				repeat(3, 90673288), // Shizuku
				repeat(3, 8491308),  // Hayate
				repeat(1, 12421694), // Kaina
				repeat(1, 2857636),  // Knightmare Phoenix
				repeat(1, 38342335), // Knightmare Unicorn
				repeat(1, 86066372), // Accesscode Talker
			),
		},
		{
			ID:          "meta-swordsoul",
			NameDE:      "Schwertseele Tenyi",
			NameEN:      "Swordsoul Tenyi",
			Category:    "meta",
			Difficulty:  "fortgeschritten",
			DescDE:      "Konstantes Midrange-Synchro-Deck: Beschwöre Spielmarken-Empfänger mit Mo Ye & Longyuan direkt in Chixiao + Baronne de Fleur!",
			DescEN:      "Consistent midrange Synchro powerhouse: generate Tuner tokens with Mo Ye & Longyuan straight into Chixiao + Baronne de Fleur!",
			CoverCardID: 69248256,
			Main: buildList(
				repeat(3, 20001443), // Mo Ye
				repeat(2, 56495147), // Taia
				repeat(3, 93490856), // Longyuan
				repeat(3, 55273560), // Incredible Ecclesia
				repeat(3, 23431858), // Vishuda
				repeat(3, 87052196), // Ashuna
				repeat(3, 98159737), // Adhara
				repeat(3, 14558127), // Ash Blossom
				repeat(2, 97268402), // Effect Veiler
				repeat(2, 27204311), // Nibiru
				repeat(3, 56465981), // Swordsoul Emergence
				repeat(2, 35261759), // Pot of Desires
				repeat(2, 24224830), // Called by the Grave
				repeat(1, 18144506), // Harpie's Feather Duster
				repeat(2, 14821890), // Swordsoul Blackout
				repeat(3, 10045474), // Infinite Impermanence
			),
			Extra: buildList(
				repeat(2, 69248256), // Chixiao
				repeat(1, 96633955), // Chengying
				repeat(1, 84815190), // Baronne de Fleur
				repeat(2, 83755611), // Baxia
				repeat(1, 5041348),  // Draco Berserker
				repeat(3, 32519092), // Monk of the Tenyi
			),
		},
		{
			ID:          "meta-labrynth",
			NameDE:      "Labrynth",
			NameEN:      "Labrynth",
			Category:    "meta",
			Difficulty:  "fortgeschritten",
			DescDE:      "Modernes Fallen-Kontrolldeck: Setze normale Fallen direkt aus dem Deck mit Lady Labrynth & Willkommen-Labrynth.",
			DescEN:      "Modern Trap control archetype: set Normal Traps straight from the Deck with Lady Labrynth & Welcome Labrynth.",
			CoverCardID: 81497285,
			Main: buildList(
				repeat(3, 81497285), // Lady Labrynth
				repeat(1, 2347656),  // Lovely Labrynth
				repeat(3, 1225009),  // Arianna
				repeat(3, 2511),     // Cooclock
				repeat(3, 74018812), // Stovie Torbie
				repeat(3, 37629703), // Chandraglier
				repeat(3, 14558127), // Ash Blossom
				repeat(2, 33407125), // Labrynth Labyrinth
				repeat(3, 49238328), // Pot of Extravagance
				repeat(3, 5380979),  // Welcome Labrynth
				repeat(3, 92714517), // Big Welcome Labrynth
				repeat(3, 10045474), // Infinite Impermanence
				repeat(2, 83326048), // Dimensional Barrier
				repeat(2, 82956214), // Dogmatika Punishment
				repeat(3, 41420027), // Solemn Judgment
			),
			Extra: buildList(
				repeat(3, 80532587), // Elder Entity N'tss
				repeat(2, 11765832), // Garura, Wings of Resonant Life
				repeat(1, 93125329), // Golden Cloud Beast - Malong
				repeat(1, 9940036),  // Mereologic Aggregator
				repeat(2, 22850702), // Chaos Angel
				repeat(2, 71607202), // Muckraker From the Underworld
				repeat(1, 29301450), // S:P Little Knight
				repeat(1, 93039339), // Super Starslayer TY-PHON - Sky Crisis
				repeat(1, 90590303), // Number 41: Bagooska
				repeat(1, 2857636),  // Knightmare Phoenix
			),
		},
		{
			ID:          "meta-tenpai",
			NameDE:      "Tenpai-Drache",
			NameEN:      "Tenpai Dragon",
			Category:    "meta",
			Difficulty:  "profi",
			DescDE:      "Explosives modernes Going-Second-Synchro-Deck: Beschwöre während der Battle Phase in Bident- & Transzendenter Dragion für 30.000+ Schaden!",
			DescEN:      "Explosive modern going-second Synchro deck: Synchro Summon mid-Battle Phase into Bident & Transcendent Dragion for massive OTK damage!",
			CoverCardID: 18969888,
			Main: buildList(
				repeat(3, 39931513), // Paidra
				repeat(3, 91810826), // Chundra
				repeat(3, 65326118), // Fadra
				repeat(3, 14558127), // Ash Blossom
				repeat(3, 97268402), // Effect Veiler
				repeat(3, 27204311), // Nibiru
				repeat(3, 30336082), // Sangen Summoning
				repeat(3, 66730191), // Sangen Kaimen
				repeat(2, 12580477), // Raigeki
				repeat(2, 53129443), // Dark Hole
				repeat(1, 18144506), // Harpie's Feather Duster
				repeat(2, 24224830), // Called by the Grave
				repeat(3, 14087893), // Book of Moon
				repeat(3, 5318639),  // MST
				repeat(3, 10045474), // Infinite Impermanence
			),
			Extra: buildList(
				repeat(3, 82570174), // Bident Dragion
				repeat(2, 18969888), // Transcendent Dragion
				repeat(2, 73580471), // Black Rose Dragon
				repeat(1, 84815190), // Baronne de Fleur
			),
		},
	}
}

// ParseYDK parses a standard YGOPro/EDOPro .ydk file into Main, Extra, and Side card IDs.
func ParseYDK(raw string) (main, extra, side []uint32) {
	section := "main"
	for _, line := range strings.Split(raw, "\n") {
		ln := strings.TrimSpace(line)
		if ln == "" {
			continue
		}
		switch ln {
		case "#main":
			section = "main"
			continue
		case "#extra":
			section = "extra"
			continue
		case "!side":
			section = "side"
			continue
		}
		if strings.HasPrefix(ln, "#") || strings.HasPrefix(ln, "!") {
			continue
		}
		v, err := strconv.ParseUint(ln, 10, 32)
		if err != nil || v == 0 {
			continue
		}
		switch section {
		case "main":
			main = append(main, uint32(v))
		case "extra":
			extra = append(extra, uint32(v))
		case "side":
			side = append(side, uint32(v))
		}
	}
	return main, extra, side
}

// FormatYDK formats a Deck as a standard .ydk string.
func FormatYDK(d Deck) string {
	var b strings.Builder
	b.WriteString("#created by slop-duel\n#main\n")
	for _, id := range d.Main {
		fmt.Fprintf(&b, "%d\n", id)
	}
	b.WriteString("#extra\n")
	for _, id := range d.Extra {
		fmt.Fprintf(&b, "%d\n", id)
	}
	b.WriteString("!side\n")
	for _, id := range d.Side {
		fmt.Fprintf(&b, "%d\n", id)
	}
	return b.String()
}

// Store persists user-created custom decks in SQLite alongside built-in curated decks.
type Store struct {
	db      *sql.DB
	curated []Deck
	byID    map[string]Deck
}

// SanitizeDeckID strips all characters except ASCII alphanumeric, '-', and '_'
// so deck IDs are always safe for Content-Disposition filenames and URLs.
func SanitizeDeckID(id string) string {
	var b strings.Builder
	b.Grow(len(id))
	for i := 0; i < len(id) && b.Len() < 64; i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func OpenStore(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite3", dbPath+"?_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
		PRAGMA journal_mode = WAL;
		CREATE TABLE IF NOT EXISTS user_decks (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			cover_card_id INTEGER NOT NULL DEFAULT 0,
			main_json TEXT NOT NULL,
			extra_json TEXT NOT NULL,
			side_json TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);
	`)
	if err != nil {
		db.Close()
		return nil, err
	}

	curated := CuratedDecks()
	byID := make(map[string]Deck, len(curated))
	for _, d := range curated {
		byID[d.ID] = d
	}
	return &Store{db: db, curated: curated, byID: byID}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) ListAll() ([]Deck, error) {
	out := make([]Deck, 0, len(s.curated)+16)
	out = append(out, s.curated...)

	rows, err := s.db.Query(`
		SELECT id, name, description, cover_card_id, main_json, extra_json, side_json
		FROM user_decks ORDER BY updated_at DESC
	`)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	for rows.Next() {
		var d Deck
		var name, desc, mainJ, extraJ, sideJ string
		var cover int64
		if err := rows.Scan(&d.ID, &name, &desc, &cover, &mainJ, &extraJ, &sideJ); err != nil {
			continue
		}
		d.NameDE = name
		d.NameEN = name
		d.DescDE = desc
		d.DescEN = desc
		d.Category = "custom"
		d.Difficulty = "normal"
		d.CoverCardID = uint32(cover)
		d.IsCustom = true
		_ = json.Unmarshal([]byte(mainJ), &d.Main)
		_ = json.Unmarshal([]byte(extraJ), &d.Extra)
		_ = json.Unmarshal([]byte(sideJ), &d.Side)
		out = append(out, d)
	}
	return out, nil
}

func (s *Store) Get(id string) (Deck, bool) {
	if d, ok := s.byID[id]; ok {
		return d, true
	}
	var d Deck
	var name, desc, mainJ, extraJ, sideJ string
	var cover int64
	err := s.db.QueryRow(`
		SELECT id, name, description, cover_card_id, main_json, extra_json, side_json
		FROM user_decks WHERE id = ?
	`, id).Scan(&d.ID, &name, &desc, &cover, &mainJ, &extraJ, &sideJ)
	if err != nil {
		return Deck{}, false
	}
	d.NameDE = name
	d.NameEN = name
	d.DescDE = desc
	d.DescEN = desc
	d.Category = "custom"
	d.Difficulty = "normal"
	d.CoverCardID = uint32(cover)
	d.IsCustom = true
	_ = json.Unmarshal([]byte(mainJ), &d.Main)
	_ = json.Unmarshal([]byte(extraJ), &d.Extra)
	_ = json.Unmarshal([]byte(sideJ), &d.Side)
	return d, true
}

func (s *Store) SaveCustom(id, name, desc string, main, extra, side []uint32) (Deck, error) {
	if strings.TrimSpace(name) == "" {
		return Deck{}, fmt.Errorf("deck name required")
	}
	id = SanitizeDeckID(id)
	if id == "" {
		id = fmt.Sprintf("custom-%d", time.Now().UnixMilli())
	}
	if _, isCurated := s.byID[id]; isCurated {
		id = fmt.Sprintf("custom-%d", time.Now().UnixMilli())
	}
	var cover uint32
	if len(extra) > 0 {
		cover = extra[0]
	} else if len(main) > 0 {
		cover = main[0]
	}
	if main == nil {
		main = []uint32{}
	}
	if extra == nil {
		extra = []uint32{}
	}
	if side == nil {
		side = []uint32{}
	}
	mainB, _ := json.Marshal(main)
	extraB, _ := json.Marshal(extra)
	sideB, _ := json.Marshal(side)

	_, err := s.db.Exec(`
		INSERT INTO user_decks (id, name, description, cover_card_id, main_json, extra_json, side_json, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			description = excluded.description,
			cover_card_id = excluded.cover_card_id,
			main_json = excluded.main_json,
			extra_json = excluded.extra_json,
			side_json = excluded.side_json,
			updated_at = excluded.updated_at
	`, id, strings.TrimSpace(name), strings.TrimSpace(desc), cover, string(mainB), string(extraB), string(sideB), time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return Deck{}, err
	}
	d, _ := s.Get(id)
	return d, nil
}

func (s *Store) DeleteCustom(id string) bool {
	res, err := s.db.Exec(`DELETE FROM user_decks WHERE id = ?`, id)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n > 0
}
