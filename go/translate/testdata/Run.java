import java.io.ByteArrayOutputStream;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import org.junit.runner.Description;
import org.junit.runner.JUnitCore;
import org.junit.runner.Request;
import org.junit.runner.notification.Failure;
import org.junit.runner.notification.RunListener;

//<out> <class>...: every test's stdout and status as files, the same ones jrt.RunTest writes with JRT_OUT
public class Run {
    public static void main(String[] a) throws Exception {

        Path out = Paths.get(a[0]);
        PrintStream real = System.out;
        for (int i = 1; i < a.length; i++) {
            Class<?> c = Class.forName(a[i]);
            JUnitCore core = new JUnitCore();
            core.addListener(new RunListener() {
                ByteArrayOutputStream text;
                String status;

                @Override
                public void testStarted(Description d) throws Exception {
                    text = new ByteArrayOutputStream();
                    System.setOut(new PrintStream(text, true, "UTF-8"));
                    status = "PASS";
                }

                @Override
                public void testFailure(Failure f) {
                    status = "FAIL " + f.getException().getClass().getSimpleName() + ": " + f.getMessage();
                }

                @Override
                public void testAssumptionFailure(Failure f) {
                    status = "SKIP";
                }

                @Override
                public void testFinished(Description d) throws Exception {
                    System.setOut(real);
                    String n = c.getSimpleName() + "." + d.getMethodName();
                    Files.write(out.resolve(n + ".out"), text.toByteArray());
                    Files.write(out.resolve(n + ".status"), status.getBytes(StandardCharsets.UTF_8));
                }
            });
            core.run(Request.aClass(c));
        }
    }
}
