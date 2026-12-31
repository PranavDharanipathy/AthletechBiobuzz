package sim

import "biobuzz/jrt"

var Catalog_PARAMS, Catalog_CURVES, Catalog_SURFACES, Catalog_DISTS, Catalog_ACTIONS = Catalog_static()

func Catalog_static() (params *jrt.List[*Catalog_Param], curves *jrt.List[*Catalog_Curve], surfaces *jrt.List[*Catalog_Surface], dists *jrt.List[*Catalog_Dist], actions *jrt.List[*Catalog_Action]) {
	p := jrt.NewArrayList[*Catalog_Param]()
	p.Add(Catalog_in("robot.mass_kg", "kg", true, "Total robot mass ready to play, battery included.", 2, 25, jrt.Double_valueOf(13.0)))
	p.Add(Catalog_in("robot.length_m", "m", true, "Frame length front to back.", 0.1, 0.6, jrt.Double_valueOf(0.43)))
	p.Add(Catalog_in("robot.width_m", "m", true, "Frame width side to side.", 0.1, 0.6, jrt.Double_valueOf(0.43)))
	p.Add(Catalog_in("robot.moi_kgm2", "kg*m^2", false, "Yaw moment of inertia about the robot center. Leave empty to estimate it as mass*(length^2+width^2)/12.", 0.01, 2, jrt.Double{}))
	p.Add(Catalog_in("robot.max_pollen_held", "count", true, "POLLEN the robot can hold at once.", 0, 40, jrt.Double_valueOf(4.0)))
	p.Add(Catalog_in("robot.max_nectar_held", "count", true, "NECTAR the robot can hold at once.", 0, 16, jrt.Double_valueOf(2.0)))
	p.Add(Catalog_in("robot.electronics_current_a", "A", false, "Current drawn by hubs, sensors and idle servos when nothing moves.", 0, 5, jrt.Double_valueOf(0.8)))
	p.Add(Catalog_in("battery.open_circuit_v", "V", true, "Resting voltage of a freshly charged battery (no load). Sims use this as the starting voltage.", 10, 15, jrt.Double_valueOf(13.2)))
	p.Add(Catalog_meas("battery.internal_resistance_ohm", "ohm", true, "Battery + wiring + switch resistance: voltage drop per amp drawn. Fit from HardwareMonitor sessions (profile import-monitor).", 0.005, 0.5, jrt.Double_valueOf(0.07)))
	p.Add(Catalog_meas("battery.slow_resistance_ohm", "ohm", false, "Extra voltage drop per amp of a load that lasts, on top of internal_resistance_ohm. Builds up and goes away over battery.slow_sag_s. Empty = none.", 0, 0.5, jrt.Double{}))
	p.Add(Catalog_meas("battery.slow_sag_s", "s", false, "Time constant of that slow sag.", 0.1, 300, jrt.Double{}))
	p.Add(Catalog_in("battery.capacity_mah", "mAh", false, "Rated battery capacity.", 500, 6000, jrt.Double_valueOf(3000.0)))
	p.Add(Catalog_in("battery.voltage_drop_per_ah", "V/Ah", false, "How far the resting voltage falls per amp-hour used.", 0, 5, jrt.Double_valueOf(0.6)))
	p.Add(Catalog_meas("battery.end_of_match_v", "V", false, "Typical resting voltage after a full match.", 9, 14, jrt.Double{}))
	p.Add(Catalog_meas("power.avg_current_a", "A", false, "Average total current over a match.", 0, 60, jrt.Double{}))
	p.Add(Catalog_meas("power.peak_current_a", "A", false, "Highest total current seen (95th percentile of samples).", 0, 80, jrt.Double{}))
	p.Add(Catalog_meas("power.min_battery_v", "V", false, "Lowest battery voltage seen under load.", 5, 15, jrt.Double{}))
	p.Add(Catalog_in("drive.wheel_diameter_m", "m", true, "Mecanum wheel diameter.", 0.04, 0.2, jrt.Double_valueOf(0.104)))
	p.Add(Catalog_in("drive.track_width_m", "m", true, "Distance between left and right wheel centers.", 0.1, 0.5, jrt.Double_valueOf(0.36)))
	p.Add(Catalog_in("drive.wheelbase_m", "m", true, "Distance between front and back wheel centers.", 0.1, 0.5, jrt.Double_valueOf(0.30)))
	p.Add(Catalog_in("drive.gear_ratio", "ratio", true, "Extra reduction from the motor output shaft to the wheel (1 = wheel on the motor shaft, 2 = wheel turns half as fast).", 0.1, 20, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_in("drive.motor_free_speed_rpm", "rpm", true, "Drive motor free speed at its output shaft (gearbox included) at nominal voltage, from the datasheet.", 10, 10000, jrt.Double_valueOf(312.0)))
	p.Add(Catalog_in("drive.motor_stall_torque_nm", "N*m", true, "Drive motor stall torque at its output shaft at nominal voltage (kg*cm x 0.0981).", 0.01, 50, jrt.Double_valueOf(2.383)))
	p.Add(Catalog_in("drive.motor_stall_current_a", "A", true, "Drive motor stall current at nominal voltage.", 0.5, 50, jrt.Double_valueOf(9.2)))
	p.Add(Catalog_in("drive.motor_free_current_a", "A", true, "Drive motor free (no-load) current at nominal voltage.", 0, 5, jrt.Double_valueOf(0.25)))
	p.Add(Catalog_in("drive.motor_nominal_v", "V", false, "Voltage the motor datasheet is quoted at.", 6, 14, jrt.Double_valueOf(12.0)))
	p.Add(Catalog_in("drive.wheel_friction_coeff", "mu", true, "Wheel-to-tile friction coefficient. Limits acceleration (traction).", 0.1, 2, jrt.Double_valueOf(0.9)))
	p.Add(Catalog_in("drive.strafe_efficiency", "fraction", true, "Strafing speed and force relative to driving forward (mecanum roller losses), 0-1.", 0.3, 1, jrt.Double_valueOf(0.8)))
	p.Add(Catalog_in("drive.rolling_resistance_coeff", "fraction", false, "Rolling + scrub resistance as a fraction of robot weight.", 0, 0.3, jrt.Double_valueOf(0.04)))
	p.Add(Catalog_in("drive.spinning_mass_kg", "kg", false, "Mass the drive also has to speed up, as felt at the wheel rim: motor rotors through the gearing and the wheels, all four. Not weight, so it adds no grip.", 0, 20, jrt.Double{}))
	p.Add(Catalog_in("drive.current_limit_a", "A", false, "Per-motor current limit (software or hub). Empty = no limit.", 1, 50, jrt.Double{}))
	p.Add(Catalog_in("drive.max_power", "fraction", false, "Software cap on drive motor power (1 = full).", 0.1, 1, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_in("drive.zero_power_brake", "flag", false, "1 = motors BRAKE at zero power, 0 = FLOAT.", 0, 1, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_in("drive.encoder_ticks_per_rev", "ticks", false, "Encoder counts per motor output-shaft revolution (needed to turn HardwareMonitor velocity into m/s).", 1, 100000, jrt.Double_valueOf(537.7)))
	p.Add(NewCatalog_Param("drive.motor_names", "text", Catalog_Role_INPUT, false, "Comma-separated drive motor names in the robot configuration (used by profile import-monitor), e.g. leftFront,rightFront,leftBack,rightBack.", Catalog_NA, Catalog_NA, jrt.Double{}, nil))
	p.Add(Catalog_in("drive.path_overhead_factor", "ratio", true, "Real path-following time divided by the physics-limited time from the sims (>= 1). Measure: time a real path / sim prediction.", 1, 5, jrt.Double_valueOf(1.3)))
	p.Add(Catalog_meas("drive.command_delay_s", "s", false, "From a drive motor command to the pose moving.", 0, 0.5, jrt.Double{}))
	p.Add(Catalog_der("drive.max_speed_mps", "m/s", true, "Top forward speed on a full battery."))
	p.Add(Catalog_der("drive.max_strafe_speed_mps", "m/s", true, "Top sideways speed on a full battery."))
	p.Add(Catalog_der("drive.max_turn_rate_dps", "deg/s", true, "Top turning rate on a full battery."))
	p.Add(Catalog_der("drive.max_accel_mps2", "m/s^2", true, "Peak forward acceleration from rest (traction or motor limited)."))
	p.Add(Catalog_der("drive.max_decel_mps2", "m/s^2", true, "Peak deceleration when reversing power at top speed."))
	p.Add(Catalog_der("drive.time_to_max_speed_s", "s", false, "Time from rest to 95% of top speed at full power."))
	p.Add(Catalog_der("drive.peak_current_a", "A", false, "Peak total drive current (all 4 motors) accelerating from rest."))
	p.Add(Catalog_der("drive.cruise_current_a", "A", false, "Total drive current holding top speed."))
	p.Add(Catalog_meas("drive.measured_top_speed_mps", "m/s", false, "Highest drive wheel speed seen in HardwareMonitor sessions.", 0, 10, jrt.Double{}))
	p.Add(Catalog_in("launcher.flywheel_diameter_m", "m", true, "Flywheel diameter (contact surface).", 0.02, 0.3, jrt.Double_valueOf(0.096)))
	p.Add(Catalog_in("launcher.flywheel_moi_kgm2", "kg*m^2", true, "Rotational inertia of everything spinning with the flywheel, at flywheel speed (CAD gives this).", 1e-5, 0.1, jrt.Double_valueOf(0.0012)))
	p.Add(Catalog_in("launcher.motor_count", "count", true, "Motors driving the flywheel.", 1, 4, jrt.Double_valueOf(2.0)))
	p.Add(Catalog_in("launcher.gear_ratio", "ratio", true, "Motor shaft speed / flywheel speed (0.5 = flywheel spins twice as fast as the motor).", 0.1, 10, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_in("launcher.motor_free_speed_rpm", "rpm", true, "Launcher motor free speed at its output shaft at nominal voltage.", 100, 30000, jrt.Double_valueOf(6000.0)))
	p.Add(Catalog_in("launcher.motor_stall_torque_nm", "N*m", true, "Launcher motor stall torque at its output shaft.", 0.01, 10, jrt.Double_valueOf(0.144)))
	p.Add(Catalog_in("launcher.motor_stall_current_a", "A", true, "Launcher motor stall current.", 0.5, 50, jrt.Double_valueOf(9.2)))
	p.Add(Catalog_in("launcher.motor_free_current_a", "A", true, "Launcher motor free current.", 0, 5, jrt.Double_valueOf(0.25)))
	p.Add(Catalog_in("launcher.motor_nominal_v", "V", false, "Voltage the launcher motor datasheet is quoted at.", 6, 14, jrt.Double_valueOf(12.0)))
	p.Add(Catalog_in("launcher.friction_torque_nm", "N*m", false, "Extra drag at the flywheel (belts, bearings) beyond the motors' own free current.", 0, 1, jrt.Double_valueOf(0.005)))
	p.Add(Catalog_in("launcher.kp_per_rpm", "duty/rpm", true, "Velocity controller proportional gain: power added per rpm below target (feedforward is computed from the motor model).", 0, 0.1, jrt.Double_valueOf(0.002)))
	p.Add(Catalog_in("launcher.voltage_compensation", "flag", false, "1 = feedforward scaled by 12 V / battery voltage, 0 = fixed.", 0, 1, jrt.Double_valueOf(0.0)))
	p.Add(Catalog_in("launcher.max_rpm", "rpm", true, "Highest flywheel speed the code will command.", 100, 30000, jrt.Double_valueOf(4500.0)))
	p.Add(Catalog_in("launcher.ready_tolerance_rpm", "rpm", true, "The code feeds a ball only when the flywheel is within this many rpm of target.", 1, 2000, jrt.Double_valueOf(100.0)))
	p.Add(Catalog_in("launcher.wait_for_ready", "flag", false, "1 = wait for the flywheel to be within tolerance before each feed, 0 = feed on a fixed interval.", 0, 1, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_in("launcher.feed_interval_s", "s", true, "Minimum time between consecutive balls in a burst (feeder speed).", 0.02, 3, jrt.Double_valueOf(0.25)))
	p.Add(Catalog_in("launcher.exit_height_m", "m", true, "Height of the ball center where it leaves the launcher.", 0.05, 1.5, jrt.Double_valueOf(0.35)))
	p.Add(Catalog_in("launcher.offset_forward_m", "m", false, "Launch point ahead of the robot center.", -0.5, 0.5, jrt.Double_valueOf(0.0)))
	p.Add(Catalog_in("launcher.offset_left_m", "m", false, "Launch point left of the robot center.", -0.5, 0.5, jrt.Double_valueOf(0.0)))
	p.Add(Catalog_in("launcher.hood_min_deg", "deg", true, "Lowest launch angle above horizontal the hood can set.", 0, 90, jrt.Double_valueOf(30.0)))
	p.Add(Catalog_in("launcher.hood_max_deg", "deg", true, "Highest launch angle above horizontal.", 0, 90, jrt.Double_valueOf(65.0)))
	p.Add(Catalog_in("launcher.hood_speed_dps", "deg/s", false, "How fast the hood moves.", 1, 2000, jrt.Double_valueOf(300.0)))
	p.Add(Catalog_in("launcher.has_turret", "flag", false, "1 = launcher aims with a turret, 0 = robot turns to aim.", 0, 1, jrt.Double_valueOf(1.0)))
	for b := range Catalog_BALLS.All() {
		B := jrt.String_toUpperCase(b)
		p.Add(Catalog_in("launcher."+jrt.Str(b)+".enabled", "flag", true, "1 = this launcher can fire "+B+"; 0 = unsupported (its shot inputs are not required).", 0, 1, jrt.Double_valueOf(1.0)))
		p.Add(Catalog_in("launcher."+jrt.Str(b)+".exit_speed_ratio", "fraction", true, B+" exit speed / flywheel surface speed. Measure with slow-motion video.", 0.05, 1, jrt.Double_valueOf(either(jrt.String_equals_String(b, "pollen"), 0.5, 0.45))))
		p.Add(Catalog_in("launcher."+jrt.Str(b)+".energy_loss_factor", "ratio", false, "Flywheel energy taken per "+B+" shot / ball kinetic energy (>= 1; spin, squish and slip).", 1, 5, jrt.Double_valueOf(1.6)))
	}
	p.Add(Catalog_der("launcher.spinup_time_s", "s", true, "Time from a stopped flywheel to max_rpm within tolerance, full battery."))
	p.Add(Catalog_der("launcher.hold_current_a", "A", false, "Battery current to hold the flywheel at max_rpm (for battery-drain models)."))
	for b := range Catalog_BALLS.All() {
		B := jrt.String_toUpperCase(b)
		p.Add(Catalog_der("launcher."+jrt.Str(b)+".rpm_drop_per_shot_rpm", "rpm", false, "Flywheel speed lost firing one "+B+" at max_rpm."))
		p.Add(Catalog_der("launcher."+jrt.Str(b)+".recovery_time_s", "s", true, "Time to win back 90% of the speed lost firing one "+B+" at max_rpm, full battery."))
		p.Add(Catalog_der("launcher."+jrt.Str(b)+".max_range_m", "m", false, "Farthest distance from which a "+B+" shot can still score in the HIVE CELL (searched up to the field diagonal)."))
	}
	p.Add(Catalog_in("turret.max_speed_dps", "deg/s", false, "Turret top slew speed.", 1, 3000, jrt.Double_valueOf(360.0)))
	p.Add(Catalog_in("turret.max_accel_dps2", "deg/s^2", false, "Turret acceleration.", 1, 50000, jrt.Double_valueOf(1800.0)))
	p.Add(Catalog_in("turret.coast_decel_dps2", "deg/s^2", false, "How fast the turret slows when the command drops but stays the same way (the servos coast, they only brake when reversed). Turret Autotuner.", 1, 50000, jrt.Double_valueOf(800.0)))
	p.Add(Catalog_in("turret.neutral_decel_dps2", "deg/s^2", false, "How fast the turret slows at 0 V. Turret Autotuner.", 1, 50000, jrt.Double_valueOf(1500.0)))
	p.Add(Catalog_in("turret.settle_time_s", "s", false, "Extra time to settle on target after a move.", 0, 2, jrt.Double_valueOf(0.08)))
	p.Add(Catalog_in("turret.range_deg", "deg", false, "Total turret travel.", 0, 720, jrt.Double_valueOf(270.0)))
	p.Add(Catalog_in("turret.ticks_per_degree", "ticks/deg", false, "Turret encoder ticks per turret degree (TeamCode ShooterConstants.TURRET_TICKS_PER_DEGREE).", 1, 2000, jrt.Double_valueOf(68.27)))
	p.Add(Catalog_in("turret.servo_speed_dps_per_v", "deg/s/V", false, "Turret speed per volt past friction, both CR servos together. Turret Autotuner gain / ticks per degree.", 1, 500, jrt.Double_valueOf(32.0)))
	p.Add(Catalog_meas("turret.servo_speed_bend", "", false, "How the turret's speed bends toward its top instead of rising straight: speed = s / (1 + (s / (servo_speed_bend_over x max_speed_dps))^bend)^(1/bend), s = servo_speed_dps_per_v x (volts - kinetic_friction_v). Empty = straight.", 0, 20, jrt.Double{}))
	p.Add(Catalog_meas("turret.servo_speed_bend_over", "ratio", false, "Where that bend heads, as a multiple of max_speed_dps.", 1, 10, jrt.Double{}))
	p.Add(Catalog_in("turret.servo_time_constant_s", "s", false, "How long the turret speed lags a voltage change (first-order time constant). Turret Autotuner.", 0.005, 1, jrt.Double_valueOf(0.06)))
	p.Add(Catalog_in("turret.servo_dead_time_s", "s", false, "Delay before a turret command starts acting while the turret is already moving (servo PWM + mechanism). Turret Autotuner, from braking.", 0, 0.3, jrt.Double_valueOf(0.035)))
	p.Add(Catalog_in("turret.servo_start_delay_s", "s", false, "From rest, how long a command past breakaway takes to get the turret moving (backlash, servo deadband). At least the dead time. Turret Autotuner.", 0, 0.5, jrt.Double_valueOf(0.035)))
	p.Add(Catalog_in("turret.kinetic_friction_v", "V", false, "Volts lost to friction while the turret slides. Turret Autotuner.", 0, 6, jrt.Double_valueOf(0.45)))
	p.Add(Catalog_in("turret.breakaway_friction_v", "V", false, "Volts needed to start the turret moving from rest. Turret Autotuner.", 0, 8, jrt.Double_valueOf(0.75)))
	p.Add(Catalog_in("turret.velocity_noise_dps", "deg/s", false, "Noise on the turret velocity the hub reports.", 0, 50, jrt.Double_valueOf(0.44)))
	p.Add(Catalog_in("turret.vibration_deg", "deg", false, "RMS turret shake with the flywheel at full speed (TunerTeleOp: TURRET_VIBRATION_RMS while holding, flywheel on).", 0, 10, jrt.Double_valueOf(0.3)))
	p.Add(Catalog_der("turret.step_overshoot_deg", "deg", false, "Overshoot on a 30 deg turret step with the robot's TurretController (sim turret)."))
	p.Add(Catalog_der("turret.spin_tracking_error_deg", "deg", false, "RMS turret aim error while the robot spins in place, real TurretController (sim turret)."))
	p.Add(Catalog_manual("ball.pollen.diameter_m", "m", "POLLEN diameter, about 2.8 in (Competition Manual 9.8). Balls vary.", 0.071))
	p.Add(Catalog_manual("ball.nectar.diameter_m", "m", "NECTAR diameter, about 3.6 in (Competition Manual 9.8). Balls vary.", 0.091))
	for b := range Catalog_BALLS.All() {
		B := jrt.String_toUpperCase(b)
		p.Add(Catalog_in("ball."+jrt.Str(b)+".mass_kg", "kg", true, B+" mass. Not in the manual: weigh a few on a kitchen scale.", 0.001, 0.5, jrt.Double_valueOf(either(jrt.String_equals_String(b, "pollen"), 0.02, 0.035))))
		p.Add(Catalog_in("ball."+jrt.Str(b)+".drag_coeff", "Cd", false, B+" drag coefficient (smooth ball about 0.5; holes/texture raise it).", 0.1, 2, jrt.Double_valueOf(0.5)))
		p.Add(Catalog_in("ball."+jrt.Str(b)+".lift_coeff", "Cl", false, B+" Magnus lift coefficient from spin: + = backspin (floats), - = topspin (dips), 0 = none.", -1, 1, jrt.Double_valueOf(0.0)))
		p.Add(Catalog_in("ball."+jrt.Str(b)+".floor_bounce", "fraction", false, B+" speed off the tiles / speed into them.", 0, 1, jrt.Double{}))
	}
	p.Add(Catalog_manual("target.cell.opening_width_m", "m", "HIVE CELL opening width, about 20 in (9.6.2).", 0.508))
	p.Add(Catalog_manual("target.cell.opening_height_m", "m", "HIVE CELL opening height, about 14 in (9.6.2).", 0.356))
	p.Add(Catalog_manual("target.cell.depth_m", "m", "HIVE CELL depth, about 12 in (9.6.2).", 0.305))
	p.Add(Catalog_manual("target.cell.spacing_m", "m", "Distance between the two CELLS on a HIVE, about 18.8 in (9.6.2).", 0.478))
	p.Add(Catalog_in("target.cell.opening_center_height_m", "m", true, "Height above the tiles of the center of the upward-facing CELL's opening. Not in the manual text: measure the field.", 0.3, 2.5, jrt.Double_valueOf(1.25)))
	p.Add(Catalog_in("target.cell.opening_tilt_deg", "deg", true, "How far the upward-facing CELL's opening tilts from facing straight up, toward the launching robot (0 = straight up, 90 = vertical).", 0, 90, jrt.Double_valueOf(20.0)))
	p.Add(Catalog_manual("target.flower.opening_diameter_m", "m", "FLOWER top opening, about 4 in (9.7).", 0.1015))
	p.Add(Catalog_manual("target.flower.opening_height_m", "m", "FLOWER top opening height above the tiles, about 21.5 in (9.7).", 0.546))
	p.Add(Catalog_manual("hive.pivot_height_m", "m", "HIVE pivot axis height above the tiles, 43.95 in (9.6.1).", 1.1165))
	p.Add(Catalog_manual("hive.frame_width_m", "m", "HIVE frame width, 49.46 in (9.6.1).", 1.2565))
	p.Add(Catalog_in("hive.pollen_to_tip", "count", true, "POLLEN that must land in the upward CELL before the HIVE tips (measure on a real HIVE).", 1, 40, jrt.Double_valueOf(4.0)))
	p.Add(Catalog_in("hive.nectar_to_tip", "count", true, "NECTAR that must land in the upward CELL before the HIVE tips.", 1, 16, jrt.Double_valueOf(2.0)))
	p.Add(Catalog_in("hive.tip_time_s", "s", false, "From the HIVE's first movement to the other stop. Balls shot into the CELL meanwhile fall out with the rest.", 0.1, 10, jrt.Double_valueOf(2.4)))
	p.Add(Catalog_in("hive.tip_fall_s", "s", false, "The last part of hive.tip_time_s, past level, when it falls. Before that it creeps.", 0.05, 5, jrt.Double_valueOf(0.75)))
	p.Add(Catalog_manual("field.size_m", "m", "Inside of the perimeter, 144 in square (9.2).", 3.6575))
	p.Add(Catalog_manual("field.tile_size_m", "m", "Foam tile size, 24 in (Competition Manual section 9).", 0.6095))
	p.Add(Catalog_manual("match.auto_s", "s", "AUTO period (10).", 30))
	p.Add(Catalog_manual("match.transition_s", "s", "Pause between AUTO and TELEOP (10).", 8))
	p.Add(Catalog_manual("match.teleop_s", "s", "TELEOP period (10).", 120))
	p.Add(Catalog_manual("match.flower_window_s", "s", "FLOWER scoring opens with this much time left (10).", 60))
	p.Add(Catalog_manual("game.pollen_total", "count", "POLLEN in a match (10).", 40))
	p.Add(Catalog_manual("game.nectar_per_alliance", "count", "NECTAR per alliance color (10).", 8))
	p.Add(Catalog_manual("game.preload_pollen_per_robot", "count", "POLLEN each robot starts with (10).", 4))
	p.Add(NewCatalog_Param("localization.method", "text", Catalog_Role_INPUT, false, "How the robot localizes, e.g. 'goBILDA Pinpoint, 2 pods + IMU' or 'drive encoders + IMU'.", Catalog_NA, Catalog_NA, jrt.Double{}, nil))
	p.Add(Catalog_in("localization.scale_error_std", "fraction", true, "1-sigma distance calibration error of the odometry (0.005 = 0.5%).", 0, 0.2, jrt.Double_valueOf(0.005)))
	p.Add(Catalog_in("localization.slip_std_per_sqrt_m", "m/sqrt(m)", true, "Random position error growth: 1-sigma error after 1 m of travel from slip and bumps.", 0, 0.2, jrt.Double_valueOf(0.008)))
	p.Add(Catalog_in("localization.gyro_bias_std_dps", "deg/s", true, "1-sigma gyro bias left after calibration.", 0, 1, jrt.Double_valueOf(0.005)))
	p.Add(Catalog_in("localization.gyro_noise_deg_per_sqrt_s", "deg/sqrt(s)", false, "Gyro random walk.", 0, 1, jrt.Double_valueOf(0.02)))
	p.Add(Catalog_in("localization.gyro_scale_std", "fraction", false, "1-sigma gyro scale error (heading error per degree turned).", 0, 0.1, jrt.Double_valueOf(0.002)))
	p.Add(Catalog_in("localization.pod_leak_std", "fraction", false, "1-sigma share of forward travel an odometry pod reads as sideways travel (and back) because it sits a little off square. bb pod-skew.", 0, 0.1, jrt.Double{}))
	p.Add(Catalog_in("localization.vision_std_m", "m", false, "1-sigma position error of an AprilTag relocalization. Empty = no vision correction.", 0, 1, jrt.Double{}))
	p.Add(Catalog_in("localization.vision_interval_s", "s", false, "Typical time between vision relocalizations.", 0.1, 200, jrt.Double{}))
	p.Add(Catalog_der("localization.position_error_after_match_m", "m", false, "RMS position error at the end of a full match of driving."))
	p.Add(Catalog_der("localization.heading_error_after_match_deg", "deg", false, "RMS heading error at the end of a full match."))
	p.Add(Catalog_meas("control.loop_time_ms", "ms", true, "Average control loop time (HardwareMonitor).", 0.5, 200, jrt.Double{}))
	p.Add(Catalog_meas("control.loop_time_p95_ms", "ms", false, "95th percentile loop time (HardwareMonitor).", 0.5, 500, jrt.Double{}))
	p.Add(Catalog_meas("control.logic_time_ms", "ms", true, "Time per loop spent in your own code (math, path following, telemetry), not counting hardware calls. HardwareMonitor: loop time minus hardware time. Or set by hand.", 0, 100, jrt.Double_valueOf(3.0)))
	p.Add(Catalog_meas("control.motor_read_ms", "ms", true, "Average time of one uncached motor read (position, velocity, current). With bulk caching most reads are nearly free and the first read per hub pays for the bulk read, so this is an average.", 0, 20, jrt.Double_valueOf(0.6)))
	p.Add(Catalog_meas("control.motor_reads_per_loop", "count", true, "Uncached motor reads per loop.", 0, 100, jrt.Double_valueOf(4.0)))
	p.Add(Catalog_meas("control.motor_write_ms", "ms", true, "Time of one motor write (setPower, setVelocity, ...) that actually goes to the hub.", 0, 20, jrt.Double_valueOf(1.2)))
	p.Add(Catalog_meas("control.motor_writes_per_loop", "count", true, "Motor writes per loop that reach the hub (skipping repeated identical writes lowers this).", 0, 100, jrt.Double_valueOf(4.0)))
	p.Add(Catalog_meas("control.servo_write_ms", "ms", false, "Time of one servo write that reaches the hub.", 0, 20, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_meas("control.servo_writes_per_loop", "count", false, "Servo writes per loop that reach the hub.", 0, 100, jrt.Double_valueOf(2.0)))
	p.Add(Catalog_meas("control.sensor_read_ms", "ms", true, "Time of one I2C sensor read (IMU, odometry computer, color, distance).", 0, 50, jrt.Double_valueOf(2.5)))
	p.Add(Catalog_meas("control.sensor_reads_per_loop", "count", true, "I2C sensor reads per loop.", 0, 50, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_meas("control.other_read_ms", "ms", false, "Time of one other read (digital, analog, touch, voltage sensor).", 0, 20, jrt.Double_valueOf(0.5)))
	p.Add(Catalog_meas("control.other_reads_per_loop", "count", false, "Other reads per loop.", 0, 50, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_meas("control.io_latency_cv", "fraction", false, "Scatter of single hardware calls: standard deviation / mean of one call's time.", 0, 3, jrt.Double_valueOf(0.3)))
	p.Add(Catalog_meas("control.loop_spike_prob", "fraction", false, "Share of loops that take far longer than usual (garbage collection, USB hiccups, slow telemetry). HardwareMonitor: loops over 2x the median.", 0, 0.5, jrt.Double_valueOf(0.005)))
	p.Add(Catalog_in("control.imu_rate_hz", "Hz", false, "How often the IMU updates its heading internally. Readings in between repeat the last value.", 1, 2000, jrt.Double_valueOf(100.0)))
	p.Add(Catalog_in("control.heading_kp", "power/rad", false, "Your turn-to-heading proportional gain (turn power per radian of error). Empty = the sim tunes one on a fast loop.", 0, 50, jrt.Double{}))
	p.Add(Catalog_in("control.heading_kd", "power/(rad/s)", false, "Your turn-to-heading derivative gain (power per rad/s of turn rate).", 0, 10, jrt.Double{}))
	p.Add(Catalog_in("control.drive_kp", "power/m", false, "Your drive-to-position proportional gain (power per meter of error). Empty = tuned by the sim.", 0, 100, jrt.Double{}))
	p.Add(Catalog_in("control.drive_kd", "power/(m/s)", false, "Your drive-to-position derivative gain (power per m/s).", 0, 20, jrt.Double{}))
	p.Add(Catalog_in("control.turn_tolerance_deg", "deg", false, "Heading error your code accepts as arrived.", 0.05, 20, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_in("control.drive_tolerance_m", "m", false, "Position error your code accepts as arrived.", 0.001, 0.5, jrt.Double_valueOf(0.02)))
	p.Add(Catalog_der("control.loop_time_model_ms", "ms", false, "Average loop time predicted from logic + reads + writes + randomness."))
	p.Add(Catalog_der("control.loop_time_model_p95_ms", "ms", false, "95th percentile of the predicted loop time."))
	p.Add(Catalog_der("control.turn_settle_time_s", "s", true, "Time for a 90 degree turn to settle within control.turn_tolerance_deg at this robot's loop timing."))
	p.Add(Catalog_der("control.turn_overshoot_deg", "deg", false, "Overshoot of that 90 degree turn."))
	p.Add(Catalog_der("control.drive_settle_time_s", "s", true, "Time for a 1 m move to settle within control.drive_tolerance_m at this robot's loop timing."))
	p.Add(Catalog_der("control.drive_end_error_m", "m", false, "RMS position error over the last 0.5 s of a 3 s run of the 1 m move (steady error or a limit cycle)."))
	p.Add(Catalog_der("control.pose_lag_ms", "ms", true, "Average age of the pose when the motors act on it (read delay + loop + sensor update). Moving at v m/s, the robot is v * lag further along than it thinks."))
	p.Add(Catalog_der("control.flywheel_rpm_error_std_rpm", "rpm", false, "Flywheel speed scatter at the moment balls are fed, caused by loop timing alone."))
	p.Add(Catalog_der("control.timer_overshoot_ms", "ms", false, "How late a time-based action ends on average (a 'wait 300 ms' ends at the first loop after 300 ms): E[T^2] / (2 E[T]) for loop time T."))
	p.Add(Catalog_der("control.min_reliable_pulse_ms", "ms", false, "Shortest sensor pulse (beam break, limit switch, color change) read once per loop that is caught 99% of the time."))
	p.Add(Catalog_in("launcher.velocity_on_hub", "flag", false, "1 = the flywheel velocity loop runs on the hub (setVelocity), 0 = your loop computes the power.", 0, 1, jrt.Double_valueOf(0.0)))
	p.Add(Catalog_in("launcher.hub_velocity_hz", "Hz", false, "How often the hub's own velocity loop updates (only with launcher.velocity_on_hub = 1). Not documented: estimate or measure.", 1, 2000, jrt.Double_valueOf(50.0)))
	p.Add(Catalog_in("localization.integrates_on_device", "flag", false, "1 = an odometry computer (goBILDA Pinpoint, SparkFun OTOS, ...) integrates the pose itself, so the loop only adds read delay; 0 = your loop integrates encoder changes.", 0, 1, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_in("localization.device_rate_hz", "Hz", false, "Update rate of the odometry computer (with localization.integrates_on_device = 1).", 1, 5000, jrt.Double_valueOf(1000.0)))
	p.Add(Catalog_in("localization.pose_exponential", "flag", false, "When your loop integrates: 1 = arc (pose exponential) integration, 0 = straight-line steps.", 0, 1, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_in("env.relative_humidity_pct", "%", true, "Relative humidity at the venue. Static build-up rises steeply below about 30%. Check the event's weather/HVAC or use a hygrometer.", 1, 100, jrt.Double_valueOf(30.0)))
	p.Add(Catalog_in("field.tile_thickness_m", "m", false, "Foam tile thickness (measure one).", 0.003, 0.05, jrt.Double_valueOf(0.016)))
	p.Add(Catalog_in("field.tile_permittivity", "ratio", false, "Relative permittivity of the foam tiles (EVA foam is mostly air: about 1.2-2).", 1, 5, jrt.Double_valueOf(1.4)))
	p.Add(Catalog_in("field.tile_surface_resistivity_ohm_at_40rh", "ohm/sq", false, "Surface resistivity of the tiles at 40% RH: how fast rubbed-on charge creeps sideways over the foam (measure with a surface resistance meter). Empty = charge stays where it was left.", 1e6, 1e18, jrt.Double_valueOf(1e13)))
	p.Add(Catalog_meas("esd.robot_capacitance_pf", "pF", false, "Capacitance of the robot frame to the floor. Empty = estimated from size and ground clearance (esd.robot_capacitance_estimate_pf).", 5, 2000, jrt.Double{}))
	p.Add(Catalog_in("esd.chassis_height_m", "m", true, "Height of the frame's underside above the tiles.", 0.002, 0.3, jrt.Double_valueOf(0.03)))
	p.Add(Catalog_in("esd.frame_area_fraction", "fraction", false, "Share of the robot's footprint that is metal facing the tiles (an open channel frame is about 0.3-0.6).", 0.05, 1, jrt.Double_valueOf(0.5)))
	p.Add(Catalog_in("esd.electronics_coupling_pf", "pF", true, "Capacitance between the electronics (battery negative, hubs, wires) and the frame. Long wire runs along the frame raise it.", 1, 10000, jrt.Double_valueOf(300.0)))
	p.Add(Catalog_in("esd.electronics_capacitance_pf", "pF", false, "Capacitance of the electronics to the floor, not through the frame.", 0.1, 1000, jrt.Double_valueOf(30.0)))
	p.Add(Catalog_in("esd.grounding_strap", "flag", true, "1 = a resistive grounding strap ties the frame to the electronics (REV Resistive Grounding Strap or equivalent), 0 = none.", 0, 1, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_in("esd.grounding_strap_ohm", "ohm", false, "Resistance of that strap. The REV Resistive Grounding Strap (REV-31-1269) is 470 ohm.", 1, 1e9, jrt.Double_valueOf(470.0)))
	p.Add(Catalog_in("esd.isolation_ohm_at_40rh", "ohm", false, "Leakage resistance frame-to-electronics without a strap, at 40% RH.", 1e6, 1e16, jrt.Double_valueOf(1e12)))
	p.Add(Catalog_in("esd.wheel_leak_ohm_at_40rh", "ohm", true, "Leakage resistance from the frame through the wheels and tiles to the floor at 40% RH. Measure: charge the robot, watch it decay with a field meter, R = decay time / capacitance.", 1e6, 1e16, jrt.Double_valueOf(1e11)))
	p.Add(Catalog_in("esd.leak_decades_per_10rh", "decades", false, "How many tenfold steps leakage resistance drops per +10% humidity (surface resistivity of plastics and foam).", 0, 3, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_in("esd.drive_charge_nc_per_m_at_40rh", "nC/m", true, "Charge the frame gains per meter of driving at 40% RH (wheel rollers rubbing the tiles; FTC docs: wheels end up positive, tiles negative). Measure: drive a known distance, read the frame voltage with a field meter, Q = C * V.", 0, 1000, jrt.Double_valueOf(8.0)))
	p.Add(Catalog_in("esd.slide_charge_factor", "ratio", false, "Extra charging when rollers slide (strafing, turning) compared with rolling straight.", 0, 10, jrt.Double_valueOf(2.0)))
	p.Add(Catalog_in("esd.slip_charge_factor", "ratio", false, "Charging per meter of wheel slip (wheels spinning or skidding on the tiles when the motors push harder than traction holds: pushing walls and robots, full-power starts and stops) compared with a meter rolled. This is how current draw feeds static.", 0, 30, jrt.Double_valueOf(3.0)))
	p.Add(Catalog_in("esd.charge_humidity_scale_pct", "%", false, "Charging falls by a factor e for every this many % of humidity above 40% (and rises below).", 1, 100, jrt.Double_valueOf(15.0)))
	p.Add(Catalog_in("esd.antistatic_factor", "fraction", false, "Field treated with anti-static spray: multiplies charging and tile charge lifetime (1 = untreated).", 0.01, 1, jrt.Double_valueOf(1.0)))
	p.Add(Catalog_in("esd.intake_charge_nc_per_ball", "nC", false, "Charge the robot gains per game element it intakes (rollers rubbing the ball).", 0, 1000, jrt.Double_valueOf(2.0)))
	p.Add(Catalog_in("esd.wall_hit_charge_nc", "nC", false, "Charge from hitting a plastic wall panel at 1 m/s (contact charging, scales with speed).", 0, 1000, jrt.Double_valueOf(5.0)))
	p.Add(Catalog_in("esd.corona_onset_kv", "kV", false, "Frame voltage where sharp edges start leaking charge into the air (corona), capping the voltage.", 1, 100, jrt.Double_valueOf(15.0)))
	p.Add(Catalog_in("esd.corona_bleed_s", "s", false, "How fast corona bleeds the excess above the onset voltage.", 0.001, 100, jrt.Double_valueOf(0.1)))
	p.Add(Catalog_in("esd.internal_breakdown_v", "V", true, "Electronics-to-frame voltage that arcs inside the robot (motor cases, cable shields, screw heads near boards).", 50, 50000, jrt.Double_valueOf(1500.0)))
	p.Add(Catalog_in("esd.coupling_fraction", "fraction", true, "Share of an outside discharge's energy that reaches the electronics (wiring layout, shielding).", 0, 1, jrt.Double_valueOf(0.02)))
	p.Add(Catalog_in("esd.spark_impedance_ohm", "ohm", false, "Discharge path impedance, for the peak current estimate.", 1, 10000, jrt.Double_valueOf(100.0)))
	p.Add(Catalog_in("esd.perimeter_capacitance_pf", "pF", true, "Capacitance of the field perimeter's metal to the floor.", 10, 100000, jrt.Double_valueOf(400.0)))
	p.Add(Catalog_in("esd.perimeter_leak_ohm_at_40rh", "ohm", true, "Leakage from the perimeter metal to the floor at 40% RH (feet, floor).", 1e6, 1e16, jrt.Double_valueOf(2e10)))
	p.Add(Catalog_in("esd.tile_decay_s_at_40rh", "s", true, "Time for charge rubbed onto the tiles to fall to 37% at 40% RH.", 0.1, 1e6, jrt.Double_valueOf(300.0)))
	p.Add(Catalog_in("esd.metal_contact_fraction", "fraction", true, "Share of wall hits where robot metal touches perimeter metal (the rest hit plastic panels).", 0, 1, jrt.Double_valueOf(0.3)))
	p.Add(Catalog_in("esd.metal_element_capacitance_pf", "pF", false, "Capacitance of metal field structures robots touch (lumped). Empty = none.", 1, 100000, jrt.Double_valueOf(100.0)))
	p.Add(Catalog_in("esd.metal_element_leak_ohm_at_40rh", "ohm", false, "Leakage of those structures to the floor at 40% RH.", 1e6, 1e16, jrt.Double_valueOf(1e11)))
	p.Add(Catalog_in("esd.other_robot_spread", "log-sigma", false, "How much other robots' charging varies from yours (lognormal sigma).", 0, 3, jrt.Double_valueOf(0.5)))
	p.Add(Catalog_in("esd.other_robot_strap_fraction", "fraction", false, "Share of other robots with a grounding strap.", 0, 1, jrt.Double_valueOf(0.5)))
	p.Add(Catalog_der("esd.robot_capacitance_estimate_pf", "pF", false, "Frame capacitance estimated from size, ground clearance and tiles."))
	p.Add(Catalog_der("esd.charge_generated_uc_per_match", "uC", false, "Charge this robot separates per match (rolling, sliding, wheel slip, intaking, wall contact), average."))
	p.Add(Catalog_der("esd.slip_charge_share", "fraction", false, "Share of that charge from wheel slip: high current pushing and launching."))
	p.Add(Catalog_der("esd.peak_robot_kv", "kV", true, "Typical (median) highest frame voltage in a match at this humidity."))
	p.Add(Catalog_der("esd.discharges_per_match", "count", true, "Discharges to/from the frame per match (perimeter metal, other robots, metal elements), above 1 microjoule."))
	p.Add(Catalog_der("esd.discharge_energy_p95_mj", "mJ", false, "95th percentile energy of one discharge."))
	p.Add(Catalog_der("esd.internal_arcs_per_match", "count", false, "Arcs between electronics and frame per match."))
	p.Add(Catalog_der("esd.perimeter_kv_end_of_day", "kV", false, "Field perimeter voltage right after the last match of a competition day (median)."))
	p.Add(Catalog_in("robot.contact_time_ms", "ms", false, "How long a hit lasts (stiff aluminum about 5-15 ms, foam bumpers longer). Shorter = harder shock.", 0.5, 200, jrt.Double_valueOf(12.0)))
	p.Add(Catalog_in("robot.wall_restitution", "fraction", false, "Bounce off a wall: rebound speed / impact speed.", 0, 1, jrt.Double_valueOf(0.2)))
	p.Add(Catalog_in("driver.wall_hits_per_match", "count", true, "Wall hits per match (deliberate squaring up, ramming, misses).", 0, 200, jrt.Double_valueOf(6.0)))
	p.Add(Catalog_in("driver.wall_push_s", "s", false, "How long the drive keeps pushing after hitting a wall or robot (stalled motors).", 0, 10, jrt.Double_valueOf(0.6)))
	p.Add(Catalog_in("driver.robot_contacts_per_match", "count", true, "Contacts with other robots per match.", 0, 200, jrt.Double_valueOf(4.0)))
	p.Add(Catalog_in("driver.intakes_per_match", "count", false, "Game elements intaken per match.", 0, 200, jrt.Double_valueOf(20.0)))
	p.Add(Catalog_in("driver.metal_element_contacts_per_match", "count", false, "Touches of metal field structures per match.", 0, 200, jrt.Double_valueOf(2.0)))
	p.Add(Catalog_in("electrical.brownout_hold_ms", "ms", false, "How long the voltage must stay under a reset threshold before a device resets.", 0.1, 1000, jrt.Double_valueOf(2.0)))
	p.Add(Catalog_in("electrical.didt_window_ms", "ms", false, "Window for measuring how fast current changes (surge / drop).", 1, 100, jrt.Double_valueOf(4.0)))
	p.Add(Catalog_der("electrical.min_bus_v", "V", true, "Lowest battery voltage in a match (5th percentile over simulated matches)."))
	p.Add(Catalog_der("electrical.peak_current_a", "A", false, "Highest total current in a match (median over matches)."))
	p.Add(Catalog_der("electrical.peak_surge_a_per_ms", "A/ms", false, "Fastest current rise in a match (median over matches)."))
	p.Add(Catalog_der("electrical.peak_drop_a_per_ms", "A/ms", false, "Fastest current drop in a match (median over matches)."))
	p.Add(Catalog_der("electrical.peak_impact_g", "g", false, "Hardest impact in a match (median over matches)."))
	p.Add(Catalog_der("electrical.brownouts_per_match", "count", false, "Dips below the highest reset threshold of any device per match."))
	p.Add(Catalog_in("disconnect.fragility_spread", "log-sigma", false, "Spread of every 'stress at which 50% fail' below: probability = Phi(ln(stress / stress50) / spread).", 0.05, 5, jrt.Double_valueOf(0.6)))
	for m := range Catalog_DISCONNECT_MODES.All() {
		id := m[0]
		pre := "disconnect." + jrt.Str(id) + "."
		p.Add(Catalog_in(pre+"esd_energy_50_mj", "mJ", false, "Discharge energy reaching the electronics at which this fails half the time. Empty = not affected by static.", 1e-6, 1e4, Catalog_pick(id, jrt.Double_valueOf(1.0), jrt.Double_valueOf(0.5), jrt.Double_valueOf(0.25), jrt.Double_valueOf(0.4), jrt.Double_valueOf(3.0))))
		p.Add(Catalog_in(pre+"brownout_v", "V", false, "Battery voltage under which this resets. Empty = not affected by brownouts. REV specifies 8 V as the hubs' minimum operating input; the actual reset point is lower and not published, so measure it.", 1, 15, Catalog_pick(id, jrt.Double_valueOf(7.0), jrt.Double_valueOf(7.0), jrt.Double{}, jrt.Double_valueOf(7.5), jrt.Double{})))
		p.Add(Catalog_in(pre+"impact_g_50", "g", false, "Impact at which a connector/cable for this lets go half the time. Empty = not affected by hits.", 1, 1000, Catalog_pick(id, jrt.Double_valueOf(400.0), jrt.Double_valueOf(250.0), jrt.Double_valueOf(300.0), jrt.Double_valueOf(150.0), jrt.Double{})))
		p.Add(Catalog_in(pre+"surge_50_a_per_ms", "A/ms", false, "Current rise rate at which this glitches half the time (ground bounce, EMI). Empty = not affected.", 0.01, 1000, Catalog_pick(id, jrt.Double_valueOf(120.0), jrt.Double_valueOf(120.0), jrt.Double_valueOf(120.0), jrt.Double{}, jrt.Double{})))
		p.Add(Catalog_in(pre+"drop_50_a_per_ms", "A/ms", false, "Current drop rate (motors cut off, braking) at which this glitches half the time. Empty = not affected.", 0.01, 1000, Catalog_pick(id, jrt.Double_valueOf(150.0), jrt.Double_valueOf(150.0), jrt.Double_valueOf(150.0), jrt.Double{}, jrt.Double{})))
		p.Add(Catalog_in(pre+"emi_rate_per_min_at_40a", "1/min", false, "Glitches per minute while the robot draws 40 A (motor noise; scales with current squared). Empty = none.", 0, 100, Catalog_pick(id, jrt.Double{}, jrt.Double{}, jrt.Double_valueOf(0.02), jrt.Double{}, jrt.Double{})))
		p.Add(Catalog_in(pre+"random_rate_per_min", "1/min", false, "Unexplained failures per minute (radio interference, software). Empty = none.", 0, 100, Catalog_pick(id, jrt.Double{}, jrt.Double{}, jrt.Double{}, jrt.Double{}, jrt.Double_valueOf(0.004))))
		p.Add(Catalog_der(pre+"per_match", "count", false, "Expected "+jrt.String_replace_char_char(id, '_', ' ')+" events per match. "+jrt.Str(m[1])))
	}
	p.Add(Catalog_der("disconnect.prob_per_match", "fraction", true, "Chance of at least one disconnect of any kind in a match at this humidity."))
	p.Add(Catalog_der("disconnect.downtime_s_per_match", "s", true, "Expected seconds per match the robot is fully stopped (Control Hub reboot or Wi-Fi drop)."))
	p.Add(Catalog_der("disconnect.partial_downtime_s_per_match", "s", false, "Expected seconds per match with part of the robot down (Expansion Hub, I2C sensor or camera)."))
	p.Add(Catalog_meas("disconnect.measured_per_match", "count", false, "Disconnects per match from your log (profile import-disconnects).", 0, 100, jrt.Double{}))
	p.Add(Catalog_meas("disconnect.measured_prob_per_match", "fraction", false, "Share of logged matches with at least one disconnect.", 0, 1, jrt.Double{}))
	p.Add(Catalog_in("event.matches_per_field", "count", false, "Matches one field runs in a day.", 1, 500, jrt.Double_valueOf(40.0)))
	p.Add(Catalog_in("event.match_cycle_min", "min", false, "Time from one match start to the next on the same field.", 2.7, 60, jrt.Double_valueOf(7.0)))
	p.Add(Catalog_in("event.field_grounded", "flag", false, "1 = the field perimeter is tied to building ground (its charge drains fast), 0 = floating.", 0, 1, jrt.Double_valueOf(0.0)))
	params = jrt.Collections_unmodifiableList(p)

	c := jrt.NewArrayList[*Catalog_Curve]()
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("drive.speed_vs_time", "time", "s", "forward speed", "m/s", Catalog_Role_DERIVED, false, "Speed from rest at full power, full battery."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("drive.current_vs_time", "time", "s", "drive current", "A", Catalog_Role_DERIVED, false, "Total drive motor current from rest at full power."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("drive.current_vs_speed", "forward speed", "m/s", "drive current", "A", Catalog_Role_DERIVED, true, "Total drive current at full power vs speed (current falls as the robot speeds up)."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("drive.time_to_distance", "distance", "m", "time", "s", Catalog_Role_DERIVED, true, "Fastest stop-to-stop time driving forward (accelerate, then brake). Physics limit: multiply by drive.path_overhead_factor for real paths."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("drive.strafe_time_to_distance", "distance", "m", "time", "s", Catalog_Role_DERIVED, true, "Fastest stop-to-stop time strafing sideways."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("drive.time_to_turn", "angle", "deg", "time", "s", Catalog_Role_DERIVED, true, "Fastest stop-to-stop time turning in place."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("drive.top_speed_vs_battery_v", "battery resting voltage", "V", "top speed", "m/s", Catalog_Role_DERIVED, true, "How top speed falls as the battery drains."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("drive.max_accel_vs_battery_v", "battery resting voltage", "V", "peak acceleration", "m/s^2", Catalog_Role_DERIVED, true, "How peak acceleration falls as the battery drains."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("battery.voltage_vs_current", "total current", "A", "battery voltage", "V", Catalog_Role_MEASURED, true, "Battery terminal voltage vs total current (sag), binned from HardwareMonitor sessions."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("battery.voltage_vs_match_time", "match time", "s", "battery voltage", "V", Catalog_Role_MEASURED, false, "Battery voltage through a logged session."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("launcher.rpm_vs_time", "time", "s", "flywheel speed", "rpm", Catalog_Role_DERIVED, false, "Spin-up from stopped to max_rpm, full battery."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("launcher.spinup_time_vs_battery_v", "battery resting voltage", "V", "spin-up time", "s", Catalog_Role_DERIVED, false, "Spin-up time to max_rpm vs battery."))
	for b := range Catalog_BALLS.All() {
		B := jrt.String_toUpperCase(b)
		c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("launcher."+jrt.Str(b)+".exit_speed_vs_rpm", "flywheel speed", "rpm", "exit speed", "m/s", Catalog_Role_DERIVED, false, B+" exit speed vs flywheel speed."))
		c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("launcher."+jrt.Str(b)+".target_rpm_vs_distance", "distance to CELL", "m", "flywheel speed", "rpm", Catalog_Role_DERIVED, true, "Flywheel speed to command for a "+B+" shot into the upward HIVE CELL (the shooting lookup table)."))
		c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("launcher."+jrt.Str(b)+".hood_vs_distance", "distance to CELL", "m", "launch angle", "deg", Catalog_Role_DERIVED, true, "Hood angle to use at each distance for "+B+"."))
		c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("launcher."+jrt.Str(b)+".make_prob_vs_distance", "distance to CELL", "m", "make probability", "fraction", Catalog_Role_DERIVED, true, "Chance one "+B+" shot scores from a rested flywheel. y_std = standard error."))
		c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("launcher."+jrt.Str(b)+".burst_make_prob_vs_distance", "distance to CELL", "m", "make probability", "fraction", Catalog_Role_DERIVED, true, "Average chance per ball when firing a full load of "+B+" back to back."))
		c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("launcher."+jrt.Str(b)+".measured_make_prob_vs_distance", "distance to CELL", "m", "make probability", "fraction", Catalog_Role_MEASURED, false, "Make rate of logged real single "+B+" shots, 0.25 m bins (n = shots per bin). Prefer over the sim curve where n is large."))
		c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("launcher."+jrt.Str(b)+".measured_burst_make_prob_vs_distance", "distance to CELL", "m", "make probability", "fraction", Catalog_Role_MEASURED, false, "Make rate of logged real "+B+" shots fired in bursts, 0.25 m bins."))
		c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("launcher."+jrt.Str(b)+".recovery_time_vs_battery_v", "battery resting voltage", "V", "recovery time", "s", Catalog_Role_DERIVED, false, "Flywheel recovery after one "+B+" shot vs battery."))
		c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("launcher."+jrt.Str(b)+".burst_time_vs_battery_v", "battery resting voltage", "V", "burst time", "s", Catalog_Role_DERIVED, true, "Time to fire a full load of "+B+" (first ball to last) vs battery, from a flywheel already at speed."))
	}
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("turret.time_to_turn", "angle", "deg", "time", "s", Catalog_Role_DERIVED, false, "Turret move + settle time."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("localization.position_error_vs_distance", "distance driven", "m", "position error (RMS)", "m", Catalog_Role_DERIVED, true, "How far off the believed position is after driving a distance (no vision fixes unless configured)."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("localization.position_error_vs_time", "time", "s", "position error (RMS)", "m", Catalog_Role_DERIVED, true, "Position error through a match of typical driving."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("localization.heading_error_vs_time", "time", "s", "heading error (RMS)", "deg", Catalog_Role_DERIVED, true, "Heading error through a match of typical driving."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("localization.measured_position_error_vs_distance", "distance driven", "m", "position error (RMS)", "m", Catalog_Role_MEASURED, false, "From logged real pose checks (profile import-poses), 0.5 m bins."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("localization.measured_position_error_vs_time", "time", "s", "position error (RMS)", "m", Catalog_Role_MEASURED, false, "From logged real pose checks, 10 s bins."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("control.loop_time_vs_sensor_reads", "I2C sensor reads per loop", "count", "average loop time", "ms", Catalog_Role_DERIVED, false, "What-if: loop time if you read more or fewer I2C sensors per loop."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("control.loop_time_vs_motor_writes", "motor writes per loop", "count", "average loop time", "ms", Catalog_Role_DERIVED, false, "What-if: loop time with more or fewer motor writes per loop."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("control.turn_settle_time_vs_loop_ms", "average loop time", "ms", "settle time", "s", Catalog_Role_DERIVED, true, "90 degree turn settle time vs loop time (jitter scaled like this robot's). y_std = spread over runs."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("control.turn_overshoot_vs_loop_ms", "average loop time", "ms", "overshoot", "deg", Catalog_Role_DERIVED, false, "90 degree turn overshoot vs loop time."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("control.drive_settle_time_vs_loop_ms", "average loop time", "ms", "settle time", "s", Catalog_Role_DERIVED, true, "1 m move settle time vs loop time."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("control.drive_end_error_vs_loop_ms", "average loop time", "ms", "position error", "m", Catalog_Role_DERIVED, false, "RMS error over the last 0.5 s of a 3 s run of the 1 m move vs loop time."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("control.flywheel_rpm_error_vs_loop_ms", "average loop time", "ms", "rpm error (std)", "rpm", Catalog_Role_DERIVED, false, "Flywheel speed scatter when balls are fed vs loop time."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("control.flywheel_burst_time_vs_loop_ms", "average loop time", "ms", "burst time", "s", Catalog_Role_DERIVED, false, "Time from the first to the last ball of a full load vs loop time (the ready check runs once per loop)."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("control.odometry_error_per_m_vs_loop_ms", "average loop time", "ms", "position error per meter", "m/m", Catalog_Role_DERIVED, false, "Pose integration error from integrating once per loop while turning (only when your loop integrates odometry)."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("control.missed_event_prob_vs_pulse_ms", "pulse length", "ms", "chance of missing it", "fraction", Catalog_Role_DERIVED, false, "Chance that a short sensor pulse falls between two reads, at this robot's loop timing: E[max(0, T - w)] / E[T]."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("control.pose_lag_vs_loop_ms", "average loop time", "ms", "pose age when used", "ms", Catalog_Role_DERIVED, true, "How old the pose is when the motors act on it."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("esd.robot_kv_vs_match_time", "match time", "s", "frame voltage (median |V|)", "kV", Catalog_Role_DERIVED, true, "How the frame charges through a match at this humidity. y_std = spread between matches."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("esd.charging_rate_vs_battery_current", "total battery current", "A", "charging rate", "nC/s", Catalog_Role_DERIVED, false, "How fast the frame charges at each level of current draw: hard pushing and launching make the wheels slip. y_std = spread, n = 10 ms samples."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("esd.peak_robot_kv_vs_humidity", "relative humidity", "%", "peak frame voltage (median)", "kV", Catalog_Role_DERIVED, true, "Highest frame voltage per match vs humidity."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("esd.discharges_per_match_vs_humidity", "relative humidity", "%", "discharges per match", "count", Catalog_Role_DERIVED, false, "Discharges per match vs humidity."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("esd.perimeter_kv_vs_event_time", "time since the first match", "h", "perimeter voltage", "kV", Catalog_Role_DERIVED, false, "Field perimeter voltage through a competition day."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("esd.tile_charge_uc_vs_event_time", "time since the first match", "h", "net tile charge", "uC", Catalog_Role_DERIVED, false, "Net charge left on the tiles through a competition day."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("electrical.min_bus_v_vs_battery_v", "battery resting voltage", "V", "lowest voltage in a match", "V", Catalog_Role_DERIVED, true, "How low the battery dips during a match vs its resting voltage."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("disconnect.prob_per_match_vs_humidity", "relative humidity", "%", "chance of a disconnect", "fraction", Catalog_Role_DERIVED, true, "Chance of at least one disconnect per match vs humidity, as built."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("disconnect.prob_per_match_vs_humidity_with_strap", "relative humidity", "%", "chance of a disconnect", "fraction", Catalog_Role_DERIVED, false, "Same with a grounding strap installed."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("disconnect.prob_per_match_vs_humidity_no_strap", "relative humidity", "%", "chance of a disconnect", "fraction", Catalog_Role_DERIVED, false, "Same without a grounding strap."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("disconnect.rate_vs_match_time", "match time", "s", "disconnects per minute", "1/min", Catalog_Role_DERIVED, false, "When in a match disconnects happen (static builds up, so later is worse)."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("disconnect.prob_vs_event_match", "match number on the field that day", "count", "chance of a disconnect", "fraction", Catalog_Role_DERIVED, false, "Chance per match through a competition day (field charge carries over)."))
	c.Add(Catalog_curve_String_String_String_String_String_Role_boolean_String("disconnect.measured_prob_vs_humidity", "relative humidity", "%", "share of matches with a disconnect", "fraction", Catalog_Role_MEASURED, false, "From your disconnect log, 10% humidity bins (n = matches)."))
	curves = jrt.Collections_unmodifiableList(c)

	s := jrt.NewArrayList[*Catalog_Surface]()
	s.Add(NewCatalog_Surface("drive.time_to_distance_vs_battery", "distance", "m", "battery resting voltage", "V", "time", "s", Catalog_Role_DERIVED, false, "Stop-to-stop forward time by distance and battery."))
	for b := range Catalog_BALLS.All() {
		B := jrt.String_toUpperCase(b)
		s.Add(NewCatalog_Surface("launcher."+jrt.Str(b)+".burst_make_prob_vs_distance_battery", "distance to CELL", "m", "battery resting voltage", "V", "make probability", "fraction", Catalog_Role_DERIVED, true, "Average chance per "+B+" in a full burst, by distance and battery (low battery = slower recovery = weaker later shots)."))
	}
	s.Add(NewCatalog_Surface("control.turn_settle_time_vs_loop_jitter", "average loop time", "ms", "loop time jitter (std)", "ms", "settle time", "s", Catalog_Role_DERIVED, false, "90 degree turn settle time by average loop time and loop-to-loop randomness."))
	surfaces = jrt.Collections_unmodifiableList(s)

	d := jrt.NewArrayList[*Catalog_Dist]()
	d.Add(NewCatalog_Dist("launcher.rpm_error", "rpm", "shot", Catalog_Role_INPUT, true, "Flywheel speed error when a ball is fed (actual - target), beyond what the sim already models.", "normal", jrt.Double_valueOf(0.0), jrt.Double_valueOf(40.0)))
	d.Add(NewCatalog_Dist("launcher.hood_error_deg", "deg", "shot", Catalog_Role_INPUT, false, "Hood angle error at the shot.", "normal", jrt.Double_valueOf(0.0), jrt.Double_valueOf(0.5)))
	d.Add(NewCatalog_Dist("launcher.exit_speed_variation", "fraction", "shot", Catalog_Role_INPUT, true, "Ball-to-ball exit speed scatter as a fraction (ball size, wear).", "normal", jrt.Double_valueOf(0.0), jrt.Double_valueOf(0.02)))
	d.Add(NewCatalog_Dist("launcher.exit_angle_variation_deg", "deg", "shot", Catalog_Role_INPUT, false, "Ball-to-ball launch angle scatter.", "normal", jrt.Double_valueOf(0.0), jrt.Double_valueOf(1.0)))
	d.Add(NewCatalog_Dist("turret.aim_error_deg", "deg", "shot", Catalog_Role_INPUT, true, "Yaw aim error at the moment of the shot.", "normal", jrt.Double_valueOf(0.0), jrt.Double_valueOf(1.0)))
	d.Add(NewCatalog_Dist("localization.pose_error_m", "m", "shot", Catalog_Role_DERIVED, true, "Error of the robot's believed position when it shoots, per axis (from the localization sim).", jrt.NullString, jrt.Double{}, jrt.Double{}))
	d.Add(NewCatalog_Dist("localization.heading_error_deg", "deg", "shot", Catalog_Role_DERIVED, false, "Error of the robot's believed heading when it shoots (from the localization sim); turns into aim error.", jrt.NullString, jrt.Double{}, jrt.Double{}))
	d.Add(NewCatalog_Dist("drive.path_end_error_m", "m", "move", Catalog_Role_INPUT, false, "Distance between where a path should end and where the robot stops.", "normal", jrt.Double_valueOf(0.0), jrt.Double_valueOf(0.03)))
	d.Add(NewCatalog_Dist("control.loop_time_ms", "ms", "loop", Catalog_Role_MEASURED, true, "Loop time distribution from HardwareMonitor (empirical samples).", jrt.NullString, jrt.Double{}, jrt.Double{}))
	d.Add(NewCatalog_Dist("control.loop_jitter_ms", "ms", "loop", Catalog_Role_MEASURED, false, "Random loop-to-loop variation on top of the logic time (OS scheduling, telemetry). HardwareMonitor: spread around the running median.", "normal", jrt.Double_valueOf(0.0), jrt.Double_valueOf(1.0)))
	d.Add(NewCatalog_Dist("control.loop_spike_ms", "ms", "spike", Catalog_Role_MEASURED, false, "Extra time of a spike loop (see control.loop_spike_prob).", "lognormal", jrt.Double_valueOf(25.0), jrt.Double_valueOf(15.0)))
	d.Add(NewCatalog_Dist("control.flywheel_rpm_error_from_loop", "rpm", "shot", Catalog_Role_DERIVED, false, "Flywheel speed error at the feed caused by loop timing (from the loop sim). Added to launcher.rpm_error unless that one is measured.", jrt.NullString, jrt.Double{}, jrt.Double{}))
	d.Add(NewCatalog_Dist("driver.wall_hit_speed_mps", "m/s", "hit", Catalog_Role_INPUT, false, "Speed into the wall on a hit.", "lognormal", jrt.Double_valueOf(0.8), jrt.Double_valueOf(0.4)))
	d.Add(NewCatalog_Dist("driver.robot_contact_speed_mps", "m/s", "contact", Catalog_Role_INPUT, false, "Closing speed when touching another robot.", "lognormal", jrt.Double_valueOf(0.7), jrt.Double_valueOf(0.4)))
	d.Add(NewCatalog_Dist("esd.discharge_energy_mj", "mJ", "discharge", Catalog_Role_DERIVED, false, "Energy of one discharge to/from the frame (lognormal fit).", jrt.NullString, jrt.Double{}, jrt.Double{}))
	for m := range Catalog_DISCONNECT_MODES.All() {
		id := m[0]
		var mean float64
		if jrt.String_equals_String(id, "control_hub_reboot") {
			mean = 25
		} else if jrt.String_equals_String(id, "expansion_hub_drop") {
			mean = 2
		} else if jrt.String_equals_String(id, "i2c_lockup") {
			mean = 5
		} else {
			mean = float64(either[int32](jrt.String_equals_String(id, "usb_camera_drop"), 4, 6))
		}
		d.Add(NewCatalog_Dist("disconnect."+jrt.Str(id)+".outage_s", "s", "event", Catalog_Role_INPUT, false, "How long a "+jrt.String_replace_char_char(id, '_', ' ')+" lasts until everything works again. "+jrt.Str(m[1]), "lognormal", jrt.Double_valueOf(mean), jrt.Double_valueOf(mean*0.5)))
	}
	d.Add(NewCatalog_Dist("disconnect.measured_outage_s", "s", "event", Catalog_Role_MEASURED, false, "Outage lengths from your disconnect log.", jrt.NullString, jrt.Double{}, jrt.Double{}))
	d.Add(NewCatalog_Dist("driver.reaction_time_s", "s", "decision", Catalog_Role_INPUT, false, "Driver reaction / decision delay in TELEOP.", "lognormal", jrt.Double_valueOf(0.35), jrt.Double_valueOf(0.15)))
	dists = jrt.Collections_unmodifiableList(d)

	a := jrt.NewArrayList[*Catalog_Action]()
	a.Add(NewCatalog_Action("intake.pollen_floor", Catalog_Role_INPUT, true, "Collect one POLLEN off the floor once the robot is lined up with it.", jrt.Double_valueOf(0.6), jrt.Double_valueOf(0.25), jrt.Double_valueOf(0.9)))
	a.Add(NewCatalog_Action("intake.pollen_flower_bottom", Catalog_Role_INPUT, false, "Pull one POLLEN out of a FLOWER's bottom retrieval opening.", jrt.Double_valueOf(1.5), jrt.Double_valueOf(0.5), jrt.Double_valueOf(0.8)))
	a.Add(NewCatalog_Action("intake.nectar", Catalog_Role_INPUT, true, "Collect one NECTAR once lined up with it.", jrt.Double_valueOf(0.8), jrt.Double_valueOf(0.3), jrt.Double_valueOf(0.85)))
	a.Add(NewCatalog_Action("launcher.aim", Catalog_Role_INPUT, true, "Settle aim (turret/drive + hood) once at the shooting spot.", jrt.Double_valueOf(0.3), jrt.Double_valueOf(0.1), jrt.Double_valueOf(1.0)))
	a.Add(NewCatalog_Action("launcher.spinup_from_idle", Catalog_Role_DERIVED, false, "Flywheel from stopped to shooting speed (from the launcher sim).", jrt.Double{}, jrt.Double{}, jrt.Double{}))
	a.Add(NewCatalog_Action("flower.place_nectar", Catalog_Role_INPUT, true, "Place one NECTAR into the top of a FLOWER once lined up.", jrt.Double_valueOf(1.5), jrt.Double_valueOf(0.5), jrt.Double_valueOf(0.85)))
	a.Add(NewCatalog_Action("flower.place_pollen", Catalog_Role_INPUT, false, "Place one POLLEN into the top of a FLOWER once lined up.", jrt.Double_valueOf(1.2), jrt.Double_valueOf(0.4), jrt.Double_valueOf(0.85)))
	a.Add(NewCatalog_Action("garden.place_pollen", Catalog_Role_INPUT, false, "Drop one POLLEN into a GARDEN.", jrt.Double_valueOf(0.5), jrt.Double_valueOf(0.2), jrt.Double_valueOf(0.95)))
	a.Add(NewCatalog_Action("auto.leave", Catalog_Role_INPUT, false, "Get off the wall at the start of AUTO.", jrt.Double_valueOf(0.5), jrt.Double_valueOf(0.1), jrt.Double_valueOf(0.99)))
	a.Add(NewCatalog_Action("park.loading_zone", Catalog_Role_INPUT, false, "Final move into the LOADING ZONE (excluding the drive there).", jrt.Double_valueOf(0.5), jrt.Double_valueOf(0.2), jrt.Double_valueOf(0.97)))
	actions = jrt.Collections_unmodifiableList(a)
	return
}

type Catalog_Role struct {
	jrt.Enum
}

var (
	Catalog_Role_INPUT    = &Catalog_Role{jrt.NewEnum("INPUT", 0)}
	Catalog_Role_DERIVED  = &Catalog_Role{jrt.NewEnum("DERIVED", 1)}
	Catalog_Role_MEASURED = &Catalog_Role{jrt.NewEnum("MEASURED", 2)}
)

func Catalog_Role_values() []*Catalog_Role {
	return []*Catalog_Role{Catalog_Role_INPUT, Catalog_Role_DERIVED, Catalog_Role_MEASURED}
}

func Catalog_Role_valueOf(name string) *Catalog_Role {
	for _, e := range Catalog_Role_values() {
		if e.Name() == name {
			return e
		}
	}
	panic(jrt.NewIllegalArgumentException("No enum constant org.athletech.sim.config.Catalog.Role." + name))
}

func (r *Catalog_Role) Id() string {
	return jrt.String_toLowerCase(r.Name(), jrt.Locale_ROOT)
}

type Catalog_Param struct {
	Key_         string
	Unit_        string
	Role_        *Catalog_Role
	Required_    bool
	Description_ string
	Min_         float64
	Max_         float64
	Example_     jrt.Double
	ExampleKind_ *SourceKind
}

func NewCatalog_Param(key, unit string, role *Catalog_Role, required bool, description string, min_, max_ float64, example jrt.Double, exampleKind *SourceKind) *Catalog_Param {
	return &Catalog_Param{
		Key_:         key,
		Unit_:        unit,
		Role_:        role,
		Required_:    required,
		Description_: description,
		Min_:         min_,
		Max_:         max_,
		Example_:     example,
		ExampleKind_: exampleKind,
	}
}

func (p *Catalog_Param) Key() string { return p.Key_ }

func (p *Catalog_Param) Unit() string { return p.Unit_ }

func (p *Catalog_Param) Role() *Catalog_Role { return p.Role_ }

func (p *Catalog_Param) Required() bool { return p.Required_ }

func (p *Catalog_Param) Description() string { return p.Description_ }

func (p *Catalog_Param) Min() float64 { return p.Min_ }

func (p *Catalog_Param) Max() float64 { return p.Max_ }

func (p *Catalog_Param) Example() jrt.Double { return p.Example_ }

func (p *Catalog_Param) ExampleKind() *SourceKind { return p.ExampleKind_ }

func (p *Catalog_Param) Equals(other any) bool {
	if p == other {
		return true
	}
	o, ok := other.(*Catalog_Param)
	if !ok {
		return false
	}
	return jrt.Objects_equals(p.Key_, o.Key_) && jrt.Objects_equals(p.Unit_, o.Unit_) && jrt.Objects_equals(p.Role_, o.Role_) && p.Required_ == o.Required_ && jrt.Objects_equals(p.Description_, o.Description_) && jrt.Double_compare(p.Min_, o.Min_) == 0 && jrt.Double_compare(p.Max_, o.Max_) == 0 && jrt.Objects_equals(p.Example_, o.Example_) && jrt.Objects_equals(p.ExampleKind_, o.ExampleKind_)
}

func (p *Catalog_Param) HashCode() int32 {
	return jrt.Objects_hash(p.Key_, p.Unit_, p.Role_, p.Required_, p.Description_, p.Min_, p.Max_, p.Example_, p.ExampleKind_)
}

func (p *Catalog_Param) ToString() string {
	return "Param[key=" + jrt.Str(p.Key_) + ", unit=" + jrt.Str(p.Unit_) + ", role=" + jrt.Str_Object(p.Role_) + ", required=" + jrt.Str_boolean(p.Required_) + ", description=" + jrt.Str(p.Description_) + ", min=" + jrt.Str_double(p.Min_) + ", max=" + jrt.Str_double(p.Max_) + ", example=" + jrt.Str_Object(p.Example_) + ", exampleKind=" + jrt.Str_Object(p.ExampleKind_) + "]"
}

func (p *Catalog_Param) Category() string { return Catalog_category(p.Key_) }

type Catalog_Curve struct {
	Name_        string
	XName_       string
	XUnit_       string
	YName_       string
	YUnit_       string
	Role_        *Catalog_Role
	Required_    bool
	Description_ string
}

func NewCatalog_Curve(name, xName, xUnit, yName, yUnit string, role *Catalog_Role, required bool, description string) *Catalog_Curve {
	return &Catalog_Curve{Name_: name, XName_: xName, XUnit_: xUnit, YName_: yName, YUnit_: yUnit, Role_: role, Required_: required, Description_: description}
}

func (c *Catalog_Curve) Name() string { return c.Name_ }

func (c *Catalog_Curve) XName() string { return c.XName_ }

func (c *Catalog_Curve) XUnit() string { return c.XUnit_ }

func (c *Catalog_Curve) YName() string { return c.YName_ }

func (c *Catalog_Curve) YUnit() string { return c.YUnit_ }

func (c *Catalog_Curve) Role() *Catalog_Role { return c.Role_ }

func (c *Catalog_Curve) Required() bool { return c.Required_ }

func (c *Catalog_Curve) Description() string { return c.Description_ }

func (c *Catalog_Curve) Equals(other any) bool {
	if c == other {
		return true
	}
	o, ok := other.(*Catalog_Curve)
	if !ok {
		return false
	}
	return jrt.Objects_equals(c.Name_, o.Name_) && jrt.Objects_equals(c.XName_, o.XName_) && jrt.Objects_equals(c.XUnit_, o.XUnit_) && jrt.Objects_equals(c.YName_, o.YName_) && jrt.Objects_equals(c.YUnit_, o.YUnit_) && jrt.Objects_equals(c.Role_, o.Role_) && c.Required_ == o.Required_ && jrt.Objects_equals(c.Description_, o.Description_)
}

func (c *Catalog_Curve) HashCode() int32 {
	return jrt.Objects_hash(c.Name_, c.XName_, c.XUnit_, c.YName_, c.YUnit_, c.Role_, c.Required_, c.Description_)
}

func (c *Catalog_Curve) ToString() string {
	return "Curve[name=" + jrt.Str(c.Name_) + ", xName=" + jrt.Str(c.XName_) + ", xUnit=" + jrt.Str(c.XUnit_) + ", yName=" + jrt.Str(c.YName_) + ", yUnit=" + jrt.Str(c.YUnit_) + ", role=" + jrt.Str_Object(c.Role_) + ", required=" + jrt.Str_boolean(c.Required_) + ", description=" + jrt.Str(c.Description_) + "]"
}

func (c *Catalog_Curve) Category() string { return Catalog_category(c.Name_) }

type Catalog_Surface struct {
	Name_        string
	XName_       string
	XUnit_       string
	YName_       string
	YUnit_       string
	ZName_       string
	ZUnit_       string
	Role_        *Catalog_Role
	Required_    bool
	Description_ string
}

func NewCatalog_Surface(name, xName, xUnit, yName, yUnit, zName, zUnit string, role *Catalog_Role, required bool, description string) *Catalog_Surface {
	return &Catalog_Surface{
		Name_:        name,
		XName_:       xName,
		XUnit_:       xUnit,
		YName_:       yName,
		YUnit_:       yUnit,
		ZName_:       zName,
		ZUnit_:       zUnit,
		Role_:        role,
		Required_:    required,
		Description_: description,
	}
}

func (s *Catalog_Surface) Name() string { return s.Name_ }

func (s *Catalog_Surface) XName() string { return s.XName_ }

func (s *Catalog_Surface) XUnit() string { return s.XUnit_ }

func (s *Catalog_Surface) YName() string { return s.YName_ }

func (s *Catalog_Surface) YUnit() string { return s.YUnit_ }

func (s *Catalog_Surface) ZName() string { return s.ZName_ }

func (s *Catalog_Surface) ZUnit() string { return s.ZUnit_ }

func (s *Catalog_Surface) Role() *Catalog_Role { return s.Role_ }

func (s *Catalog_Surface) Required() bool { return s.Required_ }

func (s *Catalog_Surface) Description() string { return s.Description_ }

func (s *Catalog_Surface) Equals(other any) bool {
	if s == other {
		return true
	}
	o, ok := other.(*Catalog_Surface)
	if !ok {
		return false
	}
	return jrt.Objects_equals(s.Name_, o.Name_) && jrt.Objects_equals(s.XName_, o.XName_) && jrt.Objects_equals(s.XUnit_, o.XUnit_) && jrt.Objects_equals(s.YName_, o.YName_) && jrt.Objects_equals(s.YUnit_, o.YUnit_) && jrt.Objects_equals(s.ZName_, o.ZName_) && jrt.Objects_equals(s.ZUnit_, o.ZUnit_) && jrt.Objects_equals(s.Role_, o.Role_) && s.Required_ == o.Required_ && jrt.Objects_equals(s.Description_, o.Description_)
}

func (s *Catalog_Surface) HashCode() int32 {
	return jrt.Objects_hash(s.Name_, s.XName_, s.XUnit_, s.YName_, s.YUnit_, s.ZName_, s.ZUnit_, s.Role_, s.Required_, s.Description_)
}

func (s *Catalog_Surface) ToString() string {
	return "Surface[name=" + jrt.Str(s.Name_) + ", xName=" + jrt.Str(s.XName_) + ", xUnit=" + jrt.Str(s.XUnit_) + ", yName=" + jrt.Str(s.YName_) + ", yUnit=" + jrt.Str(s.YUnit_) + ", zName=" + jrt.Str(s.ZName_) + ", zUnit=" + jrt.Str(s.ZUnit_) + ", role=" + jrt.Str_Object(s.Role_) + ", required=" + jrt.Str_boolean(s.Required_) + ", description=" + jrt.Str(s.Description_) + "]"
}

func (s *Catalog_Surface) Category() string { return Catalog_category(s.Name_) }

type Catalog_Dist struct {
	Name_        string
	Unit_        string
	Per_         string
	Role_        *Catalog_Role
	Required_    bool
	Description_ string
	ExampleKind_ string
	ExampleMean_ jrt.Double
	ExampleStd_  jrt.Double
}

func NewCatalog_Dist(name, unit, per string, role *Catalog_Role, required bool, description, exampleKind string, exampleMean, exampleStd jrt.Double) *Catalog_Dist {
	return &Catalog_Dist{
		Name_:        name,
		Unit_:        unit,
		Per_:         per,
		Role_:        role,
		Required_:    required,
		Description_: description,
		ExampleKind_: exampleKind,
		ExampleMean_: exampleMean,
		ExampleStd_:  exampleStd,
	}
}

func (d *Catalog_Dist) Name() string { return d.Name_ }

func (d *Catalog_Dist) Unit() string { return d.Unit_ }

func (d *Catalog_Dist) Per() string { return d.Per_ }

func (d *Catalog_Dist) Role() *Catalog_Role { return d.Role_ }

func (d *Catalog_Dist) Required() bool { return d.Required_ }

func (d *Catalog_Dist) Description() string { return d.Description_ }

func (d *Catalog_Dist) ExampleKind() string { return d.ExampleKind_ }

func (d *Catalog_Dist) ExampleMean() jrt.Double { return d.ExampleMean_ }

func (d *Catalog_Dist) ExampleStd() jrt.Double { return d.ExampleStd_ }

func (d *Catalog_Dist) Equals(other any) bool {
	if d == other {
		return true
	}
	o, ok := other.(*Catalog_Dist)
	if !ok {
		return false
	}
	return jrt.Objects_equals(d.Name_, o.Name_) && jrt.Objects_equals(d.Unit_, o.Unit_) && jrt.Objects_equals(d.Per_, o.Per_) && jrt.Objects_equals(d.Role_, o.Role_) && d.Required_ == o.Required_ && jrt.Objects_equals(d.Description_, o.Description_) && jrt.Objects_equals(d.ExampleKind_, o.ExampleKind_) && jrt.Objects_equals(d.ExampleMean_, o.ExampleMean_) && jrt.Objects_equals(d.ExampleStd_, o.ExampleStd_)
}

func (d *Catalog_Dist) HashCode() int32 {
	return jrt.Objects_hash(d.Name_, d.Unit_, d.Per_, d.Role_, d.Required_, d.Description_, d.ExampleKind_, d.ExampleMean_, d.ExampleStd_)
}

func (d *Catalog_Dist) ToString() string {
	return "Dist[name=" + jrt.Str(d.Name_) + ", unit=" + jrt.Str(d.Unit_) + ", per=" + jrt.Str(d.Per_) + ", role=" + jrt.Str_Object(d.Role_) + ", required=" + jrt.Str_boolean(d.Required_) + ", description=" + jrt.Str(d.Description_) + ", exampleKind=" + jrt.Str(d.ExampleKind_) + ", exampleMean=" + jrt.Str_Object(d.ExampleMean_) + ", exampleStd=" + jrt.Str_Object(d.ExampleStd_) + "]"
}

func (d *Catalog_Dist) Category() string { return Catalog_category(d.Name_) }

type Catalog_Action struct {
	Name_           string
	Role_           *Catalog_Role
	Required_       bool
	Description_    string
	ExampleMeanS_   jrt.Double
	ExampleStdS_    jrt.Double
	ExampleSuccess_ jrt.Double
}

func NewCatalog_Action(name string, role *Catalog_Role, required bool, description string, exampleMeanS, exampleStdS, exampleSuccess jrt.Double) *Catalog_Action {
	return &Catalog_Action{
		Name_:           name,
		Role_:           role,
		Required_:       required,
		Description_:    description,
		ExampleMeanS_:   exampleMeanS,
		ExampleStdS_:    exampleStdS,
		ExampleSuccess_: exampleSuccess,
	}
}

func (a *Catalog_Action) Name() string { return a.Name_ }

func (a *Catalog_Action) Role() *Catalog_Role { return a.Role_ }

func (a *Catalog_Action) Required() bool { return a.Required_ }

func (a *Catalog_Action) Description() string { return a.Description_ }

func (a *Catalog_Action) ExampleMeanS() jrt.Double { return a.ExampleMeanS_ }

func (a *Catalog_Action) ExampleStdS() jrt.Double { return a.ExampleStdS_ }

func (a *Catalog_Action) ExampleSuccess() jrt.Double { return a.ExampleSuccess_ }

func (a *Catalog_Action) Equals(other any) bool {
	if a == other {
		return true
	}
	o, ok := other.(*Catalog_Action)
	if !ok {
		return false
	}
	return jrt.Objects_equals(a.Name_, o.Name_) && jrt.Objects_equals(a.Role_, o.Role_) && a.Required_ == o.Required_ && jrt.Objects_equals(a.Description_, o.Description_) && jrt.Objects_equals(a.ExampleMeanS_, o.ExampleMeanS_) && jrt.Objects_equals(a.ExampleStdS_, o.ExampleStdS_) && jrt.Objects_equals(a.ExampleSuccess_, o.ExampleSuccess_)
}

func (a *Catalog_Action) HashCode() int32 {
	return jrt.Objects_hash(a.Name_, a.Role_, a.Required_, a.Description_, a.ExampleMeanS_, a.ExampleStdS_, a.ExampleSuccess_)
}

func (a *Catalog_Action) ToString() string {
	return "Action[name=" + jrt.Str(a.Name_) + ", role=" + jrt.Str_Object(a.Role_) + ", required=" + jrt.Str_boolean(a.Required_) + ", description=" + jrt.Str(a.Description_) + ", exampleMeanS=" + jrt.Str_Object(a.ExampleMeanS_) + ", exampleStdS=" + jrt.Str_Object(a.ExampleStdS_) + ", exampleSuccess=" + jrt.Str_Object(a.ExampleSuccess_) + "]"
}

func (a *Catalog_Action) Category() string { return Catalog_category(a.Name_) }

func Catalog_category(name string) string {
	dot := jrt.String_indexOf(name, '.')
	if dot < 0 {
		return name
	}
	return jrt.String_substring_int_int(name, 0, dot)
}

var Catalog_BALLS = jrt.Arrays_asList("pollen", "nectar")

var Catalog_DISCONNECT_MODES = jrt.Arrays_asList([]string{"control_hub_reboot", "Control Hub resets: every motor and servo stops until it has rebooted and the OpMode is restarted."}, []string{"expansion_hub_drop", "Expansion Hub loses its link (RS-485/USB): its motors, servos and sensors stop until it reconnects."}, []string{"i2c_lockup", "An I2C sensor (IMU, odometry computer, color/distance) stops answering: localization or sensing is lost until reset."}, []string{"usb_camera_drop", "The USB webcam disconnects: vision (AprilTags, game-element detection) is lost until it re-enumerates."}, []string{"wifi_drop", "Driver Station link drops: the robot is disabled until the link is back."})

func Catalog_disconnectModeIds() *jrt.List[string] {
	ids := jrt.NewArrayList[string]()
	for m := range Catalog_DISCONNECT_MODES.All() {
		ids.Add(m[0])
	}
	return ids
}

var Catalog_CATEGORIES = jrt.Arrays_asList([]string{"robot", "Whole-robot properties: mass, size, capacity."}, []string{"battery", "Battery and wiring: resting voltage and how much it sags per amp."}, []string{"power", "Current draw of the whole robot (measured)."}, []string{"drive", "Mecanum drivetrain build, motors, traction, and the resulting speed/acceleration."}, []string{"launcher", "Flywheel launcher: build, controller, per-ball behavior, and shot results."}, []string{"turret", "Turret slew speed and accuracy."}, []string{"ball", "Game elements (POLLEN, NECTAR): size, mass, aerodynamics."}, []string{"target", "Scoring openings (HIVE CELL, FLOWER) geometry."}, []string{"hive", "HIVE structure behavior."}, []string{"field", "Field dimensions and coordinates."}, []string{"match", "Match timing."}, []string{"game", "Game element counts."}, []string{"localization", "How the robot's believed position drifts from the truth."}, []string{"control", "Control loop timing: what each loop spends on your code, hardware reads and writes, how random it is, and how that changes turning, driving, flywheel and localization accuracy."}, []string{"driver", "Human driver behavior."}, []string{"intake", "Collecting game elements."}, []string{"flower", "Placing elements in FLOWERS."}, []string{"garden", "Placing elements in GARDENS."}, []string{"auto", "Autonomous-period actions."}, []string{"park", "End-of-match parking."}, []string{"env", "Venue conditions. Humidity decides how much static builds up."}, []string{"esd", "Static electricity (ESD): how the robot frame, its electronics, the field perimeter, the tiles and metal game elements charge up, leak and discharge."}, []string{"electrical", "Electrical stress on the power system during a match: brownouts, current surges and drops, impacts."}, []string{"disconnect", "Disconnects and resets (Control Hub reboot, Expansion Hub drop, I2C lockup, USB camera, Wi-Fi): what triggers them and how long they last."}, []string{"event", "A competition day on one field: how many matches it runs and how often (field charge carries over between matches)."})

var Catalog_NA = jrt.Double_NaN

func Catalog_in(key, unit string, required bool, desc string, min_, max_ float64, example jrt.Double) *Catalog_Param {
	return NewCatalog_Param(key, unit, Catalog_Role_INPUT, required, desc, min_, max_, example, SourceKind_PLACEHOLDER)
}

func Catalog_manual(key, unit, desc string, value float64) *Catalog_Param {
	return NewCatalog_Param(key, unit, Catalog_Role_INPUT, true, desc, Catalog_NA, Catalog_NA, jrt.Double_valueOf(value), SourceKind_GAME_MANUAL)
}

func Catalog_der(key, unit string, required bool, desc string) *Catalog_Param {
	return NewCatalog_Param(key, unit, Catalog_Role_DERIVED, required, desc, Catalog_NA, Catalog_NA, jrt.Double{}, nil)
}

func Catalog_meas(key, unit string, required bool, desc string, min_, max_ float64, example jrt.Double) *Catalog_Param {
	return NewCatalog_Param(key, unit, Catalog_Role_MEASURED, required, desc, min_, max_, example, SourceKind_PLACEHOLDER)
}

func Catalog_pick(modeId string, perMode ...jrt.Double) jrt.Double {
	for i := int32(0); i < Catalog_DISCONNECT_MODES.Size(); i++ {
		if jrt.String_equals_String(Catalog_DISCONNECT_MODES.Get(i)[0], modeId) {
			return perMode[i]
		}
	}
	return jrt.Double{}
}

func Catalog_curve_String_String_String_String_String_Role_boolean_String(name, x, xu, y, yu string, role *Catalog_Role, req bool, desc string) *Catalog_Curve {
	return NewCatalog_Curve(name, x, xu, y, yu, role, req, desc)
}

func Catalog_param(key string) *Catalog_Param {
	for i := range Catalog_PARAMS.Size() {
		x := Catalog_PARAMS.Get(i)
		if jrt.String_equals_String(x.Key(), key) {
			return x
		}
	}
	return nil
}

func Catalog_curve_String(name string) *Catalog_Curve {
	for i := range Catalog_CURVES.Size() {
		x := Catalog_CURVES.Get(i)
		if jrt.String_equals_String(x.Name(), name) {
			return x
		}
	}
	return nil
}

func Catalog_surface(name string) *Catalog_Surface {
	for i := range Catalog_SURFACES.Size() {
		x := Catalog_SURFACES.Get(i)
		if jrt.String_equals_String(x.Name(), name) {
			return x
		}
	}
	return nil
}

func Catalog_dist(name string) *Catalog_Dist {
	for i := range Catalog_DISTS.Size() {
		x := Catalog_DISTS.Get(i)
		if jrt.String_equals_String(x.Name(), name) {
			return x
		}
	}
	return nil
}

func Catalog_action(name string) *Catalog_Action {
	for i := range Catalog_ACTIONS.Size() {
		x := Catalog_ACTIONS.Get(i)
		if jrt.String_equals_String(x.Name(), name) {
			return x
		}
	}
	return nil
}

func Catalog_fingerprint() string {
	sb := jrt.NewStringBuilder()
	for i2 := range Catalog_PARAMS.Size() {
		o := jrt.Obj(Catalog_PARAMS.Get(i2))
		sb.Append_Object(o).Append_char('\n')
	}
	for i2 := range Catalog_CURVES.Size() {
		o := jrt.Obj(Catalog_CURVES.Get(i2))
		sb.Append_Object(o).Append_char('\n')
	}
	for i2 := range Catalog_SURFACES.Size() {
		o := jrt.Obj(Catalog_SURFACES.Get(i2))
		sb.Append_Object(o).Append_char('\n')
	}
	for i2 := range Catalog_DISTS.Size() {
		o := jrt.Obj(Catalog_DISTS.Get(i2))
		sb.Append_Object(o).Append_char('\n')
	}
	for i2 := range Catalog_ACTIONS.Size() {
		o := jrt.Obj(Catalog_ACTIONS.Get(i2))
		sb.Append_Object(o).Append_char('\n')
	}
	var result string
	if e := jrt.Try(func() {
		h := jrt.MessageDigest_getInstance("SHA-256").Digest(jrt.String_getBytes(sb.ToString(), jrt.StandardCharsets_UTF_8))
		hex := jrt.NewStringBuilder()
		for i := range 12 {
			hex.Append_String(jrt.String_format_String_Array("%02x", int32(int8(h[i]))&0xff))
		}
		result = hex.ToString()
	}); e != nil {
		if !e.Is(jrt.NoSuchAlgorithmException_class) {
			panic(e)
		}
		return jrt.Integer_toHexString(jrt.String_hashCode(sb.ToString()))
	}
	return result
}

func Catalog_categoryDescription(category string) string {
	for i := range Catalog_CATEGORIES.Size() {
		c := Catalog_CATEGORIES.Get(i)
		if jrt.String_equals_String(c[0], category) {
			return c[1]
		}
	}
	return ""
}
