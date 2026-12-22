package org.firstinspires.ftc.teamcode.Utility;

//pose fixes from the walls, no sensor: the robot can't be past one, and pushed flat against one its heading and that axis are exact.
//Pure (WallFixTest). Inches and radians, 0,0 = field corner
public final class WallFix {

    private final double low, high, front, back, side;
    public double x, y, heading;

    public WallFix(double fieldSize, double wallInset, double front, double back, double side) {

        low = wallInset;
        high = fieldSize - wallInset;
        this.front = front;
        this.back = back;
        this.side = side;
    }

    //how far to move the pose so the robot isn't through a wall, 0 = it isn't
    public double shiftX(double px, double h) {
        return shift(px, h);
    }

    public double shiftY(double py, double h) {
        return shift(py, h - Math.PI / 2);
    }

    //flat against the wall nearest by the pose: fixes heading and that axis into x, y, heading. False = not square, or no single wall near
    public boolean snap(double px, double py, double h, double maxTilt, double maxGap) {

        double square = Math.rint(h / (Math.PI / 2)) * (Math.PI / 2);
        if (Math.abs(h - square) > maxTilt) return false;
        double left = px - reach(square + Math.PI) - low, right = high - px - reach(square);
        double bottom = py - reach(square + Math.PI / 2) - low, top = high - py - reach(square - Math.PI / 2);
        double inX = Math.min(Math.abs(left), Math.abs(right)), inY = Math.min(Math.abs(bottom), Math.abs(top));
        double near = Math.min(inX, inY), other = Math.max(inX, inY);
        //in a corner either wall could be the one touched
        if (near > maxGap || other < near + maxGap / 2) return false;
        x = px;
        y = py;
        heading = square;
        if (inX < inY) x = Math.abs(left) < Math.abs(right) ? px - left : px + right;
        else y = Math.abs(bottom) < Math.abs(top) ? py - bottom : py + top;
        return true;
    }

    private double shift(double p, double h) {

        double under = low - (p - reach(h + Math.PI)), over = p + reach(h) - high;
        return under > 0 ? under : over > 0 ? -over : 0;
    }

    //how far the frame sticks out along +axis, h = heading from that axis
    private double reach(double h) {

        double c = Math.cos(h);
        return (c > 0 ? c * front : -c * back) + Math.abs(Math.sin(h)) * side;
    }
}
