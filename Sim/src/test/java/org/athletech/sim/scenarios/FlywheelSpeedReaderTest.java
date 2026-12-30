package org.athletech.sim.scenarios;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;
import static org.junit.Assert.fail;

import com.qualcomm.robotcore.hardware.DcMotorEx;
import com.qualcomm.robotcore.hardware.HardwareMap;

import org.athletech.sim.robotcode.SimClock;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelActuator;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelSpeedReader;
import org.junit.Test;

public class FlywheelSpeedReaderTest {

    private static final double DT = 0.03;

    private final FlywheelSpeedReader reader = new FlywheelSpeedReader();
    private double t = 0;

    private double feed(double first, double second, double seconds) {

        double out = Double.NaN;
        for (int n = (int) Math.ceil(seconds / DT - 1e-9); n > 0; n--) {
            t += DT;
            out = reader.update(t, first, second);
        }
        return out;
    }

    @Test
    public void secondNeverPlugged() {

        assertEquals(1400, feed(1400, 0, 3), 1e-9);
        assertFalse(reader.isSecondPresent());
        assertFalse(reader.isSecondDead());
        assertFalse(reader.usingBoth());
        assertEquals(200, feed(200, 0, 1), 1e-9);
    }

    @Test
    public void bothGoodAverage() {

        assertEquals(1400, feed(1400, 1440, 0.2), 1e-9);
        assertFalse(reader.isSecondPresent());
        assertEquals(1420, feed(1400, 1440, 0.3), 1e-9);
        assertTrue(reader.isSecondPresent());
        assertTrue(reader.usingBoth());
        //slow or apart: the first one
        assertEquals(100, feed(100, 140, 0.1), 1e-9);
        assertEquals(1400, feed(1400, 900, 0.1), 1e-9);
        assertFalse(reader.usingBoth());
    }

    @Test
    public void firstDiesMidRun() {

        feed(1400, 1440, 0.6);
        assertEquals(1440, feed(0, 1440, DT), 1e-9);
        assertFalse(reader.isFirstDead());
        assertEquals(1440, feed(0, 1440, 0.15), 1e-9);
        assertTrue(reader.isFirstDead());
        assertFalse(reader.isSecondDead());
        //stays on the live one below 300 too
        assertEquals(200, feed(0, 200, 0.3), 1e-9);
        assertTrue(reader.isFirstDead());
    }

    //a loose cable loses counts, it never adds any: half a window on encoder 1 used to give full power
    @Test
    public void aLowReadingNeverWins() {

        feed(1500, 1480, 0.6);
        assertEquals(1480, feed(720, 1480, DT), 1e-9);
        assertEquals(1500, feed(1500, 740, DT), 1e-9);
        assertEquals(1490, feed(1500, 1480, DT), 1e-9);
    }

    @Test
    public void secondDies() {

        feed(1400, 1440, 0.6);
        assertEquals(1400, feed(1400, 0, DT), 1e-9);
        assertEquals(1400, feed(1400, 0, 0.15), 1e-9);
        assertTrue(reader.isSecondDead());
        assertFalse(reader.isFirstDead());
        assertFalse(reader.usingBoth());
    }

    @Test
    public void comesBack() {

        feed(1400, 1440, 0.6);
        feed(0, 1440, 0.3);
        assertEquals(1440, feed(1400, 1440, 0.2), 1e-9);
        assertTrue(reader.isFirstDead());
        assertEquals(1420, feed(1400, 1440, 0.2), 1e-9);
        assertFalse(reader.isFirstDead());
        assertTrue(reader.usingBoth());
    }

    //shooter's cable out before START: they never got to agree
    @Test
    public void firstSilentFromTheStart() {

        assertEquals(0, feed(0, 200, 0.5), 1e-9);
        assertEquals(1440, feed(0, 1440, 0.15), 1e-9);
        assertTrue(reader.isFirstDead());
        assertFalse(reader.isSecondDead());
        assertEquals("FLYWHEEL: shooter encoder not reading, check its cable", reader.driverLine());
        assertEquals(200, feed(0, 200, 0.3), 1e-9);
        assertEquals(1420, feed(1400, 1440, 0.6), 1e-9);
        assertFalse(reader.isFirstDead());
        assertEquals("", reader.driverLine());
    }

    @Test
    public void secondSilentFromTheStart() {

        assertEquals(1400, feed(1400, 0, 0.6), 1e-9);
        assertEquals("", reader.driverLine());
        assertEquals(1400, feed(1400, 0, 0.6), 1e-9);
        assertEquals("FLYWHEEL: shooter2 encoder not reading, check its cable", reader.driverLine());
        assertEquals(1420, feed(1400, 1440, 0.6), 1e-9);
        assertEquals("", reader.driverLine());
    }

    @Test
    public void firstSilentAndSecondBackwardStaysOnTheFirst() {

        assertEquals(0, feed(0, -1440, 3), 1e-9);
        assertFalse(reader.isFirstDead());
        assertFalse(reader.isSecondPresent());
        assertEquals("FLYWHEEL: shooter and shooter2 encoders read different speeds, check both cables and directions", reader.driverLine());
    }

    @Test
    public void wrongSignSecondIsNeverUsed() {

        assertEquals(1400, feed(1400, -1400, 3), 1e-9);
        assertFalse(reader.isSecondPresent());
        assertEquals(0, feed(0, -1400, 1), 1e-9);
    }

    @Test
    public void neverNanWithOneFiniteInput() {

        assertEquals(1400, feed(Double.NaN, 1400, DT), 1e-9);
        assertEquals(1400, feed(1400, Double.NaN, DT), 1e-9);
        reader.reset();
        assertFalse(reader.isSecondPresent());
        assertEquals(1400, feed(1400, 1440, DT), 1e-9);
    }

    @Test
    public void overspeedCutsThePower() {

        Motor first = new Motor(), second = new Motor();
        try (SimClock clock = new SimClock()) {
            HardwareMap map = new HardwareMap();
            map.simVoltageSensor = () -> 12.5;
            Flywheel code = new Flywheel(first, second);
            code.setVelocityPIDVSCoefficients(FlywheelBursts.copyCoefficients());
            code.initVoltageSensor(map);
            double max = FlywheelConstants.FLYWHEEL_MAX_SPEED;
            code.setVelocity(max, true);

            step(clock, code, first, second, max - 200);
            assertEquals(max - 200, code.getRawVelocity(), 1);
            assertTrue(first.power > 0);
            assertEquals(first.power, second.power, 0);

            step(clock, code, first, second, max + 200);
            assertTrue(code.isOverspeed());
            assertEquals(0, first.power, 0);
            assertEquals(0, second.power, 0);

            step(clock, code, first, second, max * 0.96);
            assertTrue(code.isOverspeed());
            assertEquals(0, first.power, 0);

            step(clock, code, first, second, max * 0.9);
            assertFalse(code.isOverspeed());
            assertTrue(first.power > 0);

            code.runMotor(Flywheel.RunningMotor.DISABLE);
            code.setPower(0.5);
            assertEquals(0.5, second.power, 0);
            step(clock, code, first, second, max + 200);
            assertEquals(0, first.power, 0);
            assertEquals(0, second.power, 0);
            code.setPower(0.5);
            code.setPowers(0.5, 0.5);
            assertEquals(0, first.power, 0);
            assertEquals(0, second.power, 0);
        }
    }

    @Test
    public void actuatorNeedsTwoMotors() {

        Motor motor = new Motor();
        refused(null, motor);
        refused(motor, null);
        refused(motor, motor);
        Motor other = new Motor();
        new FlywheelActuator(motor, other).setPowers(0.1, 0.2);
        assertEquals(FlywheelConstants.FLYWHEEL_MOTOR_2_DIRECTION, other.direction);
        assertEquals(0.1, motor.power, 0);
        assertEquals(0.2, other.power, 0);
    }

    private static void refused(DcMotorEx first, DcMotorEx second) {

        try {
            new FlywheelActuator(first, second);
            fail();
        }
        catch (IllegalArgumentException e) {
            assertTrue(e.getMessage().contains("shooter2"));
        }
    }

    private void step(SimClock clock, Flywheel code, Motor first, Motor second, double wheelSpeed) {

        t += DT;
        clock.set(t);
        first.velocity = wheelSpeed * FlywheelConstants.FLYWHEEL_MOTOR_TO_WHEEL;
        second.velocity = FlywheelActuator.secondEncoderSign() * first.velocity;
        code.update();
    }

    private static final class Motor implements DcMotorEx {

        double velocity, power;
        Direction direction = Direction.FORWARD;
        private RunMode mode = RunMode.RUN_WITHOUT_ENCODER;

        @Override
        public double getVelocity() {
            return velocity;
        }

        @Override
        public int getCurrentPosition() {
            return 0;
        }

        @Override
        public void setPower(double power) {
            this.power = power;
        }

        @Override
        public double getPower() {
            return power;
        }

        @Override
        public void setDirection(Direction direction) {
            this.direction = direction;
        }

        @Override
        public Direction getDirection() {
            return direction;
        }

        @Override
        public void setMode(RunMode mode) {
            this.mode = mode;
        }

        @Override
        public RunMode getMode() {
            return mode;
        }

        @Override
        public void setZeroPowerBehavior(ZeroPowerBehavior zeroPowerBehavior) {}
    }
}
