// Package logdirs says where every robot log lives on this computer (LOGS.md). Paths use the OS separator, like the old tools printed them.
package logdirs

import (
	"path/filepath"

	"biobuzz/internal/repo"
)

const (
	RobotData = "/sdcard/FIRST/data"
	GzipOver  = 1 << 20
)

// robot folder (under RobotData) -> what it is
var Kinds = map[string]string{
	"RobotLog":           "every OpMode, every loop (Recorder): frames.bin(.gz), channels.tsv, events.tsv, meta.tsv",
	"TemporalLog":        "Temporal Log Red / SHT: every hardware read/write and variable change",
	"HardwareMonitor":    "loop/power/hub/motor monitoring sessions (+ index.csv, rebuilt by the robot if missing)",
	"TunerTeleOp":        "TunerTeleOp sessions (loop.csv)",
	"TurretAutotune":     "Turret Autotuner runs (result.csv) -> TunedConstants",
	"DriveAutotune":      "Drivetrain Autotuner runs (result.csv) -> TunedConstants",
	"ShooterHyperTuning": "SHT sessions (gains.csv, balls.csv, bursts.csv, findings.md); the robot resumes from the newest",
	"FlywheelAgent":      "Flywheel Autotuner + Shot Tuner sessions (agent/; old human/); the robot reads latest-wheel.properties",
	"MatchLoadTuner":     "Match Load Tuner sessions (result.properties, report.md) -> bb match-load apply -> MatchLoadConstants",
}

// things the robot reads back: copied, never deleted from the robot
var (
	KeepNewest = map[string]bool{"ShooterHyperTuning": true}
	KeepFiles  = map[string]bool{"FlywheelAgent/latest-wheel.properties": true}
	// the big ones; every reader of these takes .gz
	GzipNames = map[string]bool{"frames.bin": true, "events.bin": true, "events.csv": true, "system.csv": true, "motors.csv": true}
)

func Root() string { return filepath.FromSlash(repo.Root()) }

func Logs() string           { return filepath.Join(Root(), "logs") }
func Runs() string           { return filepath.Join(Logs(), "RobotLog") }
func Temporal() string       { return filepath.Join(Logs(), "TemporalLog") }
func Monitor() string        { return filepath.Join(Logs(), "HardwareMonitor") }
func TunerTeleOp() string    { return filepath.Join(Logs(), "TunerTeleOp") }
func TurretAutotune() string { return filepath.Join(Logs(), "TurretAutotune") }
func DriveAutotune() string  { return filepath.Join(Logs(), "DriveAutotune") }
func SHT() string            { return filepath.Join(Logs(), "ShooterHyperTuning") }
func FlywheelAgent() string  { return filepath.Join(Logs(), "FlywheelAgent") }
func MatchLoad() string      { return filepath.Join(Logs(), "MatchLoadTuner") }
