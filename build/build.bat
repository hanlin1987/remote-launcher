@echo off
chcp 65001 >nul
setlocal
set CGO_ENABLED=0
cd /d "%~dp0.."

if not exist bin mkdir bin

rem .syso 图标资源必须放在 cmd\tray（与 main 包同目录）才会链接进 exe
rem -H windowsgui 让程序是 GUI 子系统，双击不会弹控制台黑框
rem -mod=vendor 使用随包提供的 Go 依赖，无需联网
go build -trimpath -mod=vendor -ldflags "-H windowsgui -s -w" -o "bin\远程启动服务端.exe" .\cmd\tray
if errorlevel 1 goto fail

echo Build ok: bin\远程启动服务端.exe
goto :eof

:fail
echo Build failed.
exit /b 1
