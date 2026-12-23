@echo off
pushd "%~dp0" || exit /b 1
Sentinel.exe -fresh -open
if errorlevel 1 pause
popd
