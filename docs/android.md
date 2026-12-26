# Android trial

The first Android version of Glossa (ADR 0008): the Go core built with gomobile, the desktop's interface in a web
view, and a thin Kotlin shell in `android/`. It is for trying out, not for release.

## Build

`scripts/build-android.sh` writes `build/bin/Glossa-android-trial.apk` (arm64, Android 8 or later). It needs the
Android SDK and an NDK. CI builds the same APK on every change (the `android` job's artifact) and starts an emulator
build to check that the page reaches the core. That emulator build is x86_64 and runs with Android's system call
filter off (`scripts/check-android.sh` says why), so only a real phone tries the arm64 APK as it is.

## Install on a phone

Open the APK on the phone and allow your browser or file app to install apps when asked. Each build is signed with
the builder's own debug key, so to replace a build made elsewhere, uninstall the old one first. **Uninstalling
deletes the notes and Bibles kept in the app.**

## What works and what does not yet

The interface and every command are the desktop's. Missing from the trial:

- Choosing files: adding your own books, importing and exporting.
- Keeping keys for online services: they are forgotten when the app closes (the Android keystore comes later).
- Folder sync, backups to a folder you choose, and printing.
- Updates: install a newer APK by hand.
- Listening with the phone's voice, Android Auto and voice assistants (`docs/tasks/T35-android-app.md`).

## Where things are

- `mobile/`: what the shell calls (`Start`, `Commands`, `Run`, `Close`).
- `frontend/src/mobile.ts`: gives the page the same bindings as on the desktop.
- `frontend/src/phone.css` and `frontend/src/shell/phonebar.ts`: the phone's layout and its bar.
- `android/`: the shell.
