import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.CameraBurst;

import java.io.BufferedReader;
import java.io.BufferedWriter;
import java.io.InputStreamReader;
import java.io.OutputStreamWriter;
import java.io.PrintWriter;
import java.nio.charset.StandardCharsets;
import java.util.zip.CRC32;

//runs the robot's real CameraBurst on traces from stdin (tests/test_link.py), prints one checksum a trace, or every step with "all"
public class BurstTrace {

    private static double d(String s) {
        return s.equals("nan") ? Double.NaN : s.equals("-inf") ? Double.NEGATIVE_INFINITY : s.equals("inf") ? Double.POSITIVE_INFINITY : Double.parseDouble(s);
    }

    private static boolean b(String s) {
        return s.equals("1");
    }

    private static double[] list(String s) {
        String[] p = s.split(",");
        double[] v = new double[p.length];
        for (int k = 0; k < v.length; k++) v[k] = d(p[k]);
        return v;
    }

    private static String bits(double v) {
        return Double.isNaN(v) ? "nan" : Long.toHexString(Double.doubleToLongBits(v == 0 ? 0 : v));
    }

    public static void main(String[] args) throws Exception {

        boolean all = args.length > 0;
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.US_ASCII), 1 << 20);
        PrintWriter out = new PrintWriter(new BufferedWriter(new OutputStreamWriter(System.out, StandardCharsets.US_ASCII), 1 << 20));
        CameraBurst c = null;
        CameraBurst.Pads p = null;
        CRC32 sum = new CRC32();
        String line;
        while ((line = in.readLine()) != null) {
            String[] a = line.split(" ");
            String said = "";
            switch (a[0]) {
                case "N":
                    if (c != null) out.println(Long.toHexString(sum.getValue()));
                    sum.reset();
                    c = new CameraBurst(a[1]);
                    p = new CameraBurst.Pads();
                    continue;
                case "H":
                    p.heard(d(a[1]));
                    break;
                case "P":
                    p.packet(d(a[1]), Integer.parseInt(a[2]), Integer.parseInt(a[3]), Long.parseLong(a[4]), d(a[5]), b(a[6]));
                    break;
                case "W":
                    said = "" + c.want(d(a[1]), a[2], Integer.parseInt(a[3]), Integer.parseInt(a[4]), d(a[5]), d(a[6]), b(a[7]), b(a[8]));
                    break;
                case "G":
                    c.gone();
                    break;
                case "U":
                    double now = d(a[1]);
                    c.update(now, p.trigger(), now - p.packetAt(), p.upUntil(), now - p.otherAt() <= 0.1, b(a[2]), b(a[3]), d(a[4]), d(a[5]), d(a[6]), d(a[7]), d(a[8]), d(a[9]), d(a[10]), d(a[11]), a[12].equals("-") ? "" : a[12]);
                    break;
                case "L":
                    c.leavePage(d(a[1]));
                    break;
                case "B":
                    said = "" + c.byHand(d(a[1]), p.trigger(), d(a[2]));
                    break;
                case "T":
                    c.table(Integer.parseInt(a[1]), b(a[2]), list(a[3]), list(a[4]));
                    break;
                case "C":
                    said = "" + c.confirm(Integer.parseInt(a[1]));
                    break;
                case "S":
                    c.saved(Integer.parseInt(a[1]), a[2].equals("-") ? "" : a[2]);
                    break;
                default:
                    throw new IllegalArgumentException(line);
            }
            StringBuilder s = new StringBuilder(said);
            s.append('|').append(c.step()).append('|').append(c.permit() ? 1 : 0).append('|').append(bits(c.speed())).append('|').append(c.burst()).append('|').append(c.spent()).append('|').append(c.endReason()).append('|').append(c.fault());
            s.append('|').append(a[0].equals("U") ? c.takeRumble() : 0).append('|').append(c.line()).append('|').append(c.echoId()).append('|').append(c.savedId()).append('|').append(c.tableProblem());
            s.append('|').append(bits(p.trigger())).append('|').append(bits(p.packetAt())).append('|').append(bits(p.upUntil())).append('|').append(bits(p.otherAt())).append('|');
            if (a[0].equals("T")) for (double v : c.echo()) s.append(bits(v)).append(',');
            s.append('\n');
            sum.update(s.toString().getBytes(StandardCharsets.US_ASCII));
            if (all) out.print(s);
        }
        out.println(Long.toHexString(sum.getValue()));
        out.flush();
    }
}
