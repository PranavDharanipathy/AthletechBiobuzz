package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Constants.TunedConstants;
import org.junit.Test;

import static org.junit.Assert.assertEquals;

//the Sim's turret must be the robot's latest measured one (MISTAKES.md M6: it was the old robot in old ticks, twice as fast per
//volt, and hid two real turret bugs). When a Turret Autotuner run moves TunedConstants past these bands, update TurretPlants from it
public class SimPlantSyncTest {

    @Test
    public void simTurretIsTheRobotsMeasuredTurret() {

        assertEquals("TurretPlants.GAIN vs the robot's TURRET_GAIN (Turret Autotuner " + TunedConstants.TURRET_AUTOTUNE + ")", TunedConstants.TURRET_GAIN, TurretPlants.GAIN, 0.15 * TunedConstants.TURRET_GAIN);
        assertEquals("TurretPlants.KINETIC vs the robot's TURRET_KINETIC_FRICTION", TunedConstants.TURRET_KINETIC_FRICTION, TurretPlants.KINETIC, 0.2 * TunedConstants.TURRET_KINETIC_FRICTION);
        assertEquals("TurretPlants.BREAKAWAY vs the robot's TURRET_BREAKAWAY_FRICTION", TunedConstants.TURRET_BREAKAWAY_FRICTION, TurretPlants.BREAKAWAY, 0.2 * TunedConstants.TURRET_BREAKAWAY_FRICTION);
    }
}
