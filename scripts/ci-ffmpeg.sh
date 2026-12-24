#!/usr/bin/env bash
# Installs FFmpeg on a CI runner. ci.yml caches ~/ffmpeg: the two programs and the libraries they load, as Ubuntu's own
# packages installed them on the same runner image. Copying them takes a second; dpkg took 12 for its hundred packages.
# scripts/check.sh runs this beside the compile. Prints only on failure, as its output would mix with others.
set -euo pipefail
exec 3>&1 >"${RUNNER_TEMP:-/tmp}/ffmpeg.log" 2>&1
trap 'cat "${RUNNER_TEMP:-/tmp}/ffmpeg.log" >&3' ERR
if [ -x ~/ffmpeg/bin/ffprobe ]; then
	sudo cp ~/ffmpeg/bin/* /usr/bin/
	sudo cp --update=none ~/ffmpeg/lib/* /usr/lib/x86_64-linux-gnu/ # the image's own libraries stay
	sudo ldconfig
else
	sudo apt-get update
	sudo apt-get install -y --no-install-recommends ffmpeg
	mkdir -p ~/ffmpeg/bin ~/ffmpeg/lib
	ldd /usr/bin/ffmpeg /usr/bin/ffprobe | awk '$2 == "=>" { print $3 }' | sort -u | xargs cp -Lt ~/ffmpeg/lib
	cp /usr/bin/ffmpeg /usr/bin/ffprobe ~/ffmpeg/bin/
fi
ffmpeg -version
ffprobe -version
