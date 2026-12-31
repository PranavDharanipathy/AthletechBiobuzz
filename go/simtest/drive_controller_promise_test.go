package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
)

const driveLoop = 0.03

// pinned with the stick forward: the reference waits a leash ahead, never behind, and the robot keeps pushing
func TestDriveControllerPromiseTest_thePinnedReferenceWaitsAhead(t *testing.T) {
	promise(t, "DriveControllerPromiseTest.thePinnedReferenceWaitsAhead", func() {
		for _, h := range []float64{0, 0.8, 1.57, 2.5, -3} {
			for axis := range 2 {
				c := robot.NewDriveController()
				command := make([]float64, 3)
				command[axis] = 0.6
				for k := range 80 {
					c.Update(driveLoop, command, 10, 20, h, 0, 0, 0, 12.5)
					if k < 20 {
						continue
					}
					ahead := c.Error[axis]
					must(ahead > 0, "heading %.1f, axis %d: after %.1f s against a wall the reference is %.1f in behind", h, axis, float64(k)*driveLoop, -ahead)
					must(math.Hypot(c.Error[0], c.Error[1]) <= fmax(c.Leash[0], c.Leash[1])+1e-6, "heading %.1f: the reference got %.1f in away", h, math.Hypot(c.Error[0], c.Error[1]))
					must(c.Power[axis] > 0, "heading %.1f, axis %d: it stopped pushing (%.2f)", h, axis, c.Power[axis])
				}
			}
		}
	})
}

// no pose: the sticks go straight through, and when it's back the robot holds where it is, not where it was
func TestDriveControllerPromiseTest_afterALostPoseItHoldsWhereItIs(t *testing.T) {
	promise(t, "DriveControllerPromiseTest.afterALostPoseItHoldsWhereItIs", func() {
		c := robot.NewDriveController()
		still, stick := []float64{0, 0, 0}, []float64{0.4, -0.2, 0.1}
		for range 30 {
			c.Update(driveLoop, still, 10, 10, 0, 0, 0, 0, 12.5)
		}
		for range 10 {
			must(!c.Update(driveLoop, stick, math.NaN(), 10, 0, 0, 0, 0, 12.5), "it can't hold without a pose")
			must(c.Power[0] == stick[0] && c.Power[1] == stick[1] && c.Power[2] == stick[2], "without a pose the sticks must go straight through: %v", c.Power)
		}
		for k := range 30 {
			must(c.Update(driveLoop, still, 13, 10, 0, 0, 0, 0, 12.5), "the pose is back")
			must(math.Abs(c.Power[0]) < 0.03, "loop %d: it drives back at %.2f to where it was before the pose was lost", k, c.Power[0])
		}
	})
}
