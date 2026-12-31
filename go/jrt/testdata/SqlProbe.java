import java.sql.*; import java.util.*; import java.io.*; import java.nio.file.*;
public class SqlProbe {
    static PrintStream o = System.out;
    interface B { void run() throws Exception; }
    static void t(String n, B b) { o.print(n + ": "); try { b.run(); o.print(" ok\n"); } catch (Throwable e) { o.println(" !" + e.getClass().getSimpleName() + (e instanceof SQLException ? "/sql" : "") + "|" + e.getMessage()); } }
    static void dump(ResultSet rs, int n) throws Exception { while (rs.next()) { for (int i = 1; i <= n; i++) { String s = rs.getString(i); boolean w = rs.wasNull(); o.print("[" + s + "/" + w + "/" + rs.getInt(i) + "/" + rs.getLong(i) + "/" + Long.toHexString(Double.doubleToRawLongBits(rs.getDouble(i))) + "/" + rs.wasNull() + "]"); } } }
    public static void main(String[] a) throws Exception {
        o = new PrintStream(System.out, true, "UTF-8");
        String db = Paths.get(a[0]).toAbsolutePath().toString();
        Files.deleteIfExists(Paths.get(db));
        t("nofolder", () -> DriverManager.getConnection("jdbc:sqlite:" + db + ".d/x/y.db"));
        t("nodriver", () -> DriverManager.getConnection("jdbc:foo:x"));
        final Connection c = DriverManager.getConnection("jdbc:sqlite:" + db);
        final Statement s = c.createStatement();
        t("auto", () -> o.print(c.getAutoCommit()));
        t("timeout", () -> dump(s.executeQuery("PRAGMA busy_timeout"), 1));
        t("fk", () -> dump(s.executeQuery("PRAGMA foreign_keys"), 1));
        t("jm", () -> dump(s.executeQuery("PRAGMA journal_mode"), 1));
        t("sync", () -> dump(s.executeQuery("PRAGMA synchronous"), 1));
        t("setto", () -> o.print(s.execute("PRAGMA busy_timeout = 5000")));
        t("setfk", () -> o.print(s.execute("PRAGMA foreign_keys = ON")));
        t("fk", () -> dump(s.executeQuery("PRAGMA foreign_keys"), 1));
        t("create", () -> o.print(s.execute("CREATE TABLE t(id INTEGER PRIMARY KEY, r REAL, s TEXT UNIQUE, i INTEGER, n NUMERIC, b)")));
        t("create2", () -> o.print(s.execute("CREATE TABLE t(id INTEGER PRIMARY KEY)")));
        t("nn", () -> o.print(s.execute("CREATE TABLE u(a TEXT NOT NULL, k INTEGER CHECK (k > 0), p INTEGER REFERENCES t(id))")));
        t("multi", () -> o.print(s.execute("CREATE TABLE m1(a); CREATE TABLE m2(a)")));
        t("m2", () -> dump(s.executeQuery("SELECT * FROM m2"), 1));
        t("syntax", () -> s.execute("SELEC 1"));
        t("notable", () -> s.execute("SELECT * FROM nope"));
        t("empty", () -> { Statement q = c.createStatement(); o.print(q.execute("")); });
        t("comment", () -> { Statement q = c.createStatement(); o.print(q.execute("-- hi")); });
        t("eq ddl", () -> s.executeQuery("CREATE TABLE zz(a)"));
        t("eq ddl2", () -> s.executeQuery("CREATE TABLE zz(a)"));
        t("eq upd", () -> s.executeQuery("UPDATE t SET r = 1"));
        final String ins = "INSERT INTO t(r, s, i, n, b) VALUES (?,?,?,?,?)";
        double[] ds = {0, -0.0, 1, 0.1, 0.1 + 0.2, 1e300, 5e-324, Double.MAX_VALUE, Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, 1.0 / 3, 123456789012345678.0, 12.5, 1e15, 1e16, 100, 2.5e-7, 9007199254740993.0, 9.3e18};
        try (PreparedStatement ps = c.prepareStatement(ins, Statement.RETURN_GENERATED_KEYS)) {
            for (int k = 0; k < ds.length; k++) { final int kk = k; t("ins" + k, () -> {
                ps.setDouble(1, ds[kk]); ps.setString(2, "s" + kk); ps.setInt(3, kk * 1000003 - 7); ps.setDouble(4, ds[kk]); ps.setDouble(5, ds[kk]);
                o.print(ps.executeUpdate()); try (ResultSet g = ps.getGeneratedKeys()) { o.print(" " + g.next() + " " + g.getLong(1) + " " + g.next()); } }); }
            t("rebind", () -> { ps.setNull(1, Types.REAL); ps.setString(2, null); ps.setNull(3, Types.INTEGER); ps.setLong(4, Long.MIN_VALUE); ps.setLong(5, 1L << 40); o.print(ps.executeUpdate()); });
            t("rebind2", () -> { ps.setString(2, ""); o.print(ps.executeUpdate()); });
            t("strs", () -> { ps.setString(1, "1.5e3"); ps.setString(2, "h\u00e9llo \u2603 \ud83d\ude00"); ps.setString(3, " 12abc"); ps.setString(4, "0x10"); ps.setString(5, "a\u0000b"); o.print(ps.executeUpdate()); });
            t("uniq", () -> { ps.setString(2, "s3"); ps.executeUpdate(); });
            t("idx0", () -> ps.setString(0, "x"));
            t("idx9", () -> ps.setString(9, "x"));
            t("q on upd", () -> ps.executeQuery());
        }
        t("all", () -> { try (ResultSet rs = s.executeQuery("SELECT id, r, s, i, n, b FROM t ORDER BY id")) { dump(rs, 6); } });
        t("uniq2", () -> s.execute("INSERT INTO t(id) VALUES (1)"));
        t("notnull", () -> s.execute("INSERT INTO u(a) VALUES (NULL)"));
        t("check", () -> s.execute("INSERT INTO u(a, k) VALUES ('x', 0)"));
        t("fkerr", () -> s.execute("INSERT INTO u(a, p) VALUES ('x', 99999)"));
        t("unbound", () -> { try (PreparedStatement p = c.prepareStatement("SELECT id FROM t WHERE s = ? AND r = ?")) { p.setString(1, "s3"); try (ResultSet rs = p.executeQuery()) { o.print(rs.next()); } } });
        t("unbound0", () -> { try (PreparedStatement p = c.prepareStatement("SELECT id FROM t WHERE s = ? AND r = ?")) { try (ResultSet rs = p.executeQuery()) { o.print(rs.next()); } } });
        t("unboundU", () -> { try (PreparedStatement p = c.prepareStatement("UPDATE t SET b = ? WHERE id = ?")) { p.setInt(2, 1); o.print(p.executeUpdate()); } });
        t("prep bad", () -> c.prepareStatement("SELECT FROM"));
        t("prep q upd", () -> { try (PreparedStatement p = c.prepareStatement("SELECT 1")) { o.print(p.executeUpdate()); } });
        t("cols", () -> { try (ResultSet rs = s.executeQuery("SELECT id AS Foo, r, r AS foo FROM t WHERE id = 4")) { rs.next(); o.print(rs.getInt("FOO") + " " + rs.getDouble("foo") + " " + rs.getString("R")); rs.getString("bar"); } });
        t("idx rs", () -> { try (ResultSet rs = s.executeQuery("SELECT 1")) { rs.next(); rs.getInt(2); } });
        t("idx rs0", () -> { try (ResultSet rs = s.executeQuery("SELECT 1")) { rs.next(); rs.getInt(0); } });
        t("before next", () -> { try (ResultSet rs = s.executeQuery("SELECT 7")) { o.print(rs.getInt(1)); } });
        t("after end", () -> { try (ResultSet rs = s.executeQuery("SELECT 7 AS q")) { o.print(rs.next()); o.print(rs.next()); o.print(rs.next()); o.print(rs.getInt(1)); } });
        t("after end n", () -> { try (ResultSet rs = s.executeQuery("SELECT 7 AS q")) { o.print(rs.next()); o.print(rs.next()); o.print(rs.getInt("q")); } });
        t("empty rs", () -> { try (ResultSet rs = s.executeQuery("SELECT 7 AS q WHERE 0")) { o.print(rs.next()); o.print(rs.getInt(1)); } });
        t("closed rs", () -> { ResultSet rs = s.executeQuery("SELECT 7 AS q"); rs.next(); rs.close(); o.print(rs.next()); });
        t("closed rs2", () -> { ResultSet rs = s.executeQuery("SELECT 7 AS q"); rs.next(); rs.close(); rs.close(); o.print(rs.getInt(1)); });
        t("closed rs3", () -> { ResultSet rs = s.executeQuery("SELECT 7 AS q"); rs.next(); rs.close(); o.print(rs.getInt("q")); });
        t("wasnull0", () -> { ResultSet rs = s.executeQuery("SELECT NULL AS q, 3"); rs.next(); o.print(rs.wasNull()); });
        t("two rs", () -> { ResultSet r1 = s.executeQuery("SELECT 1 UNION SELECT 2"); r1.next(); ResultSet r2 = s.executeQuery("SELECT 3"); r2.next(); o.print(r2.getInt(1)); o.print(r1.next()); });
        t("commit auto", () -> c.commit());
        t("rollback auto", () -> c.rollback());
        t("tx", () -> { c.setAutoCommit(false); o.print(c.getAutoCommit()); s.execute("INSERT INTO m1 VALUES (1)"); c.rollback(); dump(s.executeQuery("SELECT count(*) FROM m1"), 1); s.execute("INSERT INTO m1 VALUES (1)"); c.commit(); s.execute("INSERT INTO m1 VALUES (2)"); c.setAutoCommit(true); dump(s.executeQuery("SELECT count(*) FROM m1"), 1); });
        t("tx begin", () -> { c.setAutoCommit(false); try { s.execute("BEGIN"); } finally { c.setAutoCommit(true); } });
        t("tx same", () -> { c.setAutoCommit(true); c.setAutoCommit(true); });
        t("batch", () -> { try (PreparedStatement p = c.prepareStatement("INSERT OR REPLACE INTO m1 VALUES (?)")) { o.print(Arrays.toString(p.executeBatch())); for (int i = 0; i < 5; i++) { p.setInt(1, i); p.addBatch(); } o.print(Arrays.toString(p.executeBatch())); o.print(Arrays.toString(p.executeBatch())); } dump(s.executeQuery("SELECT count(*), total(a) FROM m1"), 2); });
        t("batch keep", () -> { try (PreparedStatement p = c.prepareStatement("INSERT INTO t(s, i) VALUES (?, ?)")) { p.setString(1, "k1"); p.setInt(2, 5); p.addBatch(); p.setString(1, "k2"); p.addBatch(); o.print(Arrays.toString(p.executeBatch())); } dump(s.executeQuery("SELECT s, i FROM t WHERE s LIKE 'k%' ORDER BY s"), 2); });
        t("batch err", () -> { try (PreparedStatement p = c.prepareStatement("INSERT INTO t(s) VALUES (?)")) { for (String x : new String[]{"z1", "z1", "z2"}) { p.setString(1, x); p.addBatch(); } p.executeBatch(); } });
        t("batch err after", () -> dump(s.executeQuery("SELECT s FROM t WHERE s LIKE 'z%' ORDER BY s"), 1));
        t("batch q", () -> { try (PreparedStatement p = c.prepareStatement("SELECT ?")) { p.setInt(1, 1); p.addBatch(); p.executeBatch(); } });
        t("keys upd", () -> { try (PreparedStatement p = c.prepareStatement("UPDATE t SET b = 3 WHERE id = 2", Statement.RETURN_GENERATED_KEYS)) { o.print(p.executeUpdate()); try (ResultSet g = p.getGeneratedKeys()) { o.print(g.next()); o.print(g.getLong(1)); } } });
        t("keys no", () -> { try (PreparedStatement p = c.prepareStatement("INSERT INTO t(s) VALUES ('nk')")) { o.print(p.executeUpdate()); try (ResultSet g = p.getGeneratedKeys()) { o.print(g.next()); o.print(g.getLong(1)); } } });
        t("upsert", () -> { try (PreparedStatement p = c.prepareStatement("INSERT INTO t(s, i) VALUES (?, ?) ON CONFLICT(s) DO UPDATE SET i = excluded.i")) { p.setString(1, "s3"); p.setInt(2, 77); o.print(p.executeUpdate()); p.setString(1, "s333"); o.print(p.executeUpdate()); } dump(s.executeQuery("SELECT s, i FROM t WHERE s LIKE 's33%' OR s = 's3'"), 2); });
        t("text aff", () -> { s.execute("CREATE TABLE ta(a TEXT, b REAL)"); try (PreparedStatement p = c.prepareStatement("INSERT INTO ta VALUES (?, ?)")) { for (double d : ds) { p.setDouble(1, d); p.setDouble(2, d); p.executeUpdate(); } p.setLong(1, 5); p.setLong(2, 5); p.executeUpdate(); } dump(s.executeQuery("SELECT a, b FROM ta ORDER BY rowid"), 2); });
        t("user_version", () -> { s.execute("PRAGMA user_version = 2"); ResultSet rs = s.executeQuery("PRAGMA user_version"); o.print(rs.next()); o.print(rs.getInt(1)); rs.close(); });
        t("getstr int", () -> dump(s.executeQuery("SELECT 9223372036854775807, -5, 4294967297, 1.0, 1e20, x'616263', '12.7xyz', 0.1+0.2, 3.0e10, 1e15, 1e14+0.5"), 11));
        t("locked", () -> { try (Connection d = DriverManager.getConnection("jdbc:sqlite:" + db); Statement q = d.createStatement()) { q.execute("PRAGMA busy_timeout = 50"); c.setAutoCommit(false); s.execute("INSERT INTO m1 VALUES (9)"); dump(q.executeQuery("SELECT count(*) FROM m1"), 1); try { q.execute("INSERT INTO m1 VALUES (10)"); } finally { c.setAutoCommit(true); } } });
        t("locked prep", () -> { try (Connection d = DriverManager.getConnection("jdbc:sqlite:" + db); Statement q = d.createStatement()) { q.execute("PRAGMA busy_timeout = 0"); c.setAutoCommit(false); s.execute("INSERT INTO m1 VALUES (9)"); try (PreparedStatement p = d.prepareStatement("INSERT INTO m1 VALUES (?)")) { p.setInt(1, 4); p.executeUpdate(); } finally { c.setAutoCommit(true); } } });
        t("mktables", () -> { s.execute("CREATE TABLE m2(a)"); });
        t("closed st", () -> { Statement q = c.createStatement(); q.close(); q.close(); q.execute("SELECT 1"); });
        t("closed ps", () -> { PreparedStatement q = c.prepareStatement("SELECT 1"); q.close(); q.executeQuery(); });
        t("closed ps set", () -> { PreparedStatement q = c.prepareStatement("SELECT ?"); q.close(); q.setInt(1, 1); });
        t("closed ps upd", () -> { PreparedStatement q = c.prepareStatement("DELETE FROM m2"); q.close(); q.executeUpdate(); });
        t("close open st", () -> { Statement q = c.createStatement(); q.executeQuery("SELECT 1 UNION SELECT 2").next(); c.close(); });
        t("close twice", () -> c.close());
        t("closed conn", () -> c.createStatement());
        t("closed conn p", () -> c.prepareStatement("SELECT 1"));
        t("closed conn stmt", () -> s.execute("SELECT 1"));
        t("closed conn ac", () -> o.print(c.getAutoCommit()));
        t("closed conn commit", () -> c.commit());
        t("closed conn sac", () -> c.setAutoCommit(false));
        Files.write(Paths.get(db + ".bad"), "this is not a database, not at all, really not one, 1234567890".getBytes("UTF-8"));
        t("bad open", () -> { try (Connection d = DriverManager.getConnection("jdbc:sqlite:" + db + ".bad"); Statement q = d.createStatement()) { q.executeQuery("PRAGMA user_version"); } });
        t("dir open", () -> { try (Connection d = DriverManager.getConnection("jdbc:sqlite:" + Paths.get(db).getParent()); Statement q = d.createStatement()) { q.executeQuery("PRAGMA user_version"); } });
        t("mem", () -> { try (Connection d = DriverManager.getConnection("jdbc:sqlite::memory:"); Statement q = d.createStatement()) { q.execute("CREATE TABLE a(b)"); dump(q.executeQuery("SELECT count(*) FROM a"), 1); } });
        t("uncommitted", () -> { Connection d = DriverManager.getConnection("jdbc:sqlite:" + db); d.setAutoCommit(false); Statement q = d.createStatement(); q.execute("INSERT INTO m2 VALUES (1)"); d.close(); try (Connection e = DriverManager.getConnection("jdbc:sqlite:" + db); Statement w = e.createStatement()) { dump(w.executeQuery("SELECT count(*) FROM m2"), 1); } });
    }
}
