"""Where every robot log lives on this computer (LOGS.md). One place, so tools never disagree."""
import gzip
import io
import os

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
LOGS = os.path.join(ROOT, 'logs')
ROBOT_DATA = '/sdcard/FIRST/data'

# robot folder (under /sdcard/FIRST/data) -> what it is
KINDS = {
    'RobotLog': 'every OpMode, every loop (Recorder): frames.bin(.gz), channels.tsv, events.tsv, meta.tsv',
    'TemporalLog': 'Temporal Log Red / SHT: every hardware read/write and variable change',
    'HardwareMonitor': 'loop/power/hub/motor monitoring sessions (+ index.csv, rebuilt by the robot if missing)',
    'TunerTeleOp': 'TunerTeleOp sessions (loop.csv)',
    'TurretAutotune': 'Turret Autotuner runs (result.csv) -> TunedConstants',
    'DriveAutotune': 'Drivetrain Autotuner runs (result.csv) -> TunedConstants',
    'ShooterHyperTuning': 'SHT sessions (gains.csv, balls.csv, bursts.csv, findings.md); the robot resumes from the newest',
    'FlywheelAgent': 'Flywheel Autotuner + Shot Tuner sessions (agent/; old human/); the robot reads latest-wheel.properties',
    'MatchLoadTuner': 'Match Load Tuner sessions (result.properties, report.md) -> match_load.py apply -> MatchLoadConstants',
}
# things the robot reads back: copied, never deleted from the robot
KEEP_NEWEST = {'ShooterHyperTuning'}
KEEP_FILES = {'FlywheelAgent/latest-wheel.properties'}
GZIP_OVER = 1 << 20
GZIP_NAMES = {'frames.bin', 'events.bin', 'events.csv', 'system.csv', 'motors.csv'}  # the big ones; every reader of these takes .gz

RUNS = os.path.join(LOGS, 'RobotLog')
TEMPORAL = os.path.join(LOGS, 'TemporalLog')
MONITOR = os.path.join(LOGS, 'HardwareMonitor')
TUNER_TELEOP = os.path.join(LOGS, 'TunerTeleOp')
TURRET_AUTOTUNE = os.path.join(LOGS, 'TurretAutotune')
DRIVE_AUTOTUNE = os.path.join(LOGS, 'DriveAutotune')
SHT = os.path.join(LOGS, 'ShooterHyperTuning')
FLYWHEEL_AGENT = os.path.join(LOGS, 'FlywheelAgent')
MATCH_LOAD = os.path.join(LOGS, 'MatchLoadTuner')


def exists(path):
    return os.path.isfile(path) or os.path.isfile(path + '.gz')


def read_bytes(path):
    if os.path.isfile(path):
        with open(path, 'rb') as f:
            return f.read()
    with gzip.open(path + '.gz', 'rb') as f:
        return f.read()


def open_text(path, encoding='utf-8'):
    return io.TextIOWrapper(io.BytesIO(read_bytes(path)), encoding=encoding)


def size(path):
    if os.path.isfile(path):
        return os.path.getsize(path)
    if os.path.isfile(path + '.gz'):
        with gzip.open(path + '.gz', 'rb') as f:
            return f.seek(0, io.SEEK_END)
    return -1
