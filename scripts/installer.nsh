; A silent install (/S) is how the in-app updater runs. CloseApp at the start
; of the install closed the old app, but builds up to 0.5.0-alpha.5 also
; called Relaunch as soon as they spawned the installer. That early copy can
; start while the files are still being replaced: it is either closed by the
; installer (the window flashes and disappears) or keeps running the old
; version in memory and holds the single-instance lock.
;
; Once the new files are in place, close any such early copy, then open the
; newly installed build. Interactive installs keep using the finish page's
; Run checkbox instead.
!macro customInstall
  Push $0
  IfSilent mydouyin_silent
  Goto mydouyin_done
  mydouyin_silent:
  Push "$INSTDIR"
  Call CloseApp
  Exec '"$INSTDIR\MyDouyin.exe"'
  mydouyin_done:
  Pop $0
!macroend
