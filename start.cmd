@echo off
cd /d "%~dp0"
if not exist forrest.exe call build.cmd
if not exist forrest.exe exit /b 1
forrest.exe
