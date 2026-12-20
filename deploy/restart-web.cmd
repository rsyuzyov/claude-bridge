@echo off
sc.exe stop ClaudeBridgeWeb
ping -n 3 127.0.0.1 >nul
sc.exe start ClaudeBridgeWeb
