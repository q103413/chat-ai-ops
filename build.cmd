@echo off
setlocal
set "GOCACHE=%TEMP%\aiops-go-cache"
if exist .tools\version.txt (
 set /p GOV=<.tools\version.txt
)
if defined GOV set "GOROOT=%CD%\.tools\%GOV%\go"
if defined GOV set "PATH=%GOROOT%\bin;%PATH%"
if /i "%1"=="go" goto backend
call npm run build || exit /b 1
:backend
go test ./... && go build -o forrest.exe .
