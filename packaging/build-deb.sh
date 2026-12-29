#!/bin/bash
#
# Build a Debian package of corsair-headset from a compiled binary.
#
# Usage: build-deb.sh BINARY ARCH VERSION RULES OUTDIR
# Environment: MAINTAINER, the package maintainer as "Name <email>".

set -euo pipefail

readonly package_name='corsair-headset'
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly script_dir

#######################################
# Convert a git describe or semantic version to a Debian version.
# Pre-releases sort before their release, later commits after it.
# Arguments:
#   Version string, e.g. 1.2.3, 1.2.3-rc.1, 1.2.3-4-gabc1234, abc1234-dirty.
# Outputs:
#   Writes the Debian version to stdout.
#######################################
function deb_version() {
  local version="$1"
  local semver='^([0-9]+\.[0-9]+\.[0-9]+)(-([0-9A-Za-z.]+))?$'
  local described='^([0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?)-([0-9]+)-g([0-9a-f]+)(-dirty)?$'
  if [[ "${version}" =~ ${described} ]]; then
    local release="${BASH_REMATCH[1]}"
    local suffix="+${BASH_REMATCH[3]}.g${BASH_REMATCH[4]}${BASH_REMATCH[5]:+.dirty}"
    echo "$(deb_version "${release}")${suffix}"
  elif [[ "${version}" =~ ${semver} ]]; then
    echo "${BASH_REMATCH[1]}${BASH_REMATCH[3]:+~${BASH_REMATCH[3]}}"
  else
    echo "0.0.0~${version//-/.}"
  fi
}

#######################################
# Stage the package contents and build the .deb.
# Arguments:
#   Binary path, Debian architecture, version, udev rules path, output directory.
#######################################
function main() {
  if (( $# != 5 )); then
    echo "Usage: ${0##*/} BINARY ARCH VERSION RULES OUTDIR" >&2
    exit 2
  fi
  : "${MAINTAINER:?MAINTAINER must be set to \"Name <email>\"}"
  local binary="$1"
  local arch="$2"
  local version
  version="$(deb_version "$3")"
  local rules="$4"
  local outdir="$5"

  umask 022
  staging="$(mktemp -d)"
  trap 'rm -rf -- "${staging}"' EXIT
  chmod 0755 "${staging}"

  install -D -m 0755 "${binary}" "${staging}/usr/bin/${package_name}"
  install -D -m 0644 "${rules}" "${staging}/usr/lib/udev/rules.d/70-${package_name}.rules"
  install -D -m 0644 "${script_dir}/${package_name}-tray.desktop" \
    "${staging}/usr/share/applications/${package_name}-tray.desktop"
  install -D -m 0644 "${script_dir}/${package_name}-tray.desktop" \
    "${staging}/etc/xdg/autostart/${package_name}-tray.desktop"
  install -D -m 0755 "${script_dir}/debian/postinst" "${staging}/DEBIAN/postinst"
  install -D -m 0755 "${script_dir}/debian/prerm" "${staging}/DEBIAN/prerm"
  echo "/etc/xdg/autostart/${package_name}-tray.desktop" > "${staging}/DEBIAN/conffiles"

  local size
  size="$(du -s --apparent-size --block-size=1K --exclude=DEBIAN "${staging}" | cut -f1)"
  cat > "${staging}/DEBIAN/control" <<EOF
Package: ${package_name}
Version: ${version}
Architecture: ${arch}
Maintainer: ${MAINTAINER}
Installed-Size: ${size}
Section: utils
Priority: optional
Description: Control Corsair wireless headsets
 Command line tool and system tray icon for the battery status, noise
 cancelling, sidetone, microphone indicator and sleep timer of Corsair
 headsets that use the Bragi protocol.
EOF

  mkdir -p "${outdir}"
  dpkg-deb --root-owner-group -Zxz --build "${staging}" "${outdir}/${package_name}_${version}_${arch}.deb"
}

if [[ "${BASH_SOURCE[0]}" == "${0}" ]]; then
  main "$@"
fi
