# kernel

A library is only used if the hash of today's `<name>.c` is compiled into it (`<name>_stamp()`): Python gets it with `load.load('<name>')`, which takes `kernel.dll` or `<name>-<hash>.dll` if the stamp fits, else builds `<name>-<hash>.dll` (a new name, so a loaded DLL is never overwritten), else raises `load.Stale` with a sentence; never compare file times, never load a DLL by hand.
