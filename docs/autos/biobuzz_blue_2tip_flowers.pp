{
 "version": "2.0.0",
 "startPoint": {
  "x": 107.29,
  "y": 134.7,
  "headingDeg": 90.0,
  "locked": false
 },
 "lines": [
  {
   "id": "line-0",
   "color": "#2563eb",
   "name": "Back off the wall 7.5 in so the dropdown can drop",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 2450,
   "waitBeforeName": "",
   "waitAfterName": "Dropdown down, shoot 4 preload (blocker open)",
   "kind": "atomic",
   "endPoint": {
    "x": 107.29,
    "y": 127.2
   },
   "controlPoints": [],
   "heading": {
    "type": "constant",
    "degrees": 90.0
   }
  },
  {
   "id": "line-1",
   "color": "#2563eb",
   "name": "To GARDEN stage: strafes most of the way, arrives straight 2 in off the side wall",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 0,
   "waitBeforeName": "",
   "waitAfterName": "",
   "kind": "atomic",
   "endPoint": {
    "x": 132.93,
    "y": 124.0
   },
   "controlPoints": [
    {
     "x": 111.0,
     "y": 120.0
    },
    {
     "x": 132.93,
     "y": 114.0
    }
   ],
   "heading": {
    "type": "constant",
    "degrees": 90.0
   }
  },
  {
   "id": "line-2",
   "color": "#2563eb",
   "name": "Creep straight into the GARDEN",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 0,
   "waitBeforeName": "",
   "waitAfterName": "",
   "kind": "atomic",
   "endPoint": {
    "x": 132.93,
    "y": 134.47
   },
   "controlPoints": [],
   "heading": {
    "type": "constant",
    "degrees": 90.0
   }
  },
  {
   "id": "line-3",
   "color": "#2563eb",
   "name": "Strafe right to the side wall (sweeps all 4)",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 200,
   "waitBeforeName": "",
   "waitAfterName": "take 4",
   "kind": "atomic",
   "endPoint": {
    "x": 134.93,
    "y": 134.47
   },
   "controlPoints": [],
   "heading": {
    "type": "constant",
    "degrees": 90.0
   }
  },
  {
   "id": "line-4",
   "color": "#2563eb",
   "name": "Out of the GARDEN along the end wall (off the partners' wall tiles)",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 0,
   "waitBeforeName": "",
   "waitAfterName": "",
   "kind": "atomic",
   "endPoint": {
    "x": 106.3,
    "y": 129.2
   },
   "controlPoints": [
    {
     "x": 134.93,
     "y": 131.0
    },
    {
     "x": 118.0,
     "y": 131.0
    }
   ],
   "heading": {
    "type": "constant",
    "degrees": 90.0
   }
  },
  {
   "id": "line-4b",
   "color": "#2563eb",
   "name": "Straight, turning the first 90",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 0,
   "waitBeforeName": "",
   "waitAfterName": "",
   "kind": "atomic",
   "endPoint": {
    "x": 106.3,
    "y": 105.3
   },
   "controlPoints": [],
   "heading": {
    "type": "linear",
    "startDeg": 90.0,
    "endDeg": 180.0
   }
  },
  {
   "id": "line-4c",
   "color": "#2563eb",
   "name": "Sideways past the HIVE, off the partners' tiles",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 0,
   "waitBeforeName": "",
   "waitAfterName": "",
   "kind": "atomic",
   "endPoint": {
    "x": 110.0,
    "y": 38.3
   },
   "controlPoints": [],
   "heading": {
    "type": "constant",
    "degrees": 180.0
   }
  },
  {
   "id": "line-4d",
   "color": "#2563eb",
   "name": "Straight, turning the last 90",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 0,
   "waitBeforeName": "",
   "waitAfterName": "",
   "kind": "atomic",
   "endPoint": {
    "x": 107.5,
    "y": 20.8
   },
   "controlPoints": [],
   "heading": {
    "type": "linear",
    "startDeg": 180.0,
    "endDeg": -90.0
   }
  },
  {
   "id": "line-5",
   "color": "#2563eb",
   "name": "Onto the wall beside the FLOWER (then creeps the last 3 in to the wall)",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 1800,
   "waitBeforeName": "",
   "waitAfterName": "Shoot GARDEN 4 from the wall: TIP 2 starts",
   "kind": "atomic",
   "endPoint": {
    "x": 108.45,
    "y": 12.53
   },
   "controlPoints": [],
   "heading": {
    "type": "constant",
    "degrees": -90.0
   }
  },
  {
   "id": "line-6",
   "color": "#2563eb",
   "name": "Back off the wall, arc to the stage 20.7 in off the FLOWER",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 400,
   "waitBeforeName": "",
   "waitAfterName": "FIArm down",
   "kind": "atomic",
   "endPoint": {
    "x": 94.47,
    "y": 24.47
   },
   "controlPoints": [
    {
     "x": 108.45,
     "y": 19.69
    },
    {
     "x": 100.06,
     "y": 24.47
    }
   ],
   "heading": {
    "type": "constant",
    "degrees": -90.0
   }
  },
  {
   "id": "line-7",
   "color": "#2563eb",
   "name": "Creep into the FLOWER (by distance, stops on the stall if the bar meets the wall)",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 1000,
   "waitBeforeName": "",
   "waitAfterName": "FIArm feeds",
   "kind": "atomic",
   "endPoint": {
    "x": 94.475,
    "y": 12.47
   },
   "controlPoints": [],
   "heading": {
    "type": "constant",
    "degrees": -90.0
   }
  },
  {
   "id": "line-8",
   "color": "#2563eb",
   "name": "Back to the stage, dropdown down (FIArm stays down)",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 1400,
   "waitBeforeName": "",
   "waitAfterName": "intake the 4, FIArm up",
   "kind": "atomic",
   "endPoint": {
    "x": 94.47,
    "y": 24.47
   },
   "controlPoints": [],
   "heading": {
    "type": "constant",
    "degrees": -90.0
   }
  },
  {
   "id": "line-9",
   "color": "#2563eb",
   "name": "Front right against the wall, FIArm up (creeps the last 3 in)",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 1800,
   "waitBeforeName": "",
   "waitAfterName": "Shoot the FLOWER 4: TIP 2 = 8",
   "kind": "atomic",
   "endPoint": {
    "x": 108.45,
    "y": 9.53
   },
   "controlPoints": [],
   "heading": {
    "type": "constant",
    "degrees": -90.0
   }
  },
  {
   "id": "line-11",
   "color": "#2563eb",
   "name": "Park (just inside the LOADING ZONE)",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 0,
   "waitBeforeName": "",
   "waitAfterName": "",
   "kind": "atomic",
   "endPoint": {
    "x": 126.85,
    "y": 23.0
   },
   "controlPoints": [],
   "heading": {
    "type": "constant",
    "degrees": -90.0
   }
  },
  {
   "id": "line-12",
   "color": "#a3a3a3",
   "name": "IF >= 10.5 s left: to the alliance FLOWER instead",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 400,
   "waitBeforeName": "",
   "waitAfterName": "FIArm down",
   "kind": "atomic",
   "endPoint": {
    "x": 121.03,
    "y": 94.75
   },
   "controlPoints": [
    {
     "x": 120.0,
     "y": 34.0
    },
    {
     "x": 122.0,
     "y": 74.0
    }
   ],
   "heading": {
    "type": "linear",
    "startDeg": -90.0,
    "endDeg": 0.0
   }
  },
  {
   "id": "line-13",
   "color": "#a3a3a3",
   "name": "Creep into the alliance FLOWER",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 1000,
   "waitBeforeName": "",
   "waitAfterName": "take 4",
   "kind": "atomic",
   "endPoint": {
    "x": 128.53,
    "y": 94.75
   },
   "controlPoints": [],
   "heading": {
    "type": "constant",
    "degrees": 0.0
   }
  },
  {
   "id": "line-14",
   "color": "#a3a3a3",
   "name": "Back out",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 0,
   "waitBeforeName": "",
   "waitAfterName": "",
   "kind": "atomic",
   "endPoint": {
    "x": 121.03,
    "y": 94.75
   },
   "controlPoints": [],
   "heading": {
    "type": "constant",
    "degrees": 0.0
   }
  },
  {
   "id": "line-15",
   "color": "#a3a3a3",
   "name": "Park low with 4",
   "locked": false,
   "waitBeforeMs": 0,
   "waitAfterMs": 0,
   "waitBeforeName": "",
   "waitAfterName": "",
   "kind": "atomic",
   "endPoint": {
    "x": 126.85,
    "y": 50.4
   },
   "controlPoints": [
    {
     "x": 120.0,
     "y": 78.0
    },
    {
     "x": 128.0,
     "y": 58.0
    }
   ],
   "heading": {
    "type": "linear",
    "startDeg": 0.0,
    "endDeg": -90.0
   }
  }
 ],
 "shapes": [
  {
   "id": "biobuzz-red-hive",
   "name": "Red HIVE",
   "vertices": [
    {
     "x": 46,
     "y": 50
    },
    {
     "x": 48.6,
     "y": 50
    },
    {
     "x": 48.6,
     "y": 91.4
    },
    {
     "x": 46,
     "y": 91.4
    }
   ],
   "color": "#dc2626",
   "fillColor": "#ff6b6b"
  },
  {
   "id": "biobuzz-blue-hive",
   "name": "Blue HIVE",
   "vertices": [
    {
     "x": 96.5,
     "y": 91.4
    },
    {
     "x": 93.9,
     "y": 91.4
    },
    {
     "x": 93.9,
     "y": 50
    },
    {
     "x": 96.5,
     "y": 50
    }
   ],
   "color": "#2563eb",
   "fillColor": "#60a5fa"
  },
  {
   "id": "biobuzz-flower-top",
   "name": "Scoring-Side FLOWER",
   "vertices": [
    {
     "x": 43.4,
     "y": 141.5
    },
    {
     "x": 50.1,
     "y": 141.5
    },
    {
     "x": 50.1,
     "y": 139.4
    },
    {
     "x": 46.75,
     "y": 137.7
    },
    {
     "x": 43.4,
     "y": 139.4
    }
   ],
   "color": "#dc2626",
   "fillColor": "#ff6b6b"
  },
  {
   "id": "biobuzz-flower-right",
   "name": "Blue Alliance FLOWER",
   "vertices": [
    {
     "x": 141.5,
     "y": 98.1
    },
    {
     "x": 139.4,
     "y": 98.1
    },
    {
     "x": 137.7,
     "y": 94.75
    },
    {
     "x": 139.4,
     "y": 91.4
    },
    {
     "x": 141.5,
     "y": 91.4
    }
   ],
   "color": "#2563eb",
   "fillColor": "#60a5fa"
  },
  {
   "id": "biobuzz-flower-bottom",
   "name": "Audience-Side FLOWER",
   "vertices": [
    {
     "x": 91.15,
     "y": 0
    },
    {
     "x": 97.8,
     "y": 0
    },
    {
     "x": 97.8,
     "y": 2.1
    },
    {
     "x": 94.5,
     "y": 3.8
    },
    {
     "x": 91.15,
     "y": 2.1
    }
   ],
   "color": "#2563eb",
   "fillColor": "#60a5fa"
  },
  {
   "id": "biobuzz-flower-left",
   "name": "Red Alliance FLOWER",
   "vertices": [
    {
     "x": 0,
     "y": 50.35
    },
    {
     "x": 2.1,
     "y": 50.35
    },
    {
     "x": 3.8,
     "y": 47
    },
    {
     "x": 2.1,
     "y": 43.65
    },
    {
     "x": 0,
     "y": 43.65
    }
   ],
   "color": "#dc2626",
   "fillColor": "#ff6b6b"
  },
  {
   "id": "partners-0",
   "name": "Blue partners (wall tiles)",
   "vertices": [
    {
     "x": 144,
     "y": 120
    },
    {
     "x": 120,
     "y": 120
    },
    {
     "x": 120,
     "y": 48
    },
    {
     "x": 144,
     "y": 48
    }
   ],
   "color": "#f59e0b",
   "fillColor": "#fcd34d"
  },
  {
   "id": "partners-1",
   "name": "Blue partners (far wall tiles)",
   "vertices": [
    {
     "x": 144,
     "y": 24
    },
    {
     "x": 120,
     "y": 24
    },
    {
     "x": 120,
     "y": 0
    },
    {
     "x": 144,
     "y": 0
    }
   ],
   "color": "#f59e0b",
   "fillColor": "#fcd34d"
  }
 ],
 "sequence": [
  {
   "kind": "path",
   "lineId": "line-0"
  },
  {
   "kind": "path",
   "lineId": "line-1"
  },
  {
   "kind": "path",
   "lineId": "line-2"
  },
  {
   "kind": "path",
   "lineId": "line-3"
  },
  {
   "kind": "path",
   "lineId": "line-4"
  },
  {
   "kind": "path",
   "lineId": "line-4b"
  },
  {
   "kind": "path",
   "lineId": "line-4c"
  },
  {
   "kind": "path",
   "lineId": "line-4d"
  },
  {
   "kind": "path",
   "lineId": "line-5"
  },
  {
   "kind": "path",
   "lineId": "line-6"
  },
  {
   "kind": "path",
   "lineId": "line-7"
  },
  {
   "kind": "path",
   "lineId": "line-8"
  },
  {
   "kind": "path",
   "lineId": "line-9"
  },
  {
   "kind": "path",
   "lineId": "line-11"
  },
  {
   "kind": "path",
   "lineId": "line-12"
  },
  {
   "kind": "path",
   "lineId": "line-13"
  },
  {
   "kind": "path",
   "lineId": "line-14"
  },
  {
   "kind": "path",
   "lineId": "line-15"
  }
 ],
 "pathChains": [],
 "fieldPoints": [],
 "robot": {
  "forwardVelocity": 75,
  "strafeVelocity": 65,
  "aVelocity": 3.141592653589793,
  "kFriction": 0.1,
  "rLength": 15.5,
  "rWidth": 15.3,
  "safetyMargin": 1,
  "maxAcceleration": 30,
  "maxDeceleration": 30
 },
 "settings": {
  "forwardVelocity": 75,
  "strafeVelocity": 65,
  "aVelocity": 3.141592653589793,
  "kFriction": 0.1,
  "rLength": 15.5,
  "rWidth": 15.3,
  "safetyMargin": 1,
  "maxAcceleration": 30,
  "maxDeceleration": 30,
  "fieldMap": "biobuzz.webp"
 }
}