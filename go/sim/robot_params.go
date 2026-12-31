package sim

import "biobuzz/jrt"

type RobotParams struct {
	Db_          *ProfileDb
	Missing_     *jrt.List[string]
	Assumptions_ *jrt.List[string]
	Placeholders *jrt.Set[string]
}

func NewRobotParams(db *ProfileDb) *RobotParams {
	return &RobotParams{Missing_: jrt.NewArrayList[string](), Assumptions_: jrt.NewArrayList[string](), Placeholders: jrt.NewTreeSet[string](), Db_: db}
}

func (rp *RobotParams) Db() *ProfileDb { return rp.Db_ }

func (rp *RobotParams) Missing() *jrt.List[string] { return rp.Missing_ }

func (rp *RobotParams) Assumptions() *jrt.List[string] { return rp.Assumptions_ }

func (rp *RobotParams) PlaceholderInputs() *jrt.Set[string] { return rp.Placeholders }

func (rp *RobotParams) Req(key string) float64 {
	r := rp.Row(key)
	if r == nil || !r.Value().Ok {
		if !jrt.List_contains(rp.Missing_, key) {
			rp.Missing_.Add(key)
		}
		return jrt.Double_NaN
	}
	rp.Note(key, r.SourceKind())
	return r.Value().Unbox()
}

func (rp *RobotParams) Opt(key string, fallback float64) float64 {
	r := rp.Row(key)
	if r == nil || !r.Value().Ok {
		if !(fallback != fallback) {
			rp.Assumptions_.Add(jrt.Str(key) + " not set: using " + jrt.Str(RobotParams_fmt(fallback)))
		}
		return fallback
	}
	rp.Note(key, r.SourceKind())
	return r.Value().Unbox()
}

func (rp *RobotParams) Flag(key string, fallback bool) bool {
	v := rp.Opt(key, float64(either[int32](fallback, 1, 0)))
	return v >= 0.5
}

func (rp *RobotParams) Text(key string) string {
	r := rp.Row(key)
	if r == nil {
		return jrt.NullString
	}
	return r.Text()
}

func (rp *RobotParams) Dist(name string) *Distribution {
	var result *Distribution
	if e := jrt.Try(func() {
		r := rp.Db_.Dist(name)
		if r == nil || !r.HasData() {
			rp.Assumptions_.Add(jrt.Str(name) + " not set: treated as zero error (results are optimistic)")
			var unit string
			if r != nil {
				unit = r.Unit()
			}
			result = Distribution_none(name, unit)
			return
		}
		rp.Note(name, r.SourceKind())
		result = r.ToDistribution()
	}); e != nil {
		if !e.Is(jrt.SQLException_class) {
			panic(e)
		}
		panic(jrt.NewIllegalStateException_Throwable(e))
	}
	return result
}

func (rp *RobotParams) Row(key string) *ProfileDb_ParamRow {
	var result *ProfileDb_ParamRow
	if e := jrt.Try(func() { result = rp.Db_.Param(key) }); e != nil {
		if !e.Is(jrt.SQLException_class) {
			panic(e)
		}
		panic(jrt.NewIllegalStateException_Throwable(e))
	}
	return result
}

func (rp *RobotParams) Note(key string, kind *SourceKind) {
	if kind == SourceKind_PLACEHOLDER {
		rp.Placeholders.Add(key)
	}
}

func RobotParams_fmt(v float64) string {
	return Csv_fmt(v)
}

func (rp *RobotParams) RequireAll() {
	if rp.Missing_.IsEmpty() {
		return
	}
	sb := jrt.NewStringBuilder_String("The profile is missing values these sims need:\n")
	for i := range rp.Missing_.Size() {
		k := rp.Missing_.Get(i)
		p := Catalog_param(k)
		sb.Append_String("  ").Append_String(k)
		if p != nil {
			sb.Append_String(" [").Append_String(p.Unit()).Append_String("]  ").Append_String(p.Description())
		}
		sb.Append_char('\n')
	}
	sb.Append_String("Set them with:  profile set <key> <value>\n")
	sb.Append_String("Or try the sims with example numbers:  profile init --example --db out/example_profile.db")
	panic(NewRobotParams_MissingInputsException(sb.ToString(), jrt.Collections_unmodifiableList(jrt.NewArrayList_Collection[string](rp.Missing_))))
}

var RobotParams_MissingInputsException_class = jrt.NewThrowableClass("org.athletech.sim.config.RobotParams$MissingInputsException", jrt.RuntimeException_class)

type RobotParams_MissingInputsException struct {
	jrt.Throwable
	Keys *jrt.List[string]
}

func NewRobotParams_MissingInputsException(msg string, keys *jrt.List[string]) *RobotParams_MissingInputsException {
	m := &RobotParams_MissingInputsException{Keys: keys}
	m.Throwable.Init(m, RobotParams_MissingInputsException_class, msg, nil)
	return m
}

func (rp *RobotParams) OutputKind() *SourceKind {
	return either(rp.Placeholders.IsEmpty(), SourceKind_SIM, SourceKind_PLACEHOLDER)
}

func (rp *RobotParams) Provenance(command string) string {
	sb := jrt.NewStringBuilder_String(command)
	if !rp.Placeholders.IsEmpty() {
		sb.Append_String("\nPlaceholder inputs: ").Append_String(jrt.String_join_CharSequence_Iterable(", ", rp.Placeholders))
	}
	if !rp.Assumptions_.IsEmpty() {
		sb.Append_String("\nAssumptions: ").Append_String(jrt.String_join_CharSequence_Iterable("; ", rp.Assumptions_))
	}
	return sb.ToString()
}

func (rp *RobotParams) DriveMotor() *MotorSpec {
	t := rp.Req("drive.motor_stall_torque_nm")
	is := rp.Req("drive.motor_stall_current_a")
	w := rp.Req("drive.motor_free_speed_rpm")
	i0 := rp.Req("drive.motor_free_current_a")
	v := rp.Opt("drive.motor_nominal_v", 12)
	if RobotParams_anyNaN(t, is, w, i0) {
		return nil
	}
	return MotorSpec_fromRpm(t, is, w, i0, v)
}

func (rp *RobotParams) Drive() *MecanumDrive_Params {
	mass := rp.Req("robot.mass_kg")
	len_ := rp.Req("robot.length_m")
	wid := rp.Req("robot.width_m")
	moi := rp.Opt("robot.moi_kgm2", jrt.Double_NaN)
	if moi != moi && !RobotParams_anyNaN(mass, len_, wid) {
		moi = mass * (len_*len_ + wid*wid) / 12
		rp.Assumptions_.Add("robot.moi_kgm2 not set: estimated " + jrt.Str(RobotParams_fmt(moi)) + " kg*m^2 from mass and size")
	}
	wheelD := rp.Req("drive.wheel_diameter_m")
	track := rp.Req("drive.track_width_m")
	base := rp.Req("drive.wheelbase_m")
	gear := rp.Req("drive.gear_ratio")
	mu := rp.Req("drive.wheel_friction_coeff")
	eta := rp.Req("drive.strafe_efficiency")
	crr := rp.Opt("drive.rolling_resistance_coeff", 0.04)
	limit := rp.Opt("drive.current_limit_a", jrt.Double_NaN)
	maxPower := rp.Opt("drive.max_power", 1.0)
	brake := rp.Flag("drive.zero_power_brake", true)
	motor := rp.DriveMotor()
	if motor == nil || RobotParams_anyNaN(mass, moi, wheelD, track, base, gear, mu, eta) {
		return nil
	}
	p := NewMecanumDrive_Params(mass, moi, wheelD/2, track, base, gear, motor, mu, eta, crr, either(limit != limit, 0, limit), maxPower, brake)
	p.SpinMassKg = rp.Opt("drive.spinning_mass_kg", 0)
	return p
}

func (rp *RobotParams) Battery(openCircuitV float64) *Battery {
	voc := openCircuitV
	if openCircuitV != openCircuitV {
		voc = rp.Req("battery.open_circuit_v")
	}
	r := rp.Req("battery.internal_resistance_ohm")
	drop := rp.Opt("battery.voltage_drop_per_ah", 0.6)
	if RobotParams_anyNaN(voc, r) {
		return nil
	}
	b := NewBattery(voc, r, drop)
	b.SlowOhms, b.SlowSeconds = rp.Opt("battery.slow_resistance_ohm", 0), rp.Opt("battery.slow_sag_s", 0)
	return b
}

func (rp *RobotParams) ElectronicsCurrent() float64 {
	return rp.Opt("robot.electronics_current_a", 0.8)
}

func (rp *RobotParams) Ball(b string) *Projectile_Ball {
	d := rp.Req("ball." + jrt.Str(b) + ".diameter_m")
	m := rp.Req("ball." + jrt.Str(b) + ".mass_kg")
	cd := rp.Opt("ball."+jrt.Str(b)+".drag_coeff", 0.5)
	cl := rp.Opt("ball."+jrt.Str(b)+".lift_coeff", 0.0)
	if RobotParams_anyNaN(d, m) {
		return nil
	}
	return NewProjectile_Ball(b, m, d, cd, cl)
}

func (rp *RobotParams) Launcher() *Launcher_Params {
	t := rp.Req("launcher.motor_stall_torque_nm")
	is := rp.Req("launcher.motor_stall_current_a")
	w := rp.Req("launcher.motor_free_speed_rpm")
	i0 := rp.Req("launcher.motor_free_current_a")
	v := rp.Opt("launcher.motor_nominal_v", 12)
	dia := rp.Req("launcher.flywheel_diameter_m")
	moi := rp.Req("launcher.flywheel_moi_kgm2")
	count := rp.Req("launcher.motor_count")
	gear := rp.Req("launcher.gear_ratio")
	friction := rp.Opt("launcher.friction_torque_nm", 0.0)
	kp := rp.Req("launcher.kp_per_rpm")
	comp := rp.Flag("launcher.voltage_compensation", false)
	maxRpm := rp.Req("launcher.max_rpm")
	tol := rp.Req("launcher.ready_tolerance_rpm")
	feed := rp.Req("launcher.feed_interval_s")
	waitReady := rp.Flag("launcher.wait_for_ready", true)
	h := rp.Req("launcher.exit_height_m")
	fwd := rp.Opt("launcher.offset_forward_m", 0)
	left := rp.Opt("launcher.offset_left_m", 0)
	hMin := rp.Req("launcher.hood_min_deg")
	hMax := rp.Req("launcher.hood_max_deg")
	turret := rp.Flag("launcher.has_turret", true)
	balls := jrt.NewLinkedHashMap[string, *Launcher_BallFit]()
	enabled := rp.LauncherBallTypes()
	for b := range enabled.All() {
		ball := rp.Ball(b)
		ratio := rp.Req("launcher." + jrt.Str(b) + ".exit_speed_ratio")
		loss := rp.Opt("launcher."+jrt.Str(b)+".energy_loss_factor", 1.6)
		if ball != nil && !(ratio != ratio) {
			balls.Put(b, NewLauncher_BallFit(ball, ratio, loss))
		}
	}
	if RobotParams_anyNaN(t, is, w, i0, dia, moi, count, gear, kp, maxRpm, tol, feed, h, hMin, hMax) || enabled.IsEmpty() || balls.Size() < enabled.Size() {
		return nil
	}
	motor := MotorSpec_fromRpm(t, is, w, i0, v)
	fp := NewFlywheel_Params(moi, dia/2, gear, int32(jrt.Math_round(count)), motor, friction, kp, comp)
	return NewLauncher_Params(fp, h, fwd, left, hMin, hMax, maxRpm, tol, feed, waitReady, turret, balls)
}

func (rp *RobotParams) LauncherBallTypes() *jrt.List[string] {
	enabled := jrt.NewArrayList[string]()
	incomplete := false
	for b := range Catalog_BALLS.All() {
		value := rp.Req("launcher." + jrt.Str(b) + ".enabled")
		if value != value {
			incomplete = true
		} else if value == 1 {
			enabled.Add(b)
		} else if value != 0 {
			panic(jrt.NewIllegalArgumentException("launcher." + jrt.Str(b) + ".enabled must be 0 or 1"))
		}
	}
	if !incomplete && enabled.IsEmpty() {
		panic(jrt.NewIllegalArgumentException("Enable at least one launcher ball type (launcher.<ball>.enabled)"))
	}
	return enabled
}

func (rp *RobotParams) Turret() *Turret {
	v := rp.Opt("turret.max_speed_dps", jrt.Double_NaN)
	a := rp.Opt("turret.max_accel_dps2", jrt.Double_NaN)
	if RobotParams_anyNaN(v, a) {
		return nil
	}
	return NewTurret(v, a, rp.Opt("turret.settle_time_s", 0), rp.Opt("turret.range_deg", 360))
}

func (rp *RobotParams) Cell() *Aperture {
	w := rp.Req("target.cell.opening_width_m")
	h := rp.Req("target.cell.opening_height_m")
	z := rp.Req("target.cell.opening_center_height_m")
	tilt := rp.Req("target.cell.opening_tilt_deg")
	if RobotParams_anyNaN(w, h, z, tilt) {
		return nil
	}
	return Aperture_oriented("HIVE CELL", NewVec3(0, 0, z), 0, Physics_rad(tilt), w, h, false)
}

func (rp *RobotParams) Odometry() *OdometryErrorModel_Params {
	scale := rp.Req("localization.scale_error_std")
	slip := rp.Req("localization.slip_std_per_sqrt_m")
	bias := rp.Req("localization.gyro_bias_std_dps")
	noise := rp.Opt("localization.gyro_noise_deg_per_sqrt_s", 0)
	gscale := rp.Opt("localization.gyro_scale_std", 0)
	vis := rp.Opt("localization.vision_std_m", jrt.Double_NaN)
	visT := rp.Opt("localization.vision_interval_s", jrt.Double_NaN)
	if RobotParams_anyNaN(scale, slip, bias) {
		return nil
	}
	return NewOdometryErrorModel_Params_double_double_double_double_double_double_double_double(scale, slip, bias, noise, gscale, vis, either(visT != visT, 0, visT), rp.Opt("localization.pod_leak_std", 0))
}

func RobotParams_anyNaN(v ...float64) bool {
	for _, x := range v {
		if x != x {
			return true
		}
	}
	return false
}
