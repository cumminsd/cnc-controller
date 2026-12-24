!define APP_NAME "CNC Controller"
!ifndef APP_VERSION
  !define APP_VERSION "0.1.0"
!endif

Name "${APP_NAME} ${APP_VERSION}"
OutFile "..\..\dist\cnc-controller-setup-${APP_VERSION}-amd64.exe"
InstallDir "$PROGRAMFILES64\CNC Controller"
RequestExecutionLevel admin

Section "Install"
  SetOutPath "$INSTDIR"
  File "..\..\bin\cnc-controller.exe"
  File "icon.ico"

  CreateDirectory "$SMPROGRAMS\CNC Controller"
  CreateShortcut "$SMPROGRAMS\CNC Controller\CNC Controller.lnk" "$INSTDIR\cnc-controller.exe" "" "$INSTDIR\icon.ico"
  CreateShortcut "$DESKTOP\CNC Controller.lnk" "$INSTDIR\cnc-controller.exe" "" "$INSTDIR\icon.ico"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
SectionEnd

Section "Uninstall"
  Delete "$SMPROGRAMS\CNC Controller\CNC Controller.lnk"
  RMDir "$SMPROGRAMS\CNC Controller"
  Delete "$DESKTOP\CNC Controller.lnk"
  Delete "$INSTDIR\cnc-controller.exe"
  Delete "$INSTDIR\icon.ico"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
SectionEnd
