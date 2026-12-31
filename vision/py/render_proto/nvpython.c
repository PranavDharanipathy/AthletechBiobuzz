// python.exe that asks Optimus for the NVIDIA GPU (OpenGL has no adapter choice on Windows).
// gcc -O2 -municode -mwindows nvpython.c -o nvpython.exe ; run with PYTHONHOME + the venv's site-packages on PYTHONPATH
#include <windows.h>
__declspec(dllexport) DWORD NvOptimusEnablement = 1;
__declspec(dllexport) int AmdPowerXpressRequestHighPerformance = 1;
typedef int (*Main)(int, wchar_t **);
int WINAPI wWinMain(HINSTANCE a, HINSTANCE b, PWSTR c, int d) {
    wchar_t dir[MAX_PATH], dll[MAX_PATH];
    if (!GetEnvironmentVariableW(L"PYTHONHOME", dir, MAX_PATH)) return 90;
    SetDllDirectoryW(dir);
    wsprintfW(dll, L"%s\\python314.dll", dir);
    HMODULE m = LoadLibraryW(dll);
    if (!m) return 91;
    Main f = (Main) GetProcAddress(m, "Py_Main");
    return f ? f(__argc, __wargv) : 92;
}
