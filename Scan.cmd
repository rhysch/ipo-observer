@echo off
cd /d "%~dp0"
Sentinel.exe -once
start "" "Offline.html"
echo Load the JSON report from runs using New analysis.
pause
