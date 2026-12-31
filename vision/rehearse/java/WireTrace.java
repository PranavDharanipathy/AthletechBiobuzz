import org.firstinspires.ftc.teamcode.Utility.ShotLink.ShotWire;

import java.io.BufferedReader;
import java.io.BufferedWriter;
import java.io.InputStreamReader;
import java.io.OutputStreamWriter;
import java.io.PrintWriter;
import java.nio.charset.StandardCharsets;

//the robot's own reader and writer of the link's lines. "P hex" -> what it understood, "S 33 numbers" -> the STATE it writes
public class WireTrace {

    private static double d(String s) {
        return s.equals("nan") ? Double.NaN : Double.parseDouble(s);
    }

    private static String list(double[] v) {
        if (v == null) return "-";
        StringBuilder s = new StringBuilder();
        for (double x : v) s.append(num(x)).append(',');
        return s.toString();
    }

    private static String num(double v) {
        return Double.isNaN(v) ? "nan" : Long.toHexString(Double.doubleToLongBits(v == 0 ? 0 : v));
    }

    public static void main(String[] args) throws Exception {

        BufferedReader in = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.US_ASCII), 1 << 20);
        PrintWriter out = new PrintWriter(new BufferedWriter(new OutputStreamWriter(System.out, StandardCharsets.US_ASCII), 1 << 20));
        String line;
        while ((line = in.readLine()) != null) {
            String[] a = line.split(" ");
            if (a[0].equals("P")) {
                String hex = a.length > 1 ? a[1] : "";
                byte[] b = new byte[hex.length() / 2];
                for (int k = 0; k < b.length; k++) b[k] = (byte) Integer.parseInt(hex.substring(2 * k, 2 * k + 2), 16);
                ShotWire.Want w = ShotWire.parse(b, 0, b.length);
                out.print(w == null ? "no\n" : w.session + "|" + w.app + "|" + w.seq + "|" + num(w.seen) + "|" + (w.eyes ? 1 : 0) + "|" + (w.stop ? 1 : 0) + "|" + w.burst + "|" + w.balls + "|" + num(w.distance) + "|" + num(w.speed)
                        + "|" + w.side + "|" + w.line1 + "|" + w.line2 + "|" + w.tableId + "|" + (w.ok ? 1 : 0) + "|" + w.echoOk + "|" + list(w.d) + "|" + list(w.s) + "\n");
                continue;
            }
            ShotWire.State s = new ShotWire.State();
            double[] v = new double[a.length - 1];
            for (int k = 0; k < v.length; k++) v[k] = d(a[k + 1]);
            s.t = v[0];
            s.x = v[1];
            s.y = v[2];
            s.heading = v[3];
            s.vx = v[4];
            s.vy = v[5];
            s.omega = v[6];
            s.turretX = v[7];
            s.turretY = v[8];
            s.turret = v[9];
            s.turretError = v[10];
            s.distance = v[11];
            s.phi = v[12];
            s.onTarget = v[13] > 0;
            s.still = v[14] > 0;
            s.target = v[15];
            s.wheel = v[16];
            s.count1 = v[17];
            s.count2 = v[18];
            s.countTime = v[19];
            s.power = v[20];
            s.contacts = (int) v[21];
            s.permit = v[22] > 0;
            s.blocker = v[23] > 0;
            s.blockerTime = v[24];
            s.trigger = v[25];
            s.padMs = v[26];
            s.battery = v[27];
            s.top = v[28];
            s.poseAge = v[29];
            s.sinceRelocalized = v[30];
            s.loopMs = v[31];
            s.alliance = "RED";
            s.step = "READY";
            s.burst = 7;
            s.spent = 6;
            s.end = "all seen";
            s.fault = "a \"b\" \\ c";
            s.line = "HOLD RIGHT TRIGGER";
            s.tableSaved = 1;
            s.echoId = 2;
            s.echo = new double[] {v[1], v[2]};
            StringBuilder b = new StringBuilder();
            ShotWire.write(b, s, "abc", 12, v[32], 99, v[19]);
            out.print(b);
        }
        out.flush();
    }
}
