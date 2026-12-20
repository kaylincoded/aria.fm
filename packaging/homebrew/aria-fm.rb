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
  # Apple Silicon takes the arm64 dmg, the smaller download; everything else
  # takes the universal one, because there is no x86_64-only build. The
  # site's own download button makes the same split.
  arch arm: "arm64", intel: "universal"

  version "0.8.1"
  sha256 arm:   "66705f32b790666251d43e827d0688320755d89e1414ee8eedd814cdc157468b",
         intel: "87e0ac96bd660ef0727539e71c7c2cefab9ee79f6661fd457cc0ca1a4d61a67a"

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

  # Info.plist of the shipped bundle says LSMinimumSystemVersion 13.0: Go 1.27, which
  # builds the app, runs on nothing older (aria.fm-rqom).
  depends_on macos: ">= :ventura"

  app "aria.fm.app"

  # Paths derived from the code, not guessed:
  #   Application Support — internal/settings uses os.UserConfigDir()/aria.fm,
  #     and the app's own ui.json sits beside it (MyGo's userData path for
  #     an app named "aria.fm"). The Electron releases kept their profile
  #     here too.
  #   Caches              — internal/cache uses os.UserCacheDir()/aria.fm.
  #   Logs                — MyGo's logs path, ~/Library/Logs/<app name>.
  #   Preferences / Saved Application State — keyed by CFBundleIdentifier,
  #     which is fm.aria.desktop (mygo.json's identifier, kept from the
  #     Electron releases; see "Identifiers" in packaging/README.md for why
  #     that differs from the flatpak app ID).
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
