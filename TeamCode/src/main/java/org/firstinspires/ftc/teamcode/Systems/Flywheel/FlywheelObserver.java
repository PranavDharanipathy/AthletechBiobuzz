package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import org.firstinspires.ftc.teamcode.Utility.MathUtil;

//the wheel's speed now, from the power sent and what the hub says. updateCounts: a Kalman filter on both encoders' counts and when
//they were read. update (the old way): the hub's speed, a 50 ms average read a bit later, so it's the speed about `lag` ago
public final class FlywheelObserver {

    public final FlywheelModel model = new FlywheelModel();
    public double lag, gain, loadGain, maxLoad = 1.5, contactDrop;
    //under this power the motors aren't driving, so a surprise there says nothing about load
    public double loadPower = 0.02;
    //off while the reading can't be trusted
    public boolean learning = true;
    //balls come 0.095-0.14 s apart at the full feed; one ball's dip is over in ~0.06 s
    public double sameBall = 0.08, reseedError = 150, reseedTime = 0.25;
    //the reading that shows a ball is a 50 ms average, so the ball hit about this much before the time it stands for
    public double contactEarly = 0.02, contactWindow = 0.12;
    //how much speed a ball takes, learned from every contact: what the model couldn't explain in the contactWindow after it
    public double ballDrop = 58;
    //predictions speed it back up this much slower than the model: it runs 5-8% fast at full power
    public double predictScale = 0.93;
    //how long a ball rides the wheel: it leaves with the wheel's mean speed over that
    public double contactSeconds = 0.04;
    private static final double ACCEL_SPAN = 0.03;

    public double velocity, load, innovation, lastPast;
    public double contactTime = Double.NaN, contactSpeed = Double.NaN, contactWheelSpeed = Double.NaN, contactAccel = Double.NaN;
    public int contacts, reseeds;
    private double dropSoFar = Double.NaN;

    private static final int HISTORY = 32;
    private static final double STEP = 0.005;
    private final double[] times = new double[HISTORY], speeds = new double[HISTORY];
    private int newest = -1, count;
    private double power, volts, lastTime = Double.NaN, divergedSince = Double.NaN;

    //updateCounts, tuned on the logs and the burst sim. Noise of one read (s), acceleration nobody modelled (ticks/s^2 per root s,
    //plus a share of the wheel's own), friction wander (V per root s)
    public final FlywheelCounts counts = new FlywheelCounts();
    public double timeNoise = LEAST_TIME_NOISE, accelNoise = 4, accelShare = 0.03, loadNoise = 0.2;
    //while balls can hit it holds on to its speed: the hub's reading shows a ball best (its 50 ms are timed by the hub, the counts
    //only by us), the counts then say how big it was
    public double feedAccelNoise = 8, feedAccelShare = 0.03, dropSpread = 20, feedLoadShare = 0.3, biasNoise = 20;
    //the power sent lands this long after an update
    public double sendDelay = 0.005;
    private static final double MOST_DROP = 400, STILL_SECONDS = 0.1, LEAST_TIME_NOISE = 0.0004, MOST_TIME_NOISE = 0.02;
    private boolean wasPushing;
    private double position, wheel, countTime = Double.NaN, updateTime, sentAt, oldPower, oldVolts;
    private double pxx, pxw, pxl, pww, pwl, pll;
    private double lastFirst, lastSecond, movedAt, bias, lastMiss = Double.NaN;
    private int surprised;
    //volts the model is off: pushing (the load, before its limit) and coasting (more or less friction)
    private double push, drag;
    private static final double MOST_OFF = 6, STEADY_ACCEL = 100, LOAD_SECONDS = 0.1;

    public void reset() {

        count = 0;
        newest = -1;
        lastTime = Double.NaN;
        divergedSince = Double.NaN;
        countTime = Double.NaN;
        velocity = load = push = drag = innovation = power = volts = oldPower = oldVolts = 0;
        dropSoFar = Double.NaN;
    }

    //what the motors get from now to the next update: power -1..1 and the battery's volts
    public void setDrive(double power, double volts) {

        if (sentAt != updateTime + sendDelay) { //exact ok: the same sum
            oldPower = this.power;
            oldVolts = this.volts;
            sentAt = updateTime + sendDelay;
        }
        this.power = MathUtil.isFinite(power) ? power : 0;
        this.volts = MathUtil.isFinite(volts) ? volts : 0;
    }

    public double getPower() {
        return power;
    }

    //volts sent (power x battery)
    public double getVolts() {
        return power * volts;
    }

    //feeding: a ball can hit now (blocker open, or just closed with balls still on the way)
    public double update(double now, double measured, boolean feeding) {

        if (!MathUtil.isFinite(measured)) return velocity;
        if (count == 0 || !(now > lastTime) || now - lastTime > 0.3) {
            seed(now, measured);
            return velocity;
        }
        double dt = now - lastTime;
        lastTime = now;
        int steps = (int) Math.ceil(dt / STEP);
        double h = dt / steps;
        for (int k = 0; k < steps; k++) velocity += acceleration(velocity) * h;
        push(now, velocity);

        double past = at(now - lag);
        lastPast = past;
        innovation = measured - past;
        double correction;
        if (feeding && innovation < -contactDrop) {
            //a ball takes speed at once: all of it is speed, none of it load
            correction = innovation;
            if (!(now - lag - contactTime <= sameBall)) {
                learnDrop();
                contacts++;
                contactTime = now - lag - contactEarly;
                contactWheelSpeed = at(contactTime);
                contactAccel = (contactWheelSpeed - at(contactTime - ACCEL_SPAN)) / ACCEL_SPAN;
                contactSpeed = contactWheelSpeed + 0.5 * contactSeconds * contactAccel;
                dropSoFar = 0;
            }
        }
        else {
            correction = gain * innovation;
            //the rest of a ball isn't load either
            if (learning && power > loadPower && !(dropSoFar == dropSoFar)) load = MathUtil.clamp(load - loadGain * innovation, leastLoad(), maxLoad);
        }
        velocity += correction;
        for (int k = 0; k < count; k++) speeds[k] += correction;
        if (dropSoFar == dropSoFar) {
            if (now - lag - contactTime <= contactWindow) dropSoFar -= correction;
            else learnDrop();
        }

        //model badly off (encoder unplugged, a jam): start over from the reading
        if (Math.abs(innovation) > reseedError && !feeding) {
            if (Double.isNaN(divergedSince)) divergedSince = now;
            else if (now - divergedSince > reseedTime) {
                reseeds++;
                seed(now, measured);
            }
        }
        else divergedSince = Double.NaN;
        return velocity;
    }

    //time: when the counts were read, at or before now. measured: the hub's speed, only to start from
    public double updateCounts(double now, double time, double first, double second, double measured, boolean feeding) {

        updateTime = now;
        double dt = time - countTime;
        if (!(dt > 0) || dt > 0.3) {
            if (dt == 0) return carry(now); //exact ok: the same bulk read again
            seedCounts(time, first, second, MathUtil.isFinite(measured) ? measured : 0);
            return carry(now);
        }
        double from = countTime;
        countTime = time;
        double turn = MathUtil.clamp(sentAt - from, 0, dt);
        double before = wheel;
        double slope = 0;
        if (turn > 0) slope += turn * run(turn, oldPower, oldVolts);
        if (dt - turn > 0) slope += (dt - turn) * run(dt - turn, power, volts);
        push(time, wheel);

        boolean pushing = power > loadPower;
        if (pushing != wasPushing) {
            wasPushing = pushing;
            pxl = pwl = 0;
            pll = Math.max(pll, 0.04);
        }
        double pull = (wheel - before) / dt;
        double q = feeding ? feedAccelNoise + feedAccelShare * Math.abs(pull) : accelNoise + accelShare * Math.abs(pull) + biasNoise * Math.max(0, Math.abs(bias) - 0.7);
        q *= q * dt;
        pxx += dt * (2 * pxw + dt * pww) + q * dt * dt / 3;
        pxw += dt * pww + slope * (pxl + dt * pwl) + q * dt / 2;
        pxl += dt * pwl;
        pww += slope * (2 * pwl + slope * pll) + q;
        pwl += slope * pll;
        pll = Math.min(1, pll + loadNoise * loadNoise * dt);

        double noise = timeNoise * wheel;
        double quantum = counts.step * counts.step / 12;
        double room = 4 * counts.step + 5 * Math.sqrt(pxx + quantum + noise * noise) + 1000 * dt * dt + 0.025 * Math.abs(wheel);
        double e = counts.update(time, first, second, position, room);
        if (first != lastFirst || second != lastSecond) movedAt = time; //exact ok: whole counts
        lastFirst = first;
        lastSecond = second;
        lastPast = at(time - lag);
        innovation = MathUtil.isFinite(measured) ? measured - lastPast : 0;
        if (feeding && counts.used > 0 && innovation < -contactDrop && innovation > -MOST_DROP) e = ball(time, e);
        else if (feeding && Math.abs(innovation) < contactDrop) shift(gain * innovation, Double.NEGATIVE_INFINITY);
        if (counts.insisted == counts.insisted) {
            reseeds++;
            seedCounts(time, first, second, counts.insisted);
        }
        else if (time - movedAt > STILL_SECONDS && Math.abs(wheel) < 6 * counts.step / STILL_SECONDS) {
            //standing, whatever the model says about a small push
            if (e == e) position += e;
            wheel = 0;
            pxx = quantum;
            pxw = pxl = pwl = 0;
            pww = 900;
            pll = 1;
        }
        else if (e == e) {
            learnTimeNoise(e, quantum / counts.used, dt, feeding);
            correct(time, dt, e, quantum / counts.used + noise * noise, pull, feeding);
        }
        if (dropSoFar == dropSoFar && time - contactTime > contactWindow) learnDrop();
        return carry(now);
    }

    //takes the ball's speed off, leaves how far the counts still are from it
    private double ball(double time, double e) {

        double seen = time - lag, drop = -innovation;
        if (!(seen - contactTime <= sameBall)) {
            learnDrop();
            contacts++;
            contactTime = seen - contactEarly;
            contactWheelSpeed = at(contactTime);
            contactAccel = (contactWheelSpeed - at(contactTime - ACCEL_SPAN)) / ACCEL_SPAN;
            contactSpeed = contactWheelSpeed + 0.5 * contactSeconds * contactAccel;
            dropSoFar = 0;
        }
        double ago = Math.max(0.01, time - contactTime), spread = dropSpread * dropSpread;
        shift(-drop, contactTime);
        double behind = Math.max(-drop * ago, Math.min(0, e));
        position += behind;
        pxx += spread * ago * ago;
        pxw += spread * ago;
        pww += spread;
        return e - behind;
    }

    //counts with a wrong date jump back and forth; a wrong speed only ever misses one way
    private void learnTimeNoise(double e, double quantum, double dt, boolean feeding) {

        if (!feeding && wheel > 400 && lastMiss == lastMiss) {
            double jump = MathUtil.clamp(e - lastMiss, -0.03 * wheel, 0.03 * wheel);
            double seen = Math.max(0, 0.5 * jump * jump - quantum) / (wheel * wheel);
            double now = timeNoise * timeNoise;
            timeNoise = MathUtil.clamp(Math.sqrt(now + Math.min(1, dt / 0.5) * (seen - now)), LEAST_TIME_NOISE, MOST_TIME_NOISE);
        }
        lastMiss = e;
    }

    private void correct(double time, double dt, double e, double noise, double pull, boolean feeding) {

        double sd = Math.sqrt(pxx + noise);
        if (Math.abs(e) > 4 * sd && surprised * e <= 0) {
            //once: a read that came late, not the wheel
            surprised = e > 0 ? 1 : -1;
            e = MathUtil.clamp(e, -2 * sd, 2 * sd);
        }
        else if (Math.abs(e) > 4 * sd) {
            //again the same way: something the model doesn't know (a jam, wrong numbers), so believe the counts more
            pww += 2500;
            pxw += 2500 * dt / 2;
            pxx += 2500 * dt * dt / 4;
            sd = Math.sqrt(pxx + noise);
        }
        if (Math.abs(e) < 2 * sd) surprised = 0;
        bias += Math.min(1, dt / 0.15) * (MathUtil.clamp(e / sd, -4, 4) - bias);
        double s = sd * sd, kx = pxx / s, kw = pxw / s, kl = pxl / s;
        position += kx * e;
        shift(kw * e, Double.NEGATIVE_INFINITY);
        //a ball isn't load
        if (learning && !(dropSoFar == dropSoFar)) {
            if (feeding) kl *= feedLoadShare;
            if (wasPushing) push = MathUtil.clamp(push + kl * e, -MOST_OFF, MOST_OFF);
            else drag = MathUtil.clamp(drag + kl * e, -MOST_OFF, MOST_OFF);
            //speeding up hard it's mostly the motors' strength that's off, not load
            double steady = 1 / (1 + pull * pull / (STEADY_ACCEL * STEADY_ACCEL));
            if (wasPushing) load += Math.min(1, dt / LOAD_SECONDS) * steady * (MathUtil.clamp(push, leastLoad(), maxLoad) - load);
            pll -= kl * pxl;
        }
        pwl -= kw * pxl;
        pww -= kw * pxw;
        pxl *= 1 - kx;
        pxw *= 1 - kx;
        pxx *= 1 - kx;
    }

    //the speed moves by this, and so does what it was since `since`
    private void shift(double by, double since) {

        wheel += by;
        for (int k = 0; k < count; k++) if (times[k] >= since) speeds[k] += by;
        if (dropSoFar == dropSoFar) dropSoFar -= by;
    }

    //all of the model's drag can go away: on 2028-06-29 18:58 a dragging belt let go, 5 V less from one second to the next, and with
    //the load stopped at -1.5 V the wheel stayed 40 ticks/s fast
    private double leastLoad() {
        return -Math.max(maxLoad, model.friction(FlywheelModel.REFERENCE_SPEED));
    }

    //moves position and wheel on; what a volt of load does to the acceleration
    private double run(double span, double power, double volts) {

        int steps = (int) Math.ceil(span / STEP);
        double h = span / steps;
        double slope = (off(wheel, power, volts, 0.1) - off(wheel, power, volts, 0)) / 0.1;
        for (int k = 0; k < steps; k++) {
            double a = off(wheel, power, volts, 0);
            position += h * (wheel + 0.5 * h * a);
            wheel += h * a;
        }
        return slope;
    }

    //the acceleration with the model's error in it, `more` volts on top
    private double off(double speed, double power, double volts, double more) {

        if (power > loadPower) return model.acceleration(speed, power, volts, push + more);
        return model.acceleration(speed, power, volts, 0) - model.accelPerVolt * (drag + more) * MathUtil.clamp(speed / 50, 0, 1);
    }

    //to now, with what the motors were getting since the counts were read
    private double carry(double now) {

        double left = MathUtil.clamp(now - countTime, 0, 0.1);
        double old = MathUtil.clamp(sentAt - countTime, 0, left);
        velocity = wheel;
        if (old > 0) velocity += old * off(velocity, oldPower, oldVolts, 0);
        if (left > old) velocity += (left - old) * off(velocity, power, volts, 0);
        return velocity;
    }

    private void seedCounts(double time, double first, double second, double speed) {

        count = 0;
        newest = -1;
        countTime = movedAt = time;
        position = 0;
        wheel = speed;
        bias = 0;
        surprised = 0;
        lastMiss = Double.NaN;
        lastFirst = first;
        lastSecond = second;
        counts.start(time, first, second, 0);
        pxx = counts.step * counts.step / 12;
        pxw = pxl = pwl = 0;
        pww = 900;
        pll = 0.25;
        push(time, speed);
    }

    private void learnDrop() {

        if (dropSoFar > 20 && dropSoFar < 400) ballDrop += 0.3 * (dropSoFar - ballDrop);
        dropSoFar = Double.NaN;
    }

    //with what the motors are getting now
    public double acceleration(double speed) {
        return model.acceleration(speed, power, volts, load);
    }

    //speed after `seconds` if the controller (feedforward + kp on the speed, at most maxP volts of it, power 0..1 of `battery`)
    //does its job and a ball takes ballDrop at each of the first `balls` times in `hits` (seconds from now)
    public double predict(double target, double seconds, double kp, double maxP, double battery, double[] hits, int balls) {

        double w = velocity, end = Math.max(0, seconds);
        int steps = (int) Math.min(200, Math.ceil(end / STEP));
        double h = steps > 0 ? end / steps : 0;
        double hold = model.holdVolts(target, load);
        int next = 0;
        for (int k = 0; k < steps; k++) {
            while (next < balls && hits[next] <= k * h) {
                w -= ballDrop;
                next++;
            }
            w += predictedAcceleration(w, hold, target, kp, maxP, battery) * h;
        }
        int n = contactSeconds > 0 ? (int) Math.ceil(contactSeconds / STEP) : 0;
        if (n == 0) return w;
        double hc = contactSeconds / n, sum = 0.5 * w;
        for (int k = 0; k < n; k++) {
            while (next < balls && hits[next] <= end + k * hc) {
                w -= ballDrop;
                next++;
            }
            w += predictedAcceleration(w, hold, target, kp, maxP, battery) * hc;
            sum += (k == n - 1 ? 0.5 : 1) * w;
        }
        return sum / n;
    }

    //what a ball touching the wheel now gets
    public double felt() {
        return velocity + 0.5 * contactSeconds * acceleration(velocity);
    }

    private double predictedAcceleration(double w, double hold, double target, double kp, double maxP, double battery) {

        if (!(battery > 0)) return model.acceleration(w, 0, 0, load);
        double sent = MathUtil.clamp(hold + Math.min(maxP, kp * (target - w)), 0, battery);
        double a = model.acceleration(w, sent / battery, battery, load);
        return a > 0 ? predictScale * a : a;
    }

    private void seed(double now, double measured) {

        count = 0;
        newest = -1;
        velocity = measured;
        lastTime = now;
        divergedSince = Double.NaN;
        innovation = 0;
        push(now, measured);
    }

    private void push(double time, double speed) {

        newest = (newest + 1) % HISTORY;
        times[newest] = time;
        speeds[newest] = speed;
        count = Math.min(count + 1, HISTORY);
    }

    //the estimate at time t, between stored updates
    private double at(double t) {

        int k = newest;
        for (int n = 1; n < count; n++) {
            int older = (k - 1 + HISTORY) % HISTORY;
            if (times[older] <= t) {
                double span = times[k] - times[older];
                double f = span > 0 ? (t - times[older]) / span : 1;
                return speeds[older] + MathUtil.clamp(f, 0, 1) * (speeds[k] - speeds[older]);
            }
            k = older;
        }
        return speeds[k];
    }
}
