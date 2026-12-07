# Fixture: the minimal accepted form, with a release-gate recipe that fails.
# The prerequisite has its own rule line, so commenting it out leaves the
# prerelease target in place and `make prerelease` still has a rule to run.
.PHONY: prerelease release-gate

release-gate:
	false

prerelease: release-gate
prerelease:
	@echo prerelease done
