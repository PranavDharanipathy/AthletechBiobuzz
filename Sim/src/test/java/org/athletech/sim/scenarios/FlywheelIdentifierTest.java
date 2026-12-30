package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelModel;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelIdentifier;
import org.junit.Test;

import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;
import java.util.ArrayList;
import java.util.List;
import java.util.Random;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertNotNull;
import static org.junit.Assert.assertTrue;

public class FlywheelIdentifierTest {

    private static FlywheelModel model(double accel, double kv, double ks, double f0, double f2, double softness) {

        FlywheelModel m = new FlywheelModel();
        m.accelPerVolt = accel;
        m.kv = kv;
        m.ks = ks;
        m.f0 = f0;
        m.f2 = f2;
        m.softness = softness;
        return m;
    }

    private static FlywheelModel newWheelGuess() {
        return model(105, 0.0019, 0.6, 0.4, 0.5, 1);
    }

    private static void fit(FlywheelIdentifier id, FlywheelModel start) {

        id.begin(start);
        int loops = 0;
        while (!id.step(2)) assertTrue("never finishes", ++loops < 400);
    }

    private static List<double[]> resource(String run) throws IOException {

        List<double[]> rows = new ArrayList<>();
        assertNotNull(FlywheelIdentifierTest.class.getResource("/flywheel/identify-" + run + ".csv"));
        try (BufferedReader in = new BufferedReader(new InputStreamReader(FlywheelIdentifierTest.class.getResourceAsStream("/flywheel/identify-" + run + ".csv"), "UTF-8"))) {
            in.readLine();
            String line;
            while ((line = in.readLine()) != null) {
                String[] c = line.split(",");
                rows.add(new double[] {Double.parseDouble(c[0]), Double.parseDouble(c[1]), Double.parseDouble(c[2]), Double.parseDouble(c[3])});
            }
        }
        return rows;
    }

    private static FlywheelIdentifier load(List<double[]> rows) {

        FlywheelIdentifier id = new FlywheelIdentifier();
        for (double[] row : rows) id.add(row[0], row[1], row[2], row[3]);
        return id;
    }

    //real spins: accel per volt and the volts that hold 1450, which the controller uses (kv, ks and linear friction trade with each other)
    //(accel from a separate Python fit of the same model, volts from that run's HOLDS)
    private static void real(String run, double accel, double hold) throws IOException {

        List<double[]> rows = resource(run);
        FlywheelIdentifier id = load(rows);
        fit(id, newWheelGuess());
        assertTrue(id.status, id.ok());
        FlywheelModel m = id.model();
        assertEquals(id.status, 1, m.accelPerVolt / accel, 0.08);
        assertEquals(id.status, hold, m.holdVolts(1450, 0), 0.25);
        double ahead = id.foresee(m, 0, rows.get(rows.size() - 1)[0]);
        System.out.println("IDENTIFY " + run + ": " + id.status + ", a second ahead " + ahead + ", drag wander " + id.foreseenLoad);
        assertTrue("a second ahead " + ahead, ahead <= 25);
    }

    @Test
    public void realRun054720() throws IOException {
        real("20280612-054720", 117, 6.54);
    }

    @Test
    public void realRun220149() throws IOException {
        real("20280610-220149", 122, 7.34);
    }

    @Test
    public void realRun011056() throws IOException {
        real("20280610-011056", 152, 6.7);
    }

    //the new shooter's two spins the tuner refused: 5 V of drag, most of it linear in speed, wandering 0.5 V
    @Test
    public void theDraggingWheelOfJune29() throws IOException {

        real("20280629-175318-1", 125, 8.7);
        real("20280629-175318-2", 125, 8.7);
    }

    //the tuner's spin on a made-up wheel: steps with cut-offs, counts read with jitter, power landing 6 ms later
    private static List<double[]> spin(FlywheelModel wheel, int countStep, long seed) {

        double[] power = {0.30, 0, 0.60, 0, 0.90, 0, 0.55, 0.40, 0.90, 0};
        double[] until = {600, 350, 1200, 700, 1800, 1300, 0, 0, 1800, 0};
        double[] longest = {2.0, 1.5, 2.0, 1.5, 3.5, 2.0, 1.6, 2.4, 1.5, 1.5};
        Random random = new Random(seed);
        List<double[]> rows = new ArrayList<>();
        double w = 0, x = random.nextDouble(), now = 0, volts = 12.8, sent = 0, began = 0, lastT = 0, lastX = 0, speed = 0;
        int stage = 0;
        while (stage < power.length) {
            double read = now + (random.nextDouble() - 0.5) * 0.001;
            double count = Math.floor(x / countStep) * countStep;
            if (now > 0) speed = (count - lastX) / (read - lastT);
            lastT = read;
            lastX = count;
            double command = power[stage];
            boolean reached = until[stage] > 0 && (command > 0 ? speed >= until[stage] : speed <= until[stage] && now - began > 0.4);
            if (reached || now - began >= longest[stage]) {
                stage++;
                began = now;
                if (stage >= power.length) break;
                command = power[stage];
            }
            if (speed > 1950) command = 0;
            rows.add(new double[] {read, command, volts + random.nextGaussian() * 0.02, count});
            double loop = 0.025 + 0.025 * random.nextDouble();
            for (double done = 0; done < loop; done += 0.001) {
                double applied = done < 0.006 ? sent : command;
                volts = 12.8 - 0.08 * Math.max(0, wheel.drive(w, applied, 12.8, 0));
                w = Math.max(0, w + 0.001 * wheel.acceleration(w, applied, volts, 0));
                x += 0.001 * w;
                now += 0.001;
            }
            sent = command;
        }
        return rows;
    }

    @Test
    public void madeUpWheels() {

        Random random = new Random(5);
        for (int i = 0; i < 60; i++) {
            double accel = 60 * Math.pow(250.0 / 60, random.nextDouble());
            double kv = 0.0018 + 0.0027 * random.nextDouble();
            double friction = 0.3 + 1.7 * random.nextDouble();
            double share = random.nextDouble();
            FlywheelModel wheel = model(accel, kv, random.nextDouble(), friction * share, friction * (1 - share), 0.7 + 0.6 * random.nextDouble());
            List<double[]> rows = spin(wheel, 1 + i % 2, i);
            FlywheelIdentifier id = load(rows);
            fit(id, newWheelGuess());
            String what = "wheel " + i + " (" + wheel.describe() + "): " + id.status;
            assertTrue(what, id.ok());
            FlywheelModel m = id.model();
            assertEquals(what, 1, m.accelPerVolt / accel, 0.10);
            assertEquals(what, 1, m.kv / kv, 0.08);
            //the tuner measures these volts directly afterwards (HOLDS), this only has to be close
            assertEquals(what, wheel.holdVolts(1500, 0), m.holdVolts(1500, 0), 0.2);
            double ahead = id.foresee(m, 0, rows.get(rows.size() - 1)[0]);
            assertTrue(what + " a second ahead " + ahead, ahead <= 20);
        }
    }

    @Test
    public void startsTwiceOffGiveTheSameWheel() {

        FlywheelModel wheel = model(130, 0.0026, 0.5, 0.4, 0.6, 1);
        List<double[]> rows = spin(wheel, 2, 3);
        for (int i = 0; i < 4; i++) {
            FlywheelIdentifier id = load(rows);
            fit(id, model(i < 2 ? 65 : 260, i % 2 == 0 ? 0.0013 : 0.0052, 0.6, 0.4, 0.5, 1));
            assertTrue(id.status, id.ok());
            assertEquals(1, id.model().accelPerVolt / 130, 0.06);
            assertEquals(1, id.model().kv / 0.0026, 0.04);
        }
    }

    @Test
    public void aCountJumpDoesNotMoveTheFit() throws IOException {

        List<double[]> rows = resource("20280612-054720");
        for (int i = rows.size() / 2; i < rows.size(); i++) rows.get(i)[3] += 40;
        FlywheelIdentifier id = load(rows);
        fit(id, newWheelGuess());
        assertTrue(id.status, id.ok());
        assertEquals(1, id.model().accelPerVolt / 117, 0.08);
        assertEquals(6.54, id.model().holdVolts(1450, 0), 0.25);
    }

    //extra drag from one moment on: found in volts, and the free run is right again with it
    @Test
    public void loadOverFindsExtraDrag() {

        FlywheelModel wheel = model(130, 0.0026, 0.9, 0.4, 0.6, 1);
        List<double[]> rows = spin(wheel, 1, 7);
        FlywheelIdentifier id = load(rows);
        FlywheelModel light = model(130, 0.0026, 0.6, 0.4, 0.6, 1);
        double end = rows.get(rows.size() - 1)[0];
        double load = id.loadOver(light, 0, end);
        assertEquals(0.3, load, 0.05);
        assertTrue(id.rmsOver(light, 0, end, load) < 0.3 * id.rmsOver(light, 0, end));
        assertEquals(0, id.loadOver(wheel, 0, end), 0.05);
    }

    private static void refused(List<double[]> rows, String says) {

        FlywheelIdentifier id = load(rows);
        fit(id, newWheelGuess());
        assertFalse(id.status, id.ok());
        assertTrue(id.status, id.status.contains(says));
        assertEquals("a refused fit must hand back the start model", 105, id.model().accelPerVolt, 0);
    }

    @Test
    public void junkIsRefusedInPlainWords() throws IOException {

        List<double[]> rows = resource("20280612-054720");
        refused(new ArrayList<>(rows.subList(0, 50)), "not enough data");
        for (double[] row : rows) row[1] = 0;
        refused(rows, "never got power");

        rows = resource("20280612-054720");
        for (double[] row : rows) row[3] = 0;
        refused(rows, "did not rise");

        rows = resource("20280612-054720");
        for (double[] row : rows) row[3] = -row[3];
        refused(rows, "go DOWN");

        rows = resource("20280612-054720");
        for (double[] row : rows) row[3] *= 0.4;
        refused(rows, "top speed");

        rows = resource("20280612-054720");
        for (double[] row : rows) row[3] += 1300 * row[0];
        refused(rows, "already spinning");

        rows = resource("20280612-054720");
        Random random = new Random(1);
        for (double[] row : rows) row[3] += random.nextInt(60);
        refused(rows, "does not match");
    }

    @Test
    public void nothingIsOkBeforeItFinishes() throws IOException {

        FlywheelIdentifier id = load(resource("20280612-054720"));
        assertFalse(id.step(2));
        id.begin(newWheelGuess());
        assertFalse(id.step(2));
        assertFalse(id.ok());
        id.clear();
        assertEquals(0, id.size());
        assertFalse(id.ok());
    }
}
