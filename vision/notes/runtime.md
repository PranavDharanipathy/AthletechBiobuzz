# Shot Cam: the laptop runtime (2026-12-29)

M = measured here, S = a source says so, G = my guess or arithmetic.

## Pick

**One Go exe, no cgo** (`bb shotcam`, or a double-click copy), Media Foundation (MF) for the camera, ONNX Runtime (ORT) C API
loaded from a DLL next to the exe, DirectML for any GPU, CPU as the always-there fallback, page on http://127.0.0.1.

- Folder to ship: exe ~3 MB + `onnxruntime.dll` 17 MB (DirectML build 1.24.4) + `DirectML.dll` 18.5 MB + model 0.6-2 MB = ~40 MB.
  No installer or admin rights by design; not yet tried on a second PC.
- M: pure Go (`CGO_ENABLED=0`, 2.9 MB exe) ran the same model on CPU, DirectML (both GPUs), the CUDA plugin EP and the WebGPU
  plugin EP, and read H.264 and MJPEG 1080p files through `IMFSourceReader` to NV12. Prototypes: `runtime/ortbench`, `runtime/mfread`.
- NOT shown: opening a real camera (it stayed off). File and camera use the same reader calls after the source is made; the
  camera part (`MFEnumDeviceSources`, `ActivateObject`, `MFCreateSourceReaderFromMediaSource`, controls) is unwritten.

## The numbers are from an overloaded PC

All runs: CPU 97-100% busy the whole time (queue ~140, ~950 MB RAM free, ~11,800 pages/s read in when I looked), my process below
normal priority. The quiet gate never opened. GPU memory was 7364 of 8151 MB used when checked at the end. So start-up times and
p95/max say nothing about a normal laptop; the p50s are upper-ish values. **Rerun on a quiet PC before choosing model size.**

Test nets: plain-conv heatmap net, random weights. "s" 0.53 M parameters: 2.08 GMAC at 640x640, 0.52 at 320, 2.65 at 960x544, 10.6 at
1920x1088. "m" 1.47 M: 5.08 at 640, 25.9 at 1080p. "nv" = s with raw uint8 NV12 inputs (space-to-depth in the graph).

| run (M) | p50 flat-out | p50 at 30 fps pace | CPU time a frame |
|---|---|---|---|
| RTX 5070, DirectML, s 640 | 3.1 / 3.4 ms (two runs) | 7.7 / 3.5 | |
| RTX 5070, DirectML, s 1080p | 28.5 | 34.5 | |
| RTX 5070, DirectML, m 1080p | 22.9 (bigger net, faster: noise) | 20.9 | |
| RTX 5070, DirectML, nv 1080p | 118 (GPU memory nearly full) | 136 | 4.5 ms |
| Radeon 890M, DirectML, s 640 | 9.8 / 15.9 | 9.1 / 10.1 | |
| Radeon 890M, DirectML, nv 640 | 9.6 | 12.2 | 1.9 ms |
| Radeon 890M, DirectML, s 960x544 | 27.2 | 17.2 | |
| Radeon 890M, DirectML, s 1080p | 38.6 | 38.9 | |
| Radeon 890M, DirectML, nv 1080p | 45.3 | 27.9 | 17 ms |
| CUDA plugin 0.4.0, s 640 | 26.7 | 7.1 | |
| WebGPU plugin 0.6.0 on the 890M, s 640 | 40.9 | 26.0 | |
| CPU 1 thread, s 320 | 19.7 | 31.5 | 13.7 ms |
| CPU 1 thread, s 320, EcoQoS (Windows' efficiency mode) | 50.0 | 46.8 | 16.0 |
| CPU 4 threads, s 640 | 27.1 (first run) / 277 | 64.5 / 64.5 | 100 |
| CPU 4 threads, s 640 int8 (QDQ) | 23.7 | 33.8 | 53.5 |
| CPU 4 threads, nv 640 | 55.3 | 66.5 | 62.9 |
| CPU 8 threads, s 1080p | 425 | 304 | |

What holds in spite of the load:
- A 640 crop is within 33 ms at p50 on both GPUs. Full 1080p is not safely within it on either.
- CPU time a frame at 640: fp32 100 ms, NV12 input 63 ms, int8 54 ms. So a CPU-only laptop gets crops of ~320-640, not 1080p, and may lag.
- One DirectML session on the RTX card **failed to start**: HRESULT 0x8876017C (D3DERR_OUTOFVIDEOMEMORY by its code); I infer the card was full.
  A failed or slow GPU must drop to the next device by itself.
- Not run: TensorRT, OpenVINO, Vitis AI/NPU, the WebGPU EP on the RTX card, power-plan changes (it was on "Performance", on AC;
  only the EcoQoS run above).

Start-up seen (loaded PC, not representative): CPU session 0.4-16 s (108 s in the Eco run), DirectML 2-131 s, CUDA 1.3 s + a 69 s first run.
ORT's default `cudnn_conv_algo_search` is EXHAUSTIVE (S), which may be part of that; not separated from paging.

**Design that follows:** open on the CPU session at once, build the GPU session in the background, time it, swap in the faster.
Keep a 5-10 s frame ring and let the net run behind: only the result after the burst has to be quick. A 2.5 s burst = 75 frames.

## Media Foundation from Go (M, files as the stand-in, same loaded PC)

- MJPEG 1080p read + decode to NV12: p50 4.9 and 14.5 ms (two runs). H.264 match video: 11.2 and 17.6 ms.
- Copy NV12 out: p50 0.5-1.0 ms. So zero-copy to the GPU saves about a millisecond a frame; not worth the D3D11/D3D12 sharing code.
- 640 crop to float RGB in plain Go: 1.8-3.9 ms. Avoidable: feed uint8 NV12 to the model.
- Full-frame luma difference in plain Go: 1.7-2.9 ms. A cheap motion gate is affordable.
- ffmpeg pipe: 15 s of match video took 65 s and the first frame 41 s, on the loaded PC (MF first frame there: 24-34 s). No verdict on
  speed. Raw video through a pipe carries no timestamps, and it's one more process and a big binary. Keep ffmpeg for offline work.
- Trap: ffmpeg eats stdin; always pass `-nostdin`.

## This webcam (M: read from the registry, camera not opened)

`VID_3277&PID_0059`, on a USB hub port. Values: `UVC-MJPGTranslationSubType=YUY2`, `EnableDshowRedirection=1`, `UVC-FSMEnableMsEffects=1`,
`UVC-EnablePlatformDmft=1`, `PowerlineFrequency=2`. Windows also lists a "Windows Studio Effects Camera" component.

- **It is probably MJPEG inside** (G): raw 1080p30 is 93 MB/s (NV12) or 124 (YUY2), more than USB 2.0's 60 MB/s; I didn't read the link speed.
  Expect JPEG blocks around small fast balls: train on MJPEG-compressed images.
- **Studio Effects look opted in** (G from the registry name). S: an effect turned on in Settings applies to every app. Automatic framing crops and
  zooms, which would silently break the pose. The program should set framing to manual, blur and eye contact off, and read them back.
- **Platform DMFT = face-based exposure region** (S, for cameras with UVC 1.5 ROI): people walking in could move the exposure. Lock exposure.
- Low-light compensation lets the camera drop below 30 fps (S): turn it off, and check the real rate from the timestamps.
- Exposure control is in log2 seconds (S): -7 = 1/128 s, -8 = 1/256. At 250 in/s a ball moves 2.0 / 1.0 in in that time (arithmetic).
  Whether this camera accepts manual exposure or focus is unknown.

## Timestamps

- MF: `MFSampleExtension_DeviceTimestamp` = driver's stamp, 100 ns, same epoch as QPC (S, Microsoft). `ReadSample`'s time is relative to
  stream start (S). I found no source saying whether usbvideo.sys stamps start of exposure, start of transfer or arrival.
- One vendor (EPIX) says stamps are typically made when the image is supplied to the frame server (S, about their own driver).
- So: use DeviceTimestamp, also log QPC at arrival, fit time = a + b * frame number over the session, flag gaps over 1.5 frames as drops.
  Speed needs only b. The offset `a` against the robot is a constant to calibrate (ball seen leaving vs the flywheel's dip).
- Rolling shutter: a row offset of up to one readout (unknown); model as t = t_frame + k * row and fit k.
- OpenCV 5.x MSMF source: exposes sample time as POS_MSEC, never reads DeviceTimestamp (M, read the code). It turns hardware transforms on by
  default; forum users report slow opening. nokhwa's Windows code passes None for the timestamp (M, read the code), so it's out.
- ffmpeg dshow n8.1: uses the device sample time by default, falls back to graph time (M, read the code).
- Latency MF vs DirectShow: no good measurement found. One issue quotes 18.1 vs 17.9 ms p50 for one capture card, method not given. Latency
  hardly matters here; timestamps do.

## Runtimes compared

| option | works on | extra size | verdict |
|---|---|---|---|
| ORT + DirectML 1.24.4 | any DX12 GPU | ~18.5 MB | **use**; "sustained engineering", no new features (S). Last release 2026-03 |
| ORT CPU 1.32.0 | all x64 | none | **always include**; int8 model for it |
| ORT CUDA plugin 0.4.0 | NVIDIA | 201 MB + ~1 GB of cuBLAS/cuDNN (sizes read from torch's folder) | no: too big to hand to a student |
| TensorRT RTX EP | RTX 30xx+ | just under 200 MB (S) | later, only if DirectML is too slow |
| WebGPU plugin 0.6.0 | DX12 GPUs | 14 MB + dxcompiler 18 MB | backup if DirectML dies; Microsoft advises it for special cases only (S) |
| OpenVINO 2026.5.1 | Intel first | 88 MB wheel | not run; no need |
| Vitis AI (NPU) | Ryzen AI | needs AMD's driver/EP; int8 or BF16 model; first compile "may take a few minutes" (S) | no: one laptop only |
| Windows ML 2.x | Win 11 24H2+ for the vendor EPs | ~41 MB self-contained (S) | the way forward from DirectML; ORT C API again |

Trap (M): `C:\Windows\System32\onnxruntime.dll` exists. Load ours by full path, or an old Windows one can be picked up.
DirectML's build knows C API version 24; asking for 32 returns nothing (M). Ask for 24.

Python 3.14 wheels on PyPI today (M): onnxruntime 1.32.0, onnxruntime-gpu 1.32.0 (158 MB, CUDA 13 by default since 1.27, S), onnxruntime-directml
1.24.4, onnxruntime-windowsml 1.30.1, openvino 2026.5.1, PyNvVideoCodec 3.0.0, PyAV 19.1.0 (cp312-abi3). None for onnxruntime-openvino
1.24.1 or torch-directml. These all install the same `onnxruntime` module: never two in one venv.

Languages:
- **Go**: matches `bb`, one exe, proven above. Weak spots: hand-written COM calls, no SIMD, `yalue/onnxruntime_go` needs cgo (so call the DLL directly).
- **Rust**: `windows` + `ort` (2.0.0-rc.15, still a pre-release; has directml, load-dynamic) would do it as well. A second toolchain beside `bb`.
- **C++ (msys gcc)**: works, but its mfidl.h lacks the DeviceTimestamp GUID (M), and Microsoft's C++ route for Windows ML assumes Visual Studio (S).
- **C# AOT**: dotnet isn't installed. **Python**: right for training; as a product it's an interpreter plus packages.

## Window and robot link (design, not built)

- Page served on 127.0.0.1 only (no firewall question expected, G), opened in the default browser; JPEG frames + JSON over one WebSocket.
- USB: `adb forward tcp:<port> tcp:31666`, then talk to 127.0.0.1:<port>. Clock offset by ping-pong, keep the lowest round trips.
- Capture thread locked to its OS thread, a bit above normal priority; the net below normal.

## Claude as a second opinion (docs read; **not run**: this job's shell refuses the command, so time and cost are unknown)

One call after a burst, only for balls the tracker marked unclear, one contact sheet for the burst, never waited on.

    claude -p --input-format stream-json --output-format stream-json --verbose --model sonnet --effort low
      --tools "" --strict-mcp-config --safe-mode --no-session-persistence --permission-prompts none --max-turns 3
      --system-prompt "<rules for judging a ball>" --json-schema '<verdict per ball: in|out|unclear, confidence>'

stdin, one line, then close it:

    {"type":"user","message":{"role":"user","content":[{"type":"text","text":"..."},{"type":"image","source":{"type":"base64","media_type":"image/jpeg","data":"..."}}]},"parent_tool_use_id":null}

- **Don't use `--bare`**: it ignores the plan login and wants an API key (S). It's said to become the default for `-p` later: pin the behaviour, check for it.
- **Remove `ANTHROPIC_API_KEY` from the child's environment**: in `-p` the key is always used when present (S), which would be paid API.
- `claude auth status` exits 0 if logged in, 1 if not (S); `authMethod` should be `claude.ai`. Check once at start; if not, hide the feature.
- Plan sign-in `-p` use draws from the normal plan limits (S, help page dated 2026-10-30). The same page: a planned change for June 15 2026 is paused.
- Read the `result` line: treat as no answer if `is_error` is true (subtype can still say "success"), or `structured_output` is missing, or exit != 0 (S).
- Retries: 10 by default; set `CLAUDE_CODE_MAX_RETRIES=1`, `API_TIMEOUT_MS=45000`, and our own 60 s limit on the whole process tree (S for the names).
- After a usage-limit or login error: stop asking for the session, say so in one line, go on without it.
- Images: 28 px patches, up to 2576 px long edge / 4784 tokens on newer models (S). Docs warn of errors under 200 px and approximate coordinates: enlarge
  the crops, ask in/out/unclear only, never positions.
- Hide its window (CREATE_NO_WINDOW), run it in an empty folder.
- It sends pictures to Anthropic. People may be in frame: crop to ball and CELL, and make it opt-in.
- To check on a real run: whether these flags combine as written (`--safe-mode` with `--system-prompt`, `--json-schema` within 3 turns).

## Files

`runtime/ortbench` (speed test; `-ep cpu|dml|plugin -dev -model -threads -nv12 -eco -gate`), `runtime/mfread`, `runtime/mk_models.py`, `runtime/mk2.py`,
raw logs `runtime/suite.txt`, `suite2.txt`, `suite3.txt`. Data and DLLs: `vision/data/runtime` (763 MB, 344 MB of it downloads, SOURCES.tsv).
I added onnx, ml_dtypes and protobuf to the shared venv.

## Sources

- ORT releases https://github.com/microsoft/onnxruntime/releases ; CUDA EP https://onnxruntime.ai/docs/execution-providers/CUDA-ExecutionProvider.html
- DirectML EP https://onnxruntime.ai/docs/execution-providers/DirectML-ExecutionProvider.html ; TensorRT RTX https://onnxruntime.ai/docs/execution-providers/TensorRTRTX-ExecutionProvider.html
- Vitis AI EP https://onnxruntime.ai/docs/execution-providers/Vitis-AI-ExecutionProvider.html
- Windows ML EPs https://learn.microsoft.com/en-us/windows/ai/new-windows-ml/supported-execution-providers ; deploy https://learn.microsoft.com/en-us/windows/ai/new-windows-ml/distributing-your-app
- WebGPU EP https://learn.microsoft.com/en-us/windows/ai/new-windows-ml/webgpu-ep
- DeviceTimestamp https://learn.microsoft.com/en-us/windows/win32/medfound/mfsampleextension-devicetimestamp ; MF_LOW_LATENCY https://learn.microsoft.com/en-us/windows/win32/medfound/mf-low-latency
- Share mode https://learn.microsoft.com/en-us/windows/win32/medfound/mf-devsource-attribute-frameserver-share-mode
- UVC extensions https://learn.microsoft.com/en-us/windows-hardware/drivers/stream/uvc-extensions-1-5 ; UVC guide https://learn.microsoft.com/en-us/windows-hardware/drivers/stream/uvc-camera-implementation-guide
- DShow Bridge https://learn.microsoft.com/en-us/windows-hardware/drivers/stream/dshow-bridge-implementation-guidance-for-usb-video-class-devices
- Studio Effects https://learn.microsoft.com/en-us/windows/apps/develop/windows-integration/studio-effects ; framing https://learn.microsoft.com/en-us/windows-hardware/drivers/stream/ksproperty-cameracontrol-extended-digitalwindow
- Low light https://learn.microsoft.com/en-us/windows-hardware/drivers/stream/ksproperty-cameracontrol-auto-exposure-priority ; exposure units https://learn.microsoft.com/en-us/windows/win32/api/strmif/ne-strmif-cameracontrolproperty
- EPIX (search excerpt only) https://www.epixinc.com/support/app_mffs.htm ; MF vs DShow figure https://github.com/pwn233/xReveal/issues/4
- Code read: OpenCV `cap_msmf.cpp` (5.x), FFmpeg n8.1 `dshow_pin.c`, nokhwa `nokhwa-bindings-windows/src/lib.rs`, ort `Cargo.toml` ; https://github.com/yalue/onnxruntime_go
- OpenCV slow open (forum) https://forum.opencv.org/t/the-msmf-backend-is-slow-to-acquire-the-initial-frame/24121
- Claude: https://code.claude.com/docs/en/headless ; /cli-reference ; /env-vars ; /errors ; /agent-sdk/streaming-vs-single-mode
- Plan use https://support.claude.com/en/articles/15036540-use-the-claude-agent-sdk-with-your-claude-plan ; vision https://platform.claude.com/docs/en/build-with-claude/vision
