package autoclearance

const (
	wall      = 1.42
	frontDown = 8.11
	frontUp   = 7.88
	back      = 7.62
	side      = 7.65
)

// FIArm four-bar (CAD 12-11, MISTAKES M13): lowering, the bar swings out to 14.51 in ahead of the center; at the shot position (0.6)
// 10.4-11.4 in at ~10 in high (autos shoot with it up: 6-7 in). Where it lowers, the FLOWER's tip must be past the sweep
const (
	fiarmSweep         = 14.51
	flowerTipFromStage = 16.67
	fiarmDownReach     = 13.47
)

// dropdown dropping: 13.77 in ahead of the center is the old robot's swing, kept because sudoxE's isn't measured (its down pose is 8.11);
// at START (7.88 to the wall) it pressed on the wall
const dropdownSweep = 13.77

const (
	maxSpeed = 45.0
	accel    = 40.0
	turnRate = 180.0
)

// turning while driving throws the robot off the path: 179 deg in 20.8 in ran 8.3 in off it (06-12 11:11 blue auto, pose log), straights
// at 80 in/s stayed within 0.5 in. A path that turns needs this much more room per deg/in it turns
var turnDriftPerDegPerIn = drift(8.3, 179, 20.8)

func drift(off, deg, in float64) float64 { return off / (deg / in) }

var obstacles = []obstacle{
	{"Red HIVE leg", []point{{46, 50}, {48.6, 50}, {48.6, 91.4}, {46, 91.4}}},
	{"Blue HIVE leg", []point{{96.5, 91.4}, {93.9, 91.4}, {93.9, 50}, {96.5, 50}}},
	{"Scoring-Side FLOWER", []point{{43.4, 141.5}, {50.1, 141.5}, {50.1, 139.4}, {46.75, 137.7}, {43.4, 139.4}}},
	{"Blue Alliance FLOWER", []point{{141.5, 98.1}, {139.4, 98.1}, {137.7, 94.75}, {139.4, 91.4}, {141.5, 91.4}}},
	{"Audience-Side FLOWER", []point{{91.15, 0}, {97.8, 0}, {97.8, 2.1}, {94.5, 3.8}, {91.15, 2.1}}},
	{"Red Alliance FLOWER", []point{{0, 50.35}, {2.1, 50.35}, {3.8, 47}, {2.1, 43.65}, {0, 43.65}}},
}

// alliance partners set up against their wall (Pranav 12-12): the cross-field drive stays off the wall tiles (one tile, 24 in) outside
// the GARDEN corner and the LOADING ZONE. Only the lane paths are checked against them (parking and the alliance FLOWER have to go there)
var partners = map[string][]obstacle{
	"red": {
		{"Red partners (wall tiles)", []point{{0, 24}, {24, 24}, {24, 96}, {0, 96}}},
		{"Red partners (far wall tiles)", []point{{0, 120}, {24, 120}, {24, 144}, {0, 144}}},
	},
	"blue": {
		{"Blue partners (wall tiles)", []point{{144, 120}, {120, 120}, {120, 48}, {144, 48}}},
		{"Blue partners (far wall tiles)", []point{{144, 24}, {120, 24}, {120, 0}, {144, 0}}},
	},
}
