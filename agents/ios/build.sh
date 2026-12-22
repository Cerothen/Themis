#!/bin/sh
# Builds the iPhone and iPad app. Needs a Mac with Xcode 26, Go, Node and XcodeGen (brew install xcodegen):
#   TEAM_ID=ABCDE12345 BUNDLE_ID=org.example.family ./build.sh d26.12.220900 [project|archive]
# "project" stops at build's Xcode project, to run it on a device from Xcode. README.md has the rest.
set -eu
version=$1 what=${2:-archive}
echo "$version" | grep -Eqx 'd[0-9]{2}\.[0-9]{2}\.[0-9]{6}' || { echo "the version must look like d26.12.220900" >&2; exit 2; }
: "${TEAM_ID:?the ten letters of your Apple developer team}" "${BUNDLE_ID:?an id of your own, such as org.example.family}"
[ "$(uname)" = Darwin ] || { echo "Apple's tools only run on a Mac" >&2; exit 2; }
cd "$(dirname "$0")"
export TEAM_ID BUNDLE_ID APP_NAME="${APP_NAME:-Themis}" AGENT_VERSION="$version"
export MARKETING_VERSION="$(echo "$version" | sed -E 's/^d(..)\.0?([0-9]+)\.0?([0-9]+)(....)$/\1.\2.\3/')"
export BUILD_NUMBER="$(echo "$version" | tr -d d.)"
mkdir -p build/bin

# The child's pages and the agent, both shared with the Windows app.
(cd ../windows/ui && { [ -d node_modules ] || npm ci --silent; } && npm run --silent build)
(cd bridge && { printf '\n\ngolang.org/x/mobile\n\n'; cat "$(go list -m -f '{{.Dir}}' golang.org/x/mobile)/LICENSE"; } >> ../../windows/core/web/licenses.txt)
(cd bridge && go build -o ../build/bin/ golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind &&
	PATH="$PWD/../build/bin:$PATH" gomobile bind -target ios,iossimulator -iosversion 17.0 -trimpath -ldflags "-s -w" -o ../build/Bridge.xcframework .)

xcodegen generate --spec project.yml --quiet
[ "$what" = project ] && { echo "open agents/ios/Agent.xcodeproj"; exit; }
xcodebuild -project Agent.xcodeproj -scheme Agent -destination generic/platform=iOS -archivePath build/Agent.xcarchive -allowProvisioningUpdates archive
echo "build/Agent.xcarchive is ready for Xcode's Organizer: TestFlight, the App Store or registered devices"
