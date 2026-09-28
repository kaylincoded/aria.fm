# aria.fm — Homebrew Cask.
#
# Unlike the AUR, RPM and Flatpak packages, this one repacks nothing: the dmgs
# are Developer ID signed, notarized by Apple and stapled (since 0.7.5, via
# scripts/mac-notarize.sh), so Homebrew only has to move the bundle into place.
#
# Every literal below was read out of the artifact rather than assumed — the
# app bundle name and LSMinimumSystemVersion come from the v0.8.0 arm64 dmg's
# Info.plist, and both sha256s were computed from the published downloads and
# checked against their minisig with the repo's own aria-fm-release.pub.
#
# See "Homebrew" in packaging/README.md for how to bump this per release, and
# for the tap-vs-homebrew-cask decision.
cask "aria-fm" do
  # Apple Silicon takes the native arm64 dmg (137 MiB); everything else takes
  # the universal one (230 MiB), because there is no x86_64-only build. The
  # site's own download button makes the same split.
  arch arm: "arm64", intel: "universal"

  version "0.8.0"
  sha256 arm:   "77a362916a6797ca82794cbadf2abc88ba225c841c996b0ebcbd0145728ba6cc",
         intel: "fc0adc65c3c100a60f8d69b0d4dd8aa21d1018f60fc4b94dbd383a2b54a51e33"

  # Versioned, not /-/releases/permalink/latest/. The permalink is right for a
  # download button and wrong here: a cask pins a sha256, so the URL has to
  # keep serving the exact bytes that hash, which a moving target does not.
  # `verified:` is required because the download host (gitlab.com) is not the
  # homepage host (aria.fm).
  url "https://gitlab.com/cmdly/aria.fm/-/releases/v#{version}/downloads/aria-fm-v#{version}-mac-#{arch}.dmg",
      verified: "gitlab.com/cmdly/aria.fm/"

  name "aria.fm"
  desc "Native Spotify desktop client"
  homepage "https://aria.fm/"

  livecheck do
    url "https://gitlab.com/api/v4/projects/cmdly%2Faria.fm/releases/permalink/latest"
    strategy :json do |json|
      json["tag_name"]&.delete_prefix("v")
    end
  end

  # Info.plist of the shipped bundle says LSMinimumSystemVersion 12.0.
  depends_on macos: ">= :monterey"

  app "aria.fm.app"

  # Paths derived from the code, not guessed:
  #   Application Support — Electron userData and the Go sidecar's settings
  #     dir both land here. app.getName() resolves to CFBundleName ("aria.fm"),
  #     and internal/settings uses os.UserConfigDir()/aria.fm, which on macOS
  #     is the same directory.
  #   Caches              — internal/cache uses os.UserCacheDir()/aria.fm.
  #   Logs                — electron/main.js uses app.getPath('logs').
  #   Preferences / Saved Application State — keyed by CFBundleIdentifier,
  #     which is fm.aria.desktop (electron-builder's appId; see "Identifiers"
  #     in packaging/README.md for why that differs from the flatpak app ID).
  #
  # The Spotify token is NOT here. It lives in the login keychain via
  # go-keyring, which zap cannot reach — sign out in the app first if you want
  # it gone.
  zap trash: [
    "~/Library/Application Support/aria.fm",
    "~/Library/Caches/aria.fm",
    "~/Library/Logs/aria.fm",
    "~/Library/Preferences/fm.aria.desktop.plist",
    "~/Library/Saved Application State/fm.aria.desktop.savedState",
  ]
end
