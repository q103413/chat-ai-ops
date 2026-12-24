@echo off
cd /d "%~dp0"
python lab.py up
if errorlevel 1 pause
