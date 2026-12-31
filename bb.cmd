@echo off
setlocal
set "BB_ROOT="
set "BB_SAME="
for %%G in (go.exe) do if "%%~$PATH:G"=="" set "PATH=%PATH%;C:\Program Files\Go\bin"
set "BB_X="
if exist "%~dp0go\.bb\bb.current" set /p BB_X=<"%~dp0go\.bb\bb.current"
if not defined BB_X goto boot
if not exist "%~dp0go\.bb\%BB_X%" goto boot
"%~dp0go\.bb\%BB_X%" %*
exit /b %errorlevel%
:boot
where go >nul 2>nul
if errorlevel 1 (
echo bb needs Go 1.27 or newer: https://go.dev/dl 1>&2
exit /b 2
)
set "BB_CWD=%CD%"
set "BB_BOOT=%~dp0go"
set "GOENV=off"
set "GOFLAGS=-buildvcs=false"
set "CGO_ENABLED=0"
set "GOOS="
set "GOARCH="
set "GOWORK=off"
go run -C "%~dp0go" ./cmd/bb %*
exit /b %errorlevel%
