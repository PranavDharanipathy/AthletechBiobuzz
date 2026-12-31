package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
)

// the angle TeleOp sees is the auto's, moved by whatever the turret moved since, whichever way the encoder counts
func TestHandoffStatePromiseTest_theTurretsAngleCarriesOverWithEitherEncoderSign(t *testing.T) {
	promise(t, "HandoffStatePromiseTest.theTurretsAngleCarriesOverWithEitherEncoderSign", func() {
		tpd := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
		for _, direction := range []int32{1, -1} {
			for _, rawAtInit := range []int32{51234, -8000, 0} {
				s := robot.NewHandoffState()
				//Encoder: position = raw x direction + offset, 0 at INIT
				offset := -rawAtInit * direction
				rawAtEnd := rawAtInit + direction*int32(math.Round(37*tpd))
				s.OfferTurret(float64(rawAtEnd*direction+offset), rawAtEnd, offset, 10)
				rawNow := rawAtEnd - direction*int32(math.Round(12*tpd))
				got := s.TurretTicksNow(rawNow, direction, -200*tpd, 200*tpd) / tpd
				must(math.Abs(got-25) < 0.05, "encoder sign %d, raw %d at INIT: left at 37 deg, pushed back 12, TeleOp sees %.1f", direction, rawAtInit, got)
			}
		}
	})
}

// only all three 0 is the Pinpoint after Stop. Facing exactly 0 or sitting on an axis is a real pose
func TestHandoffStatePromiseTest_aPoseWithOneZeroIsReal(t *testing.T) {
	promise(t, "HandoffStatePromiseTest.aPoseWithOneZeroIsReal", func() {
		for _, p := range [][3]float64{{60, 20, 0}, {0, 20, 1}, {60, 0, 1}} {
			s := robot.NewHandoffState()
			must(s.OfferPose(p[0], p[1], p[2], 1), "(%.0f, %.0f, %.0f) was refused: %s", p[0], p[1], p[2], s.LastRejection)
			must(s.HasPose(2, 5), "(%.0f, %.0f, %.0f) wasn't kept", p[0], p[1], p[2])
		}
		must(!robot.NewHandoffState().OfferPose(0, 0, 0, 1), "(0, 0, 0) is the Pinpoint after Stop")
	})
}

// too old, or from before the clock started over: not this match
func TestHandoffStatePromiseTest_onlyAFreshHandoffCounts(t *testing.T) {
	promise(t, "HandoffStatePromiseTest.onlyAFreshHandoffCounts", func() {
		s := robot.NewHandoffState()
		must(!s.HasPose(0, 60) && !s.HasTurret(0, 60), "nothing was handed over yet")
		s.OfferPose(60, 20, 1, 100)
		s.OfferTurret(500, 500, 0, 100)
		must(s.HasPose(110, 60) && s.HasTurret(110, 60), "10 s old is fresh")
		must(!s.HasPose(161, 60) && !s.HasTurret(161, 60), "61 s old isn't")
		must(!s.HasPose(20, 60) && !s.HasTurret(20, 60), "one from the future is from before a restart")
	})
}
