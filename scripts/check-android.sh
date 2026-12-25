#!/usr/bin/env bash
# Installs the APK on the running device or emulator, starts it, and waits until the page has reached the Go core.
set -euo pipefail
apk="$1"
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
