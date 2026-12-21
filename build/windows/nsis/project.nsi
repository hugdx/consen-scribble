Unicode true

####
## Installer for Consen - Scribble (Gio UI).
## Called by scripts/build.ps1, which passes the binary, version and arch:
##   makensis -DAPP_BINARY=..\build\bin\consen-scribble.exe `
##            -DPRODUCT_VERSION=1.2.0 -DINSTALLER_ARCH=amd64 project.nsi
## Relative paths (icon, OutFile) resolve against this file's directory.
####

!ifndef PRODUCT_VERSION
  !define PRODUCT_VERSION "0.0.0"
!endif
!ifndef INSTALLER_ARCH
  !define INSTALLER_ARCH "amd64"
!endif
!ifndef APP_BINARY
  !define APP_BINARY "..\..\bin\consen-scribble.exe"
!endif

!define PRODUCT_NAME "Consen - Scribble"
!define PRODUCT_PROJECT "consen-scribble"
!define PRODUCT_COMPANY "Consen"
# Installed under the name the v2 installers used, so an in-place upgrade
# replaces the old exe and existing pins keep working.
!define PRODUCT_EXE "Consen - Scribble.exe"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${PRODUCT_NAME}"

RequestExecutionLevel admin
VIProductVersion "${PRODUCT_VERSION}.0"
VIFileVersion "${PRODUCT_VERSION}.0"
VIAddVersionKey "CompanyName" "${PRODUCT_COMPANY}"
VIAddVersionKey "FileDescription" "${PRODUCT_NAME} Installer"
VIAddVersionKey "ProductVersion" "${PRODUCT_VERSION}"
VIAddVersionKey "FileVersion" "${PRODUCT_VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright (c) 2026 Consen"
VIAddVersionKey "ProductName" "${PRODUCT_NAME}"

# Enable HiDPI support. https://nsis.sourceforge.io/Reference/ManifestDPIAware
ManifestDPIAware true

!include "MUI.nsh"

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_FINISHPAGE_NOAUTOCLOSE
!define MUI_ABORTWARNING

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

Name "${PRODUCT_NAME}"
OutFile "..\..\bin\${PRODUCT_PROJECT}-${INSTALLER_ARCH}-installer.exe"
InstallDir "$PROGRAMFILES64\${PRODUCT_COMPANY}\${PRODUCT_NAME}"
ShowInstDetails show

Section "${PRODUCT_NAME}"
  SetOutPath $INSTDIR
  File "/oname=${PRODUCT_EXE}" "${APP_BINARY}"

  CreateShortcut "$SMPROGRAMS\${PRODUCT_NAME}.lnk" "$INSTDIR\${PRODUCT_EXE}"
  CreateShortcut "$DESKTOP\${PRODUCT_NAME}.lnk" "$INSTDIR\${PRODUCT_EXE}"

  WriteUninstaller "$INSTDIR\uninstall.exe"

  # Add / Remove Programs.
  WriteRegStr HKLM "${UNINST_KEY}" "DisplayName" "${PRODUCT_NAME}"
  WriteRegStr HKLM "${UNINST_KEY}" "DisplayVersion" "${PRODUCT_VERSION}"
  WriteRegStr HKLM "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\${PRODUCT_EXE}"
  WriteRegStr HKLM "${UNINST_KEY}" "Publisher" "${PRODUCT_COMPANY}"
  WriteRegStr HKLM "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${UNINST_KEY}" "UninstallString" "$INSTDIR\uninstall.exe"
  WriteRegStr HKLM "${UNINST_KEY}" "URLInfoAbout" "https://github.com/hugdx/consen-scribble"
  WriteRegDWORD HKLM "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINST_KEY}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  Delete "$SMPROGRAMS\${PRODUCT_NAME}.lnk"
  Delete "$DESKTOP\${PRODUCT_NAME}.lnk"
  RMDir /r "$INSTDIR"
  DeleteRegKey HKLM "${UNINST_KEY}"
SectionEnd