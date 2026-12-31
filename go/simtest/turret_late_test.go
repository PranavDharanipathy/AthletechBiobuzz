package simtest

import "biobuzz/sim/simcode"

// the plant's deadTime counts from when the volts are sent, and that is this much after the encoder was read (turret.readToSend)
var turretReadToSend = simcode.TurretScenario_READ_TO_SEND

func turretSent(read float64) float64 { return read + turretReadToSend }
