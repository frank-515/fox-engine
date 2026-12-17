// Package steam catalog lists the Steamworks achievements Splinter ships
// with. The API name is what Steamworks and the admin site use; the title and
// description are the English strings to paste into Steamworks.
package steam

// Achievement is one Steamworks achievement definition.
type Achievement struct {
	API    string // Steamworks API name
	Title  string
	Desc   string
	Hidden bool
}

// Achievements is the full Phase-2 catalogue (24 entries).
var Achievements = []Achievement{
	{"ACH_FIRST_BREAK", "First Crack", "Break your first pane of glass.", false},
	{"ACH_FIRST_CLEAR", "First Passage", "Clear any campaign level.", false},
	{"ACH_CH1_CLEAR", "Ivory Atelier", "Clear every level in Chapter 1.", false},
	{"ACH_CH2_CLEAR", "Amber Connoisseur", "Clear every level in Chapter 2.", false},
	{"ACH_CH3_CLEAR", "Jade Botanist", "Clear every level in Chapter 3.", false},
	{"ACH_CH4_CLEAR", "Violet Collector", "Clear every level in Chapter 4.", false},
	{"ACH_CH5_CLEAR", "Gilded Victor", "Clear every level in Chapter 5.", false},
	{"ACH_CAMPAIGN_CLEAR", "Splintered", "Clear all forty campaign levels.", false},
	{"ACH_GOLD_ALL", "Forty Golds", "Earn a gold medal on every campaign level.", true},
	{"ACH_COMBO_10", "Chain Reaction", "Reach a combo of 10.", false},
	{"ACH_COMBO_25", "Glasswork", "Reach a combo of 25.", false},
	{"ACH_COMBO_50", "Cascade", "Reach a combo of 50.", true},
	{"ACH_MULTI_5", "Full Fan", "Fire a five-ball volley.", false},
	{"ACH_SMASHER_1000", "Thousand Cuts", "Break 1,000 panes across all runs.", false},
	{"ACH_SMASHER_5000", "Demolition Expert", "Break 5,000 panes across all runs.", false},
	{"ACH_NO_HIT_LEVEL", "Untouched", "Clear a level without hitting intact glass.", true},
	{"ACH_FULL_CLEAR", "Nothing Left Standing", "Clear a level with every pane broken.", true},
	{"ACH_SHIELD_SAVE", "Aegis", "Let a shield absorb an impact.", false},
	{"ACH_ENDLESS_500", "Long Corridor", "Fly 500 m in Endless mode.", false},
	{"ACH_ENDLESS_1500", "Beyond the Hall", "Fly 1,500 m in Endless mode.", true},
	{"ACH_DAILY_DONE", "Daily Ritual", "Finish a Daily Challenge run.", false},
	{"ACH_ZEN_300", "Still Mind", "Break 300 panes in one Zen session.", true},
	{"ACH_COSMETICS_5", "Wardrobe", "Unlock five looks.", false},
	{"ACH_COSMETICS_ALL", "Full Collection", "Unlock every look.", true},
}
