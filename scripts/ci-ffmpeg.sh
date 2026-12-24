#!/usr/bin/env bash
# Installs FFmpeg on a CI runner from ~/ffmpeg-debs, which ci.yml caches. scripts/check.sh runs
# this beside the compile. Prints only on failure, as its output would mix with others.
set -euo pipefail
exec 3>&1 >"${RUNNER_TEMP:-/tmp}/ffmpeg.log" 2>&1
trap 'cat "${RUNNER_TEMP:-/tmp}/ffmpeg.log" >&3' ERR
if ! ls ~/ffmpeg-debs/*.deb; then
	sudo apt-get update
	sudo apt-get install -y --no-install-recommends --download-only ffmpeg
	mkdir -p ~/ffmpeg-debs && cp /var/cache/apt/archives/*.deb ~/ffmpeg-debs/
fi
# Nobody reads man pages here, and a lost runner loses the install anyway: skip the index and the fsyncs.
sudo rm -f /var/lib/man-db/auto-update
# dpkg, not apt-get: apt-get takes the same version from the mirror even when the .deb is here (62 MB, 6 min on #281).
# A newer runner image can refuse the cached versions; then install from the mirror.
sudo dpkg --force-unsafe-io -i ~/ffmpeg-debs/*.deb ||
	{ sudo apt-get update && sudo apt-get install -y --fix-broken --no-install-recommends ffmpeg; }
ffprobe -version
