@echo off
chcp 65001 >nul
setlocal

rem ============================================================
rem  pi_loc_env_wizard 一键构建 (Windows)
rem  产物: pi-env.exe / pi-env  向导 (Windows x86-64 / Linux x86-64 交叉编译)
rem        pi-ui.exe / pi-ui    环境启动器 (Windows x86-64 / Linux x86-64 交叉编译)
rem ============================================================

cd /d "%~dp0"

rem ---- 定位 go: PATH > %USERPROFILE%\sdk\go* > Program Files\Go ----
rem 注意: where 不接受绝对路径做模式，路径候选必须用 if exist 判断
set "GO="
where go >nul 2>nul
if not errorlevel 1 set "GO=go"
if not defined GO (
    for /d %%D in ("%USERPROFILE%\sdk\go*") do if exist "%%D\bin\go.exe" set "GO=%%D\bin\go.exe"
)
if not defined GO if exist "%ProgramFiles%\Go\bin\go.exe" set "GO=%ProgramFiles%\Go\bin\go.exe"
if not defined GO (
    echo [build] ERROR: not find go toolchain
    exit /b 1
)

echo [build] go: %GO%

echo [build] vet ...
"%GO%" vet . .\cmd\pi-ui
if errorlevel 1 exit /b 1

echo [build] pi-env.exe ...
"%GO%" build -o pi-env.exe .
if errorlevel 1 exit /b 1

echo [build] pi-env ...
set "GOOS=linux"
set "GOARCH=amd64"
"%GO%" build -o pi-env .
set "GOOS="
set "GOARCH="
if errorlevel 1 exit /b 1

echo [build] pi-ui.exe ...
"%GO%" build -o pi-ui.exe .\cmd\pi-ui
if errorlevel 1 exit /b 1

echo [build] pi-ui ...
set "GOOS=linux"
set "GOARCH=amd64"
"%GO%" build -o pi-ui .\cmd\pi-ui
set "GOOS="
set "GOARCH="
if errorlevel 1 exit /b 1

echo [build] OK: %~dp0pi-env.exe ^& pi-env ^& pi-ui.exe ^& pi-ui
exit /b 0
