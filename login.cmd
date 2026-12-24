@echo off
cd /d "%~dp0"
choice /c 123 /n /m "Forrest node [1/2/3]: "
if errorlevel 4 exit /b 1
python lab.py ssh %errorlevel%
if errorlevel 1 pause
