# COPR build entry point.
#
# COPR clones this repo (on a git webhook, or on a manual `copr-cli build`) and
# runs `make -f .copr/Makefile srpm outdir=<dir>` inside a mock chroot with root
# privileges and network access. Whatever SRPM lands in $(outdir) is then built
# for every enabled chroot.
#
# That last part is the reason this file exists rather than a plain
# `copr-cli build` of a hand-made SRPM: the SRPM is produced ONCE and reused
# across chroots, so it must contain BOTH arch tarballs. packaging/rpm/aria-fm.spec
# lists them as Source0/Source1 for exactly this reason, and spectool below
# fetches both. See packaging/README.md.
#
# Local equivalent (needs both tarballs in ~/rpmbuild/SOURCES):
#   rpmbuild -bs packaging/rpm/aria-fm.spec

spec = packaging/rpm/aria-fm.spec

srpm:
	dnf install -y rpm-build rpmdevtools
	rpmdev-setuptree
	# -g fetches every SourceN URL, -R puts them where rpmbuild expects them.
	# Both arch tarballs are about 16MB each, so this is the slow step.
	spectool -g -R $(spec)
	rpmbuild -bs $(spec) --define "_srcrpmdir $(outdir)"
