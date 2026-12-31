package org.firstinspires.ftc.teamcode.Utility.ShotLink;

import java.io.IOException;
import java.net.InetSocketAddress;
import java.nio.ByteBuffer;
import java.nio.channels.ClosedSelectorException;
import java.nio.channels.SelectionKey;
import java.nio.channels.Selector;
import java.nio.channels.ServerSocketChannel;
import java.nio.channels.SocketChannel;
import java.util.ArrayList;
import java.util.Iterator;
import java.util.List;

//port 31666 for Shot Cam's laptop (SHOTLINK.md). One low-priority thread does the sockets and the text; the loop only copies numbers in
//and takes the newest wish out, each under a short lock
public final class ShotLink {

    public interface Page {
        byte[] read() throws IOException;
    }

    private static final int RING = 64, OUT_BYTES = 32768, ONE_STATE = 3072, CLIENTS = 6, WAKE_MS = 10, IDLE_MS = 500, RETRY_MS = 200, JOIN_MS = 200;
    private static final long GREETING_NS = 3000000000L, SILENT_NS = 3000000000L, PAGE_NS = 5000000000L;

    //one a robot app: an OpMode that crashed can't leave the port taken
    private static ShotLink running;

    private final String session;
    private final Page page;
    private final int port;
    private final Object lock = new Object();

    //under lock
    private final ShotWire.State[] ring = new ShotWire.State[RING];
    private long published;
    private ShotWire.Want waiting;
    private boolean gone;

    private volatile boolean on, spoken;
    private volatile String problem = "";
    private Thread thread;
    private Selector selector;
    private ServerSocketChannel server;

    //only the thread
    private final List<Client> clients = new ArrayList<>();
    private final StringBuilder text = new StringBuilder(4096);
    private final ShotWire.State one = new ShotWire.State();
    private Client owner;
    private long sent, rxSeq;
    private double rxTime;

    public ShotLink(String session, Page page) {
        this(session, page, ShotWire.PORT);
    }

    ShotLink(String session, Page page, int port) {

        this.session = session;
        this.page = page;
        this.port = port;
        for (int k = 0; k < RING; k++) ring[k] = new ShotWire.State();
    }

    public void start() {

        synchronized (ShotLink.class) {
            if (running != null) running.stop();
            running = this;
        }
        try {
            selector = Selector.open();
        }
        catch (IOException e) {
            problem = "no laptop can connect: " + e.getMessage();
            return;
        }
        on = true;
        thread = new Thread(this::run, "ShotLink");
        thread.setDaemon(true);
        thread.setPriority(Thread.MIN_PRIORITY);
        thread.start();
    }

    //stop() of an OpMode has 0.9 s for everything
    public void stop() {

        synchronized (ShotLink.class) {
            if (running == this) running = null;
        }
        if (!on) return;
        on = false;
        selector.wakeup();
        try {
            thread.join(JOIN_MS);
        }
        catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }

    //---- the loop's side

    //"" or why no laptop can come
    public String problem() {
        return problem;
    }

    //a laptop asked for something in this session
    public boolean hasSpoken() {
        return spoken;
    }

    public void publish(ShotWire.State s) {

        synchronized (lock) {
            ring[(int) (published % RING)].copy(s);
            published++;
        }
    }

    //the laptop's connection went since the last call. Ask before take()
    public boolean takeGone() {

        synchronized (lock) {
            boolean g = gone;
            gone = false;
            return g;
        }
    }

    //null if nothing came
    public ShotWire.Want take() {

        synchronized (lock) {
            ShotWire.Want w = waiting;
            waiting = null;
            return w;
        }
    }

    //---- the thread

    private static final class Client {

        final SocketChannel channel;
        final ByteBuffer in = ByteBuffer.allocate(2 * ShotWire.MAX_LINE), out = ByteBuffer.allocate(OUT_BYTES);
        final long since = System.nanoTime();
        long heard = since;
        //the owner only: what is asked for next to it goes to nobody else
        String app = "";
        boolean closing;
        byte[] rest;
        int restAt;

        Client(SocketChannel channel) {
            this.channel = channel;
        }

        boolean flushed() {
            return out.position() == 0 && rest == null;
        }
    }

    //the last OpMode's thread may still hold the port for a moment
    private void open() throws IOException {

        while (on) {
            try {
                server = ServerSocketChannel.open();
                server.socket().setReuseAddress(true);
                server.socket().bind(new InetSocketAddress(port));
                server.configureBlocking(false);
                server.register(selector, SelectionKey.OP_ACCEPT);
                problem = "";
                return;
            }
            catch (IOException e) {
                problem = "port " + port + " busy, trying again. If it stays: restart the robot app";
                closeQuietly(server);
                selector.select(RETRY_MS);
            }
        }
    }

    private void run() {

        try {
            open();
            while (on) {
                selector.select(owner != null ? WAKE_MS : clients.isEmpty() ? 0 : IDLE_MS);
                Iterator<SelectionKey> keys = selector.selectedKeys().iterator();
                while (keys.hasNext()) {
                    SelectionKey key = keys.next();
                    keys.remove();
                    if (!key.isValid()) continue;
                    if (key.isAcceptable()) accept();
                    else if (key.isReadable()) read((Client) key.attachment());
                }
                long now = System.nanoTime();
                if (owner != null) states();
                for (int k = clients.size() - 1; k >= 0; k--) {
                    Client c = clients.get(k);
                    boolean late = c == owner ? now - c.heard > SILENT_NS : now - c.since > (c.closing ? PAGE_NS : GREETING_NS);
                    if (late || !write(c) || c.closing && c.flushed()) drop(c);
                }
            }
        }
        catch (IOException | ClosedSelectorException e) {
            problem = "the laptop's link stopped: " + e.getMessage();
        }
        catch (RuntimeException e) {
            problem = "the laptop's link broke: " + e;
        }
        finally {
            on = false;
            while (!clients.isEmpty()) drop(clients.get(0));
            closeQuietly(server);
            closeSelector();
        }
    }

    private void accept() {

        SocketChannel channel = null;
        try {
            channel = server.accept();
            if (channel == null) return;
            if (clients.size() >= CLIENTS) {
                closeQuietly(channel);
                return;
            }
            channel.configureBlocking(false);
            channel.socket().setTcpNoDelay(true);
            Client c = new Client(channel);
            channel.register(selector, SelectionKey.OP_READ, c);
            clients.add(c);
        }
        catch (IOException e) {
            closeQuietly(channel);
        }
    }

    private void drop(Client c) {

        clients.remove(c);
        closeQuietly(c.channel);
        if (c != owner) return;
        owner = null;
        synchronized (lock) {
            gone = true;
            waiting = null;
        }
    }

    private void read(Client c) {

        try {
            int n = c.channel.read(c.in);
            if (n < 0) {
                drop(c);
                return;
            }
        }
        catch (IOException e) {
            drop(c);
            return;
        }
        double at = System.nanoTime() * 1e-9;
        byte[] b = c.in.array();
        int have = c.in.position(), from = 0;
        if (c.closing) {
            c.in.clear();
            return;
        }
        if (have >= 4 && b[0] == 'G' && b[1] == 'E' && b[2] == 'T' && b[3] == ' ') {
            get(c, b, have);
            return;
        }
        for (int k = 0; k < have; k++) {
            if (b[k] != '\n') continue;
            ShotWire.Want w = ShotWire.parse(b, from, k - from);
            if (w == null || !hear(c, w, at)) {
                if (!c.closing) drop(c);
                return;
            }
            from = k + 1;
        }
        if (have - from > ShotWire.MAX_LINE) {
            drop(c);
            return;
        }
        System.arraycopy(b, from, b, 0, have - from);
        c.in.position(have - from);
    }

    //false: not this one
    private boolean hear(Client c, ShotWire.Want w, double at) {

        long now = System.nanoTime();
        if (owner != null && owner != c) {
            //the same program again: its cable was out
            boolean back = !w.app.isEmpty() && w.app.equals(owner.app);
            if (!back && now - owner.heard <= SILENT_NS) {
                answer(c, "{\"v\":1,\"busy\":1}\n");
                return false;
            }
            drop(owner);
        }
        if (owner != c) {
            owner = c;
            synchronized (lock) {
                sent = published;
            }
        }
        c.app = w.app;
        c.heard = now;
        rxSeq = w.seq;
        rxTime = at;
        if (!w.session.equals(session)) return true;
        spoken = true;
        synchronized (lock) {
            waiting = ShotWire.merge(waiting, w);
        }
        return true;
    }

    private void answer(Client c, String line) {

        for (int k = 0; k < line.length(); k++) c.out.put((byte) line.charAt(k));
        c.closing = true;
    }

    private void states() {

        while (owner.out.remaining() >= ONE_STATE) {
            long n;
            synchronized (lock) {
                if (sent >= published) return;
                sent = Math.max(sent, published - RING);
                n = ++sent;
                one.copy(ring[(int) ((n - 1) % RING)]);
            }
            text.setLength(0);
            ShotWire.write(text, one, session, n, System.nanoTime() * 1e-9, rxSeq, rxTime);
            if (text.length() > ONE_STATE) continue;
            for (int k = 0; k < text.length(); k++) owner.out.put((byte) text.charAt(k));
        }
    }

    private boolean write(Client c) {

        try {
            c.out.flip();
            c.channel.write(c.out);
            c.out.compact();
            if (c.rest == null || c.out.position() > 0) return true;
            int n = Math.min(c.out.remaining(), c.rest.length - c.restAt);
            c.out.put(c.rest, c.restAt, n);
            c.restAt += n;
            if (c.restAt == c.rest.length) c.rest = null;
            return true;
        }
        catch (IOException e) {
            return false;
        }
    }

    //---- a browser: looks, never asks

    private void get(Client c, byte[] b, int have) {

        //all of its question first, or closing would cut the answer off
        boolean whole = have >= 8 && b[have - 4] == '\r' && b[have - 3] == '\n' && b[have - 2] == '\r' && b[have - 1] == '\n';
        if (!whole) {
            if (have == b.length) drop(c);
            return;
        }
        StringBuilder path = new StringBuilder();
        for (int k = 4; k < have && b[k] > ' ' && path.length() < 40; k++) path.append((char) b[k]);
        String p = path.toString();
        if (p.equals("/state")) respond(c, "200 OK", "application/json", state());
        else if (!p.equals("/")) respond(c, "404 Not Found", "text/plain", bytes("nothing here\n"));
        else {
            try {
                respond(c, "200 OK", "text/html; charset=utf-8", page.read());
            }
            catch (IOException e) {
                respond(c, "500 Internal Server Error", "text/plain", bytes("no page: " + e.getMessage()));
            }
        }
    }

    private byte[] state() {

        long n;
        synchronized (lock) {
            n = published;
            if (n > 0) one.copy(ring[(int) ((n - 1) % RING)]);
        }
        if (n == 0) return bytes("{}");
        text.setLength(0);
        ShotWire.write(text, one, "", n, System.nanoTime() * 1e-9, 0, 0);
        return bytes(text.toString());
    }

    private void respond(Client c, String status, String type, byte[] body) {

        answer(c, "HTTP/1.1 " + status + "\r\nContent-Type: " + type + "\r\nContent-Length: " + body.length + "\r\nCache-Control: no-store\r\nConnection: close\r\n\r\n");
        c.rest = body;
        c.restAt = 0;
        c.in.clear();
    }

    private static byte[] bytes(String s) {

        byte[] b = new byte[s.length()];
        for (int k = 0; k < b.length; k++) b[k] = (byte) s.charAt(k);
        return b;
    }

    private static void closeQuietly(java.nio.channels.Channel channel) {

        if (channel == null) return;
        try {
            channel.close();
        }
        catch (IOException ignored) {
        }
    }

    private void closeSelector() {

        if (selector == null) return;
        try {
            selector.close();
        }
        catch (IOException ignored) {
        }
    }
}
