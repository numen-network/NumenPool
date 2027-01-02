@echo off
setlocal
title Numen Pool v2.0.0 - Configurable Pool
pushd "%~dp0" || exit /b 1
wsl.exe -e bash scripts/setup-and-start.sh
set "rc=%errorlevel%"
popd
echo Press any key to close...
pause >nul
exit /b %rc%
