#!/bin/sh
# the command under test: the "runner" of this project copies a hand-written report to where
# machinery says (MACHINERY_JUNIT_XML); the report is the first argument, default pass.xml
set -eu
cp "reports/${1:-pass.xml}" "$MACHINERY_JUNIT_XML/report.xml"
