#!/usr/bin/env bash
# Installs the APK on the running device or emulator, starts it, and waits until the page has reached the Go core.
set -euo pipefail
apk="$1"
# On x86_64 the SQLite driver (modernc.org/libc) calls lstat and its like, which Android's system call filter
# forbids to apps. arm64, the phones' build, has no such calls. So on an x86_64 emulator the filter is turned off:
# Android leaves it off for apps started while SELinux is permissive. This check therefore does not try the
# filter itself; a real phone does.
if [ "$(adb shell getprop ro.product.cpu.abi | tr -d '\r')" = x86_64 ]; then
  # Just after start-up the emulator can drop this connection ("unable to connect for root: closed").
  for try in 1 2 3 4 5; do
    adb wait-for-device
    if adb root; then break; fi
    if [ "$try" = 5 ]; then echo "::error::the emulator did not give root access"; exit 1; fi
    sleep 3
  done
  adb wait-for-device
  adb shell 'setenforce 0; stop; setprop sys.boot_completed 0; start'
  timeout 300 bash -c 'until [ "$(adb shell getprop sys.boot_completed | tr -d "\r")" = 1 ]; do sleep 2; done'
  sleep 15
fi
adb install -r "$apk"
adb logcat -c
adb shell am start -W -n io.github.perlsowisdom.glossa/.MainActivity
for _ in $(seq 60); do
  log="$(adb logcat -d)"
  if grep -q "FATAL EXCEPTION\|Fatal signal" <<<"$log"; then break; fi
  if grep -q "Glossa *: core ready" <<<"$log"; then
    sleep 5 # the views' first calls
    log="$(adb logcat -d)"
    grep -q "FATAL EXCEPTION\|Fatal signal" <<<"$log" && break
    echo "::notice::Glossa started and reached its core. Failed commands: $(grep -o 'Glossa *: command [^ ]* failed' <<<"$log" | awk '{print $(NF-1)}' | sort -u | tr '\n' ' ')"
    exit 0
  fi
  sleep 2
done
# Errors become annotations, so they can be read without downloading the log.
# The emulator's graphics messages share Go's tag, so they are left out.
adb logcat -d | grep -E "FATAL|Fatal signal|AndroidRuntime|Glossa|GoLog|INFO:CONSOLE|Uncaught|ActivityManager.*perlsowisdom" | grep -v "s_gl\|elf_dynamic" | tail -40 |
  awk '{printf "%s%%0A", $0}' | sed 's/^/::error::Glossa did not start:%0A/'
echo
exit 1
