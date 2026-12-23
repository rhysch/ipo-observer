@echo off
pushd "%~dp0" || exit /b 1
if not exist ipo-observer.exe (
  go build -buildvcs=false -o ipo-observer.exe .
  if errorlevel 1 (
    echo Install Go 1.22 or later and check the build error above.
    pause
    popd
    exit /b 1
  )
)
ipo-observer.exe -fresh -open
if errorlevel 1 pause
popd
