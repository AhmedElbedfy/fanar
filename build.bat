@echo off
rem Rebuilds fanar.exe from this folder. Needs Go 1.24 or newer, nothing else.
cd /d "%~dp0"
go test ./... || exit /b 1
set CGO_ENABLED=0
go build -trimpath -ldflags "-s -w -H windowsgui" -o fanar.exe . && echo Built fanar.exe
