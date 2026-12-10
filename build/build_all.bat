@echo off
chcp 65001 >nul
setlocal
set CGO_ENABLED=0
cd /d "%~dp0.."

if not exist dist mkdir dist
if not exist dist\istoreos\init.d mkdir dist\istoreos\init.d

echo [1/3] Building Windows tray (GUI subsystem, no console window)...
go build -trimpath -mod=vendor -ldflags "-H windowsgui -s -w" -o "dist\远程启动服务端.exe" .\cmd\tray
if errorlevel 1 goto fail

echo [2/3] Building gateway linux/amd64...
set GOOS=linux
set GOARCH=amd64
go build -trimpath -mod=vendor -ldflags "-s -w" -o "dist\istoreos\remote-gateway-linux-amd64" ./cmd/gateway
if errorlevel 1 goto fail

echo [3/3] Building gateway linux/arm64...
set GOARCH=arm64
go build -trimpath -mod=vendor -ldflags "-s -w" -o "dist\istoreos\remote-gateway-linux-arm64" ./cmd/gateway
if errorlevel 1 goto fail
set GOOS=
set GOARCH=

copy /Y configs\gateway.example.json dist\istoreos\gateway.example.json >nul
copy /Y deploy\istoreos\init.d\remote-gateway dist\istoreos\init.d\remote-gateway >nul

if /I "%~1"=="apk" (
  echo [extra] Building Android APK...
  cd android
  call flutter pub get
  if errorlevel 1 goto fail
  call flutter build apk --release
  if errorlevel 1 goto fail
  copy /Y build\app\outputs\flutter-apk\app-release.apk ..\dist\remote-launcher.apk >nul
  cd ..
)

echo.
echo Build OK. Output:
echo   dist\远程启动服务端.exe
echo   dist\istoreos\remote-gateway-linux-amd64
echo   dist\istoreos\remote-gateway-linux-arm64
echo   dist\istoreos\init.d\remote-gateway
goto :eof

:fail
echo.
echo Build FAILED. Check the error above.
exit /b 1
